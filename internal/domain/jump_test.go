package domain

import "testing"

func TestManualJump(t *testing.T) {
	for _, bad := range []string{"", "host", "u:p@host", "u@host:0", "u@host:65536", "u@host/path", "u@host?x", "u@host:", "u@host:abc", "u@@host"} {
		if _, err := (JumpHost{Address: bad}).ManualEndpoint(); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for addr, port := range map[string]int{"sid@gateway": 22, "sid@[::1]:2200": 2200} {
		n, err := (JumpHost{Address: addr}).ManualEndpoint()
		if err != nil || n.Port != port || n.User != "sid" {
			t.Errorf("%s: %+v %v", addr, n, err)
		}
	}
}

func TestRouteOrderAndCycle(t *testing.T) {
	a := Endpoint{ID: "a", Hostname: "a", Port: 22, JumpHosts: []JumpHost{{Address: "sid@first"}}}
	b := Endpoint{ID: "b", Hostname: "b", Port: 22, JumpHosts: []JumpHost{{ResourceID: "a"}, {Address: "sid@last"}}}
	lookup := func(id string) (Endpoint, error) {
		if id == "a" {
			return a, nil
		}
		return b, nil
	}
	hops, err := Route(b, lookup)
	if err != nil || len(hops) != 3 || hops[0].Endpoint.Hostname != "first" || hops[1].Endpoint.ID != "a" || hops[2].Endpoint.Hostname != "last" {
		t.Fatalf("route: %+v %v", hops, err)
	}
	a.JumpHosts = []JumpHost{{ResourceID: "b"}}
	if _, err := Route(b, lookup); err == nil {
		t.Fatal("cycle accepted")
	}
}
