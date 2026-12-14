package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestEditorBridgeAuthenticatesAndRelaysOneChannel(t *testing.T) {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	remote, peer := net.Pipe()
	defer peer.Close()
	done := make(chan struct{})
	go func() { bridgeEditor(l, remote, "secret"); close(done) }()
	dial := func() net.Conn {
		c, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(2 * time.Second))
		return c
	}
	bad := dial()
	io.WriteString(bad, "wrong!")
	var b [1]byte
	if n, _ := bad.Read(b[:]); n != 0 {
		t.Fatal("unexpected unauthenticated reply")
	}
	bad.Close()
	good := dial()
	defer good.Close()
	io.WriteString(good, "secretX")
	peer.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(peer, b[:]); err != nil || b[0] != 'X' {
		t.Fatalf("request %q %v", b, err)
	}
	io.WriteString(peer, "Y")
	if _, err := io.ReadFull(good, b[:]); err != nil || b[0] != 'Y' {
		t.Fatalf("reply %q %v", b, err)
	}
	good.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("bridge leaked")
	}
}
