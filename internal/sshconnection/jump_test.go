package sshconnection

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/signoredellarete/bashes/internal/domain"
	"github.com/signoredellarete/bashes/internal/sshauth"
	"golang.org/x/crypto/ssh"
)

// Each test server can only forward to the fixed next test listener.
func testHop(t *testing.T, user, next string) (domain.Endpoint, <-chan struct{}) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if meta.User() != user || string(p) != user+"-secret" {
			return nil, errors.New("wrong credentials")
		}
		return nil, nil
	}}
	config.AddHostKey(key)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			server, channels, reqs, err := ssh.NewServerConn(conn, config)
			if err != nil {
				conn.Close()
				continue
			}
			defer server.Close()
			go ssh.DiscardRequests(reqs)
			for ch := range channels {
				if next == "" || ch.ChannelType() != "direct-tcpip" {
					ch.Reject(ssh.Prohibited, "not allowed")
					continue
				}
				dst, err := net.DialTimeout("tcp", next, time.Second)
				if err != nil {
					return
				}
				src, requests, err := ch.Accept()
				if err != nil {
					dst.Close()
					return
				}
				go ssh.DiscardRequests(requests)
				go func() { io.Copy(src, dst); src.Close() }()
				go func() { io.Copy(dst, src); dst.Close() }()
			}
			return
		}
	}()
	return domain.Endpoint{ID: user, Hostname: user, IP: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: user, HostKeyFingerprint: ssh.FingerprintSHA256(key.PublicKey())}, done
}

func TestTwoJumpHosts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	target, end := testHop(t, "destination", "")
	second, middle := testHop(t, "second", target.IP+":"+strconv.Itoa(target.Port))
	first, start := testHop(t, "first", second.IP+":"+strconv.Itoa(second.Port))
	second.IP = "internal.invalid"
	target.IP = "private.invalid"
	target.JumpHosts = []domain.JumpHost{{ResourceID: first.ID}, {Address: "second@internal.invalid:" + strconv.Itoa(second.Port)}}
	c := NewConnector(sshauth.NewBuilder(), fingerprintStore{})
	var pinned string
	c.Jumps = &JumpServices{
		Lookup: func(id string) (domain.Endpoint, error) { return first, nil },
		Auth: func(node domain.Endpoint) (sshauth.Input, error) {
			return sshauth.Input{Password: node.User + "-secret"}, nil
		},
		Prompt: func(target, kind, detail string) (string, error) {
			if kind != "trust" || detail != second.HostKeyFingerprint {
				t.Fatalf("unexpected prompt %s %s", kind, detail)
			}
			return "", nil
		},
		Pin: func(h domain.Hop, fp string) error { pinned = fp; return nil },
	}
	client, err := c.Dial(target, Input{Authentication: sshauth.Input{Password: "destination-secret"}}, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if pinned != second.HostKeyFingerprint {
		t.Fatal("wrong jump fingerprint")
	}
	for _, done := range []<-chan struct{}{start, middle, end} {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("connection not released")
		}
	}
}
