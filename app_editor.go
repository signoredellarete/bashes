package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"path/filepath"
	"time"

	"github.com/signoredellarete/bashes/internal/plugin"
)

func (a *App) pluginOpen(id string) bool {
	for _, p := range a.editorWindows {
		if p.Info().PluginID == id {
			return true
		}
	}
	return false
}

// Only preview builds receive an Actions run ID; production uses releases.
var pluginPreviewRun string

func (a *App) ListOnlinePlugins() ([]plugin.Offer, error) {
	if pluginPreviewRun == "local" {
		// build-all.sh keeps the build cache beside test-data, not in the installed inventory.
		return plugin.LocalOffers(filepath.Join(filepath.Dir(a.dataPath), "..", "..", "cache", "packages"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return plugin.Online(ctx, pluginPreviewRun)
}

func (a *App) InstallOnlinePlugin(id, version string) error {
	offers, err := a.ListOnlinePlugins()
	if err != nil {
		return err
	}
	for _, offer := range offers {
		if offer.ID != id || offer.Version != version {
			continue
		}
		data, err := offer.Download(context.Background())
		if err != nil {
			return err
		}
		a.editorMu.Lock()
		defer a.editorMu.Unlock()
		if a.pluginOpen(id) {
			return errors.New("close Editor before updating it")
		}
		return a.pluginRegistry.Install(offer, data)
	}
	return errors.New("plugin offer is no longer available")
}

func (a *App) hasEditors() bool {
	a.editorMu.Lock()
	defer a.editorMu.Unlock()
	return len(a.editorWindows) != 0
}

func (a *App) UninstallPlugin(id string) error {
	a.editorMu.Lock()
	defer a.editorMu.Unlock()
	if a.pluginOpen(id) {
		return errors.New("close Editor before uninstalling it")
	}
	return a.pluginRegistry.Uninstall(id)
}

func (a *App) OpenEditor(id, pluginID string) error {
	a.editorMu.Lock()
	defer a.editorMu.Unlock()
	candidate, err := a.pluginRegistry.EnabledCandidate(pluginID)
	if err != nil {
		return err
	}
	if !candidate.Manifest.Supports("remote-editor") {
		return errors.New("plugin does not provide a remote editor")
	}
	key := pluginID + "\x00" + id
	ctx := a.runtimeContext()
	if ctx == nil {
		return errors.New("desktop is not running")
	}
	if p := a.editorWindows[key]; p != nil {
		var ok bool
		return p.Call(ctx, "focus", nil, &ok)
	}
	channel, err := a.sessions.OpenSFTPChannel(id)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		channel.Close()
		return err
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		listener.Close()
		channel.Close()
		return err
	}
	p, err := plugin.StartProcess(ctx, candidate, version, 10*time.Second)
	if err != nil {
		listener.Close()
		channel.Close()
		return err
	}
	token := hex.EncodeToString(secret[:])
	go bridgeEditor(listener.(*net.TCPListener), channel, token)
	var ok bool
	err = p.Call(ctx, "open", map[string]string{"address": listener.Addr().String(), "token": token}, &ok)
	if err != nil || !ok {
		listener.Close()
		channel.Close()
		p.Stop(ctx)
		if err == nil {
			return errors.New("editor did not open")
		}
		return err
	}
	if a.editorWindows == nil {
		a.editorWindows = make(map[string]*plugin.Process)
	}
	a.editorWindows[key] = p
	a.emitData("editor:window", map[string]any{"id": id, "plugin": pluginID, "open": true})
	go func() {
		<-p.Done()
		listener.Close()
		channel.Close()
		a.editorMu.Lock()
		defer a.editorMu.Unlock()
		if a.editorWindows[key] == p {
			delete(a.editorWindows, key)
			a.emitData("editor:window", map[string]any{"id": id, "plugin": pluginID, "open": false})
		}
	}()
	return nil
}

// Expose one authenticated SFTP channel to its child, never SSH credentials.
func bridgeEditor(listener *net.TCPListener, remote io.ReadWriteCloser, token string) {
	defer listener.Close()
	defer remote.Close()
	deadline := time.Now().Add(15 * time.Second)
	listener.SetDeadline(deadline)
	for {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		c.SetReadDeadline(deadline)
		b := make([]byte, len(token))
		if _, err := io.ReadFull(c, b); err != nil || subtle.ConstantTimeCompare(b, []byte(token)) != 1 {
			c.Close()
			continue
		}
		listener.Close()
		c.SetReadDeadline(time.Time{})
		defer c.Close()
		go func() { io.Copy(remote, c); remote.Close() }()
		io.Copy(c, remote)
		return
	}
}

func (a *App) stopEditors() {
	a.editorMu.Lock()
	list := a.editorWindows
	a.editorWindows = nil
	a.editorMu.Unlock()
	for _, p := range list {
		p.Stop(context.Background())
	}
}
