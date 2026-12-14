//go:build editorwindow

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"github.com/signoredellarete/bashes/internal/plugin"
	editor "github.com/signoredellarete/bashes/plugins/editor"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

type Entry struct {
	Name      string
	Directory bool
}
type Window struct {
	mu     sync.Mutex
	remote editor.SFTPRemote
	doc    *editor.Document
	name   string
	dirty  atomic.Bool
}

func (w *Window) Home() (string, error) { return w.remote.Client.Getwd() }
func (w *Window) List(dir string) ([]Entry, error) {
	files, err := w.remote.Client.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, f := range files {
		if f.IsDir() || f.Mode().IsRegular() {
			entries = append(entries, Entry{f.Name(), f.IsDir()})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Directory != entries[j].Directory {
			return entries[i].Directory
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}
func (w *Window) Open(name string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !path.IsAbs(name) {
		return "", errors.New("absolute path required")
	}
	doc, err := editor.Open(context.Background(), w.remote, name)
	if err != nil {
		return "", err
	}
	w.doc = doc
	w.name = name
	return doc.Original(), nil
}
func (w *Window) Save(text string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.doc == nil {
		return errors.New("open a file first")
	}
	return w.doc.Save(context.Background(), w.remote, text)
}
func (w *Window) Dirty(value bool) { w.dirty.Store(value) }

// Compare adopts the revision displayed in the diff, never a later revision.
// Save will still reject another concurrent change.
func (w *Window) Compare() (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.doc == nil {
		return "", errors.New("open a file first")
	}
	doc, err := editor.Open(context.Background(), w.remote, w.name)
	if err != nil {
		return "", err
	}
	w.doc = doc
	return doc.Original(), nil
}
func respond(id string, result any) error {
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}
func run() error {
	scanner := bufio.NewScanner(os.Stdin)
	next := func() (plugin.Request, error) {
		var r plugin.Request
		if !scanner.Scan() {
			return r, io.EOF
		}
		return r, json.Unmarshal(scanner.Bytes(), &r)
	}
	req, err := next()
	if err != nil || req.Method != "hello" {
		return errors.New("missing plugin handshake")
	}
	if err = respond(req.ID, plugin.HelloResponse{APIVersion: 1, PluginID: "org.bashes.editor", Version: "0.1.0", Capabilities: []plugin.Capability{"remote-editor"}}); err != nil {
		return err
	}
	req, err = next()
	if err != nil || req.Method != "open" {
		return errors.New("missing editor session")
	}
	var args struct{ Address, Token string }
	if err = json.Unmarshal(req.Params, &args); err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp4", args.Address, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = io.WriteString(conn, args.Token); err != nil {
		return err
	}
	client, err := sftp.NewClientPipe(conn, conn)
	if err != nil {
		return err
	}
	defer client.Close()
	w := &Window{remote: editor.SFTPRemote{Client: client}}
	return wails.Run(&options.App{Title: "Bashes Editor", Width: 1000, Height: 720, AssetServer: &assetserver.Options{Assets: os.DirFS("ui")}, Bind: []interface{}{w},
		OnDomReady: func(ctx context.Context) {
			respond(req.ID, true)
			go func() {
				for {
					r, err := next()
					if err != nil || r.Method == "shutdown" {
						conn.Close()
						if !w.dirty.Load() {
							rt.Quit(ctx)
						}
						return
					}
					if r.Method == "focus" {
						rt.WindowUnminimise(ctx)
						rt.WindowShow(ctx)
						rt.WindowSetAlwaysOnTop(ctx, true)
						rt.WindowSetAlwaysOnTop(ctx, false)
						respond(r.ID, true)
					}
				}
			}()
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if !w.dirty.Load() {
				return false
			}
			choice, err := rt.MessageDialog(ctx, rt.MessageDialogOptions{Type: rt.QuestionDialog, Title: "Unsaved changes", Message: "Discard your changes and close Editor?", Buttons: []string{"Discard", "Cancel"}, DefaultButton: "Cancel", CancelButton: "Cancel"})
			return err != nil || choice != "Discard"
		}})
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
