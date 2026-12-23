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
	"sync"
	"time"

	"github.com/signoredellarete/bashes/internal/plugin"
	"github.com/signoredellarete/bashes/internal/terminalruntime"
	"github.com/signoredellarete/bashes/internal/termsession"
)

func (a *App) pluginOpen(id string) bool {
	for _, opening := range a.openingPlugins {
		if opening == id {
			return true
		}
	}
	for _, p := range a.pluginWindows {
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
		a.pluginMu.Lock()
		defer a.pluginMu.Unlock()
		if a.pluginOpen(id) {
			return errors.New("close the plugin before updating it")
		}
		return a.pluginRegistry.Install(offer, data)
	}
	return errors.New("plugin offer is no longer available")
}

func (a *App) hasPluginWindows() bool {
	a.pluginMu.Lock()
	defer a.pluginMu.Unlock()
	return len(a.pluginWindows)+len(a.openingPlugins) != 0
}

func (a *App) UninstallPlugin(id string) error {
	a.pluginMu.Lock()
	defer a.pluginMu.Unlock()
	if a.pluginOpen(id) {
		return errors.New("close the plugin before uninstalling it")
	}
	return a.pluginRegistry.Uninstall(id)
}

func (a *App) OpenPluginWindow(pluginID, id, sessionID string, input SSHSessionInput) error {
	ctx := a.runtimeContext()
	if ctx == nil || id == "" || input.ResourceID == "" {
		return errors.New("a selected tab is required")
	}
	key := pluginID + "\x00" + input.ResourceID + "\x00" + id
	a.pluginMu.Lock()
	candidate, err := a.pluginRegistry.EnabledCandidate(pluginID)
	if err != nil {
		a.pluginMu.Unlock()
		return err
	}
	action := candidate.Manifest.ToolbarAction()
	if action == nil || (action.Context == "local") != (input.ResourceID == terminalruntime.LocalResourceID) {
		a.pluginMu.Unlock()
		return errors.New("plugin has no toolbar action")
	}
	if p := a.pluginWindows[key]; p != nil {
		a.pluginMu.Unlock()
		var ok bool
		return p.Call(ctx, "focus", nil, &ok)
	}
	if a.openingPlugins[key] != "" {
		a.pluginMu.Unlock()
		return errors.New("plugin is already opening")
	}
	if a.openingPlugins == nil {
		a.openingPlugins = make(map[string]string)
	}
	a.openingPlugins[key] = pluginID
	a.pluginMu.Unlock()
	defer func() { a.pluginMu.Lock(); delete(a.openingPlugins, key); a.pluginMu.Unlock() }()
	params := map[string]string{}
	cleanup := func() {}
	if action.Connection != "none" {
		params, cleanup, err = a.pluginSFTP(action.Connection, sessionID, input)
		if err != nil {
			return err
		}
	}
	p, err := plugin.StartProcess(ctx, candidate, version, 10*time.Second)
	if err != nil {
		cleanup()
		return err
	}
	var ok bool
	err = p.Call(ctx, "open", params, &ok)
	if err != nil || !ok {
		cleanup()
		p.Stop(ctx)
		if err == nil {
			return errors.New("plugin window did not open")
		}
		return err
	}
	a.pluginMu.Lock()
	if a.runtimeContext() == nil {
		a.pluginMu.Unlock()
		cleanup()
		p.Stop(context.Background())
		return errors.New("desktop is shutting down")
	}
	if a.pluginWindows == nil {
		a.pluginWindows = make(map[string]*plugin.Process)
	}
	a.pluginWindows[key] = p
	a.pluginMu.Unlock()
	emit := func(open bool) {
		a.emitData("plugin:window", map[string]any{"id": id, "plugin": pluginID, "open": open})
	}
	emit(true)
	go func() {
		<-p.Done()
		cleanup()
		a.pluginMu.Lock()
		defer a.pluginMu.Unlock()
		if a.pluginWindows[key] == p {
			delete(a.pluginWindows, key)
			emit(false)
		}
	}()
	return nil
}

// Borrow only the channel for a live tab. Without a terminal, own the
// transport until the child exits or closes its SFTP stream.
func (a *App) pluginSFTP(mode, sessionID string, input SSHSessionInput) (map[string]string, func(), error) {
	var channel io.ReadWriteCloser
	var err error
	if sessionID != "" {
		channel, err = a.sessions.OpenSFTPChannel(sessionID, input.ResourceID)
	} else if mode == "on-demand" {
		client, resource, prepared, e := a.dialSFTPResource(input)
		if e != nil {
			return nil, nil, e
		}
		ch, e := termsession.OpenSFTPChannel(client)
		if e != nil {
			client.Close()
			return nil, nil, e
		}
		if auth := authPreferenceFromSessionInput(prepared); auth != nil && hasExplicitAuth(input) {
			_ = a.service.SetResourceAuth(resource.ID, *auth)
		}
		channel = struct {
			io.ReadWriter
			io.Closer
		}{ch, client}
	} else {
		return nil, nil, errors.New("an active SSH session is required")
	}
	if err != nil {
		return nil, nil, err
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		channel.Close()
		return nil, nil, err
	}
	cleanup := sync.OnceFunc(func() { listener.Close(); channel.Close() })
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		cleanup()
		return nil, nil, err
	}
	token := hex.EncodeToString(secret[:])
	go bridgeSFTP(listener, channel, token)
	return map[string]string{"address": listener.Addr().String(), "token": token}, cleanup, nil
}

// Expose one authenticated SFTP channel to its child, never SSH credentials.
func bridgeSFTP(listener *net.TCPListener, remote io.ReadWriteCloser, token string) {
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

func (a *App) stopPluginWindows() {
	a.pluginMu.Lock()
	list := a.pluginWindows
	a.pluginWindows = nil
	a.pluginMu.Unlock()
	for _, p := range list {
		p.Stop(context.Background())
	}
}
