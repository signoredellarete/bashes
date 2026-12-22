package domain

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const MaxJumpHosts = 8

type JumpHost struct {
	ResourceID  string `json:"resourceId,omitempty"`
	Address     string `json:"address,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (j JumpHost) ManualEndpoint() (Endpoint, error) {
	bad := errors.New("enter a jump host as username@host[:port]")
	u, err := url.Parse("ssh://" + j.Address)
	if err != nil || u.User == nil || u.User.Username() == "" || u.Hostname() == "" ||
		strings.ContainsAny(j.Address, " /?#%\\") || strings.HasSuffix(j.Address, ":") ||
		strings.Count(j.Address, "@") != 1 || hasControl(j.Address) || hasControl(j.Fingerprint) {
		return Endpoint{}, bad
	}
	if _, password := u.User.Password(); password || (strings.Contains(u.Hostname(), ":") && (net.ParseIP(u.Hostname()) == nil || !strings.HasPrefix(u.Host, "["))) {
		return Endpoint{}, bad
	}
	port := 22
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return Endpoint{}, bad
		}
	}
	return Endpoint{Hostname: u.Hostname(), User: u.User.Username(), Port: port, HostKeyFingerprint: j.Fingerprint}, nil
}

// Saved hops inherit their own routes, in order, before the next hop.
type Hop struct {
	Endpoint Endpoint
	Owner    string
	Index    int
}

func Route(target Endpoint, lookup func(string) (Endpoint, error)) ([]Hop, error) {
	seen := map[string]bool{}
	var hops []Hop
	var visit func(Endpoint, int) error
	visit = func(node Endpoint, depth int) error {
		if depth > MaxJumpHosts {
			return fmt.Errorf("at most %d jump hosts are supported", MaxJumpHosts)
		}
		key := node.IP
		if key == "" {
			key = node.Hostname
		}
		key = net.JoinHostPort(strings.ToLower(key), strconv.Itoa(node.Port))
		if seen[key] {
			return fmt.Errorf("duplicate or circular jump host: %s", key)
		}
		seen[key] = true
		for i, j := range node.JumpHosts {
			var next Endpoint
			var err error
			if j.ResourceID != "" {
				if j.Address != "" || j.Fingerprint != "" {
					return errors.New("invalid saved jump host")
				}
				next, err = lookup(j.ResourceID)
			} else {
				next, err = j.ManualEndpoint()
			}
			if err != nil {
				return fmt.Errorf("%s: jump host %d: %w", node.Hostname, i+1, err)
			}
			if err = visit(next, depth+1); err != nil {
				return err
			}
			if len(hops) >= MaxJumpHosts {
				return fmt.Errorf("at most %d jump hosts are supported", MaxJumpHosts)
			}
			hops = append(hops, Hop{next, node.ID, i})
		}
		return nil
	}
	err := visit(target, 0)
	return hops, err
}

func ValidateJumpHosts(hosts []Host) error {
	nodes := map[string]Endpoint{}
	var collect func([]Endpoint)
	collect = func(children []Endpoint) {
		for _, c := range children {
			nodes[c.ID] = c
			collect(c.Subsystems)
		}
	}
	for _, h := range hosts {
		nodes[h.ID] = Endpoint{ID: h.ID, Hostname: h.Hostname, IP: h.IP, Port: h.Port, JumpHosts: h.JumpHosts}
		collect(h.Subsystems)
	}
	for _, node := range nodes {
		if len(node.JumpHosts) == 0 {
			continue
		}
		_, err := Route(node, func(id string) (Endpoint, error) {
			n, ok := nodes[id]
			if !ok {
				return Endpoint{}, errors.New("saved jump host not found; remove its reference first")
			}
			return n, nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
