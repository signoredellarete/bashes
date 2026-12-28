//go:build editorwindow

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Wayland desktops match the GTK application ID to the desktop filename.
const editorAppID = "bashes-remote-editor"

func desktopEntry(png string) string {
	escaped := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(png)
	return `[Desktop Entry]
Type=Application
Name=Remote Editor
NoDisplay=true
Exec=/usr/bin/false
Icon=` + escaped + `
StartupWMClass=Bashes-remote-editor
`
}

func registerDesktopIcon(icon []byte) error {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		base = filepath.Join(home, ".local", "share")
	}
	png := filepath.Join(base, "icons", "hicolor", "256x256", "apps", editorAppID+".png")
	if err := installDesktopFile(png, icon); err != nil {
		return err
	}
	return installDesktopFile(filepath.Join(base, "applications", editorAppID+".desktop"), []byte(desktopEntry(png)))
}

func installDesktopFile(name string, data []byte) error {
	current, err := os.ReadFile(name)
	if err == nil && bytes.Equal(current, data) {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// Multiple SSH tabs can start their editor windows at the same time.
	f, err := os.CreateTemp(dir, ".bashes-icon-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
