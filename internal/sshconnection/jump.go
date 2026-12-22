package sshconnection

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/signoredellarete/bashes/internal/apperrors"
	"github.com/signoredellarete/bashes/internal/domain"
	"github.com/signoredellarete/bashes/internal/sshauth"
	"golang.org/x/crypto/ssh"
)

type JumpServices struct {
	Lookup func(string) (domain.Endpoint, error)
	Auth   func(domain.Endpoint) (sshauth.Input, error)
	Prompt func(target, kind, detail string) (string, error)
	Pin    func(domain.Hop, string) error
}

func (c *Connector) connectHop(hop domain.Hop, via *ssh.Client, timeout time.Duration) (*ssh.Client, error) {
	node := hop.Endpoint
	auth, err := c.Jumps.Auth(node)
	if err != nil {
		return nil, err
	}
	target := node.User + "@" + net.JoinHostPort(Host(node), strconv.Itoa(node.Port))
	var pin string
	askedPassword, askedPassphrase := false, false
	for {
		client, err := c.connect(node, Input{Authentication: auth}, timeout, via)
		if err == nil {
			if pin != "" {
				if err = c.Jumps.Pin(hop, pin); err != nil {
					client.Close()
					return nil, err
				}
			}
			return client, nil
		}
		if payload, ok := apperrors.Decode(err); ok {
			if payload.Code == "ssh_host_key_mismatch" {
				return nil, fmt.Errorf("host key changed for %s (expected %s, received %s); verify before reconnecting", target, payload.Details["expected"], payload.Details["actual"])
			}
			if payload.Code != "ssh_host_key_unknown" || pin != "" {
				return nil, errors.New(payload.Message)
			}
			pin = payload.Details["fingerprint"]
			if _, err = c.Jumps.Prompt(target, "trust", pin); err != nil {
				return nil, err
			}
			// Retry only with the exact key shown to the user.
			node.HostKeyFingerprint = pin
			continue
		}
		kind := "password"
		switch {
		case !askedPassphrase && strings.Contains(err.Error(), "passphrase"):
			kind = "passphrase"
			askedPassphrase = true
		case strings.Contains(err.Error(), "unable to authenticate"), strings.Contains(err.Error(), "no SSH authentication method"):
			if askedPassword {
				return nil, errors.New("jump host credentials rejected")
			}
			askedPassword = true
		default:
			return nil, err
		}
		secret, err := c.Jumps.Prompt(target, kind, "")
		if err != nil {
			return nil, err
		}
		if kind == "password" {
			auth = sshauth.Input{Password: secret}
		} else {
			auth.Passphrase = secret
		}
	}
}
