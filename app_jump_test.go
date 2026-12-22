package main

import (
	"path/filepath"
	"testing"

	"github.com/signoredellarete/bashes/internal/application"
	"github.com/signoredellarete/bashes/internal/domain"
)

func TestJumpDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	app := newAppWithPasswordStore(path, nil)
	gateway, err := app.AddHost(application.EndpointInput{Hostname: "Gateway", IP: "gateway", Port: 22, User: "user"})
	if err != nil {
		t.Fatal(err)
	}
	input := application.EndpointInput{Hostname: "Target", IP: "target", Port: 22, User: "admin", Type: domain.ResourceVM, JumpHosts: []domain.JumpHost{{ResourceID: gateway.ID}, {Address: "sid@second"}}}
	node, err := app.AddSubsystem(gateway.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	manual, err := input.JumpHosts[1].ManualEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.service.PinJumpHost(domain.Hop{Endpoint: manual, Owner: node.ID, Index: 1}, "SHA256:test"); err != nil {
		t.Fatal(err)
	}
	if err := app.UpdateResource(node.ID, input); err != nil {
		t.Fatal(err)
	}
	saved, err := newAppWithPasswordStore(path, nil).service.Endpoint(node.ID)
	if err != nil || len(saved.JumpHosts) != 2 || saved.JumpHosts[1].Fingerprint != "SHA256:test" {
		t.Fatalf("reload: %+v %v", saved, err)
	}
	input.JumpHosts = nil
	if err := app.UpdateResource(node.ID, input); err != nil {
		t.Fatal(err)
	}
	saved, err = app.service.Endpoint(node.ID)
	if err != nil || len(saved.JumpHosts) != 0 {
		t.Fatal("route not cleared")
	}
}
