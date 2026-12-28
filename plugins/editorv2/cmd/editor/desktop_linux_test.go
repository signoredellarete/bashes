//go:build editorwindow

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopRegistration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, root := range []string{"", filepath.Join(home, "custom data")} {
		t.Setenv("XDG_DATA_HOME", root)
		if root == "" {
			root = filepath.Join(home, ".local", "share")
		}
		icon, err := os.ReadFile("../../../../icons/remote-editor.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := registerDesktopIcon(icon); err != nil {
			t.Fatal(err)
		}
		entry := filepath.Join(root, "applications", editorAppID+".desktop")
		png := filepath.Join(root, "icons/hicolor/256x256/apps", editorAppID+".png")
		data, err := os.ReadFile(entry)
		if err != nil || !strings.Contains(string(data), "NoDisplay=true\n") ||
			!strings.Contains(string(data), "StartupWMClass=Bashes-remote-editor\n") ||
			!strings.Contains(string(data), "Icon="+png+"\n") {
			t.Fatalf("invalid desktop entry: %s (%v)", data, err)
		}
		got, err := os.ReadFile(png)
		if err != nil || !bytes.Equal(icon, got) {
			t.Fatalf("missing or incorrect icon: %v", err)
		}
		before, err := os.Stat(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := registerDesktopIcon(icon); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(entry)
		if err != nil || !os.SameFile(before, after) {
			t.Fatal("unchanged entry was rewritten")
		}
	}
}
