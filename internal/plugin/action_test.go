package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToolbarAction(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", `{"schemaVersion":1,"id":"test","name":"Test","version":"1.0.0","apiVersion":1,"capabilities":["diagnostic"],"executables":{"linux/amd64":"test"}}`)
	const prefix = `{"placement":"session-toolbar","instance":"tab","context":"ssh","icon":"folder","connection":`
	write("action.json", prefix+`"none"}`)
	m, err := LoadManifest(dir)
	if err != nil || m.ToolbarAction().Connection != "none" {
		t.Fatalf("action: %v", err)
	}
	for _, suffix := range []string{`"existing"}`, `"on-demand"}`, `"none","script":"bad"}`, `"none"}{}`} {
		write("action.json", prefix+suffix)
		if _, err := LoadManifest(dir); err == nil {
			t.Errorf("accepted %s", suffix)
		}
	}
	m, err = LoadManifest("../../plugins/editorv2")
	if err != nil || m.Action == nil || m.Action.Connection != "on-demand" {
		t.Fatalf("editor: %v", err)
	}
	m.Action = nil
	if m.ToolbarAction().Icon != "file-code" {
		t.Fatal("lost legacy editor")
	}
}
