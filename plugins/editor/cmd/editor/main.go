//go:build editorwindow

package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"github.com/signoredellarete/bashes/internal/plugin"
	editor "github.com/signoredellarete/bashes/plugins/editor"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

type Entry struct {
	Name      string
	Directory bool
}
type Window struct {
	documents  map[string]*editor.Document
	mu         sync.Mutex
	remote     editor.SFTPRemote
	doc        *editor.Document
	name       string
	target     *editor.Document
	targetName string
	dirty      atomic.Bool
}

var packageID = "org.bashes.editor"
var packageVersion = "0.2.0"
var windowTitle = "Bashes Editor"
var previewRun string

//go:embed editor.png
var editorIcon []byte

var setDockIcon = func() {}

func (w *Window) AvailableUpdate() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return plugin.UpdateFor(ctx, packageID, packageVersion, previewRun)
}

func (w *Window) RemoteStat(name string) (map[string]int64, error) {
	f, err := w.remote.Client.Lstat(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	kind := int64(1)
	if f.IsDir() {
		kind = 2
	} else if !f.Mode().IsRegular() {
		return nil, errors.New("unsupported remote file type")
	}
	return map[string]int64{"type": kind, "size": f.Size(), "mtime": f.ModTime().UnixMilli(), "ctime": 0}, nil
}
func (w *Window) ReadDocument(name string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	doc, err := editor.Open(context.Background(), w.remote, name)
	if err != nil {
		return "", err
	}
	if w.documents == nil {
		w.documents = make(map[string]*editor.Document)
	}
	// A background reread must not advance the revision protecting an existing draft.
	if w.documents[name] == nil {
		w.documents[name] = doc
	}
	return doc.Original(), nil
}
func (w *Window) WriteDocument(name, text string) error {
	return w.WriteWorkbenchDocument(name, text, false, true)
}

func (w *Window) DeleteFile(name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.remote.DeleteFile(name, w.documents)
}

func (w *Window) RenameFile(from, to string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.remote.RenameFile(from, to, w.documents)
}

func (w *Window) WriteWorkbenchDocument(name, text string, create, overwrite bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !path.IsAbs(name) || path.Clean(name) != name {
		return errors.New("invalid remote destination")
	}
	doc := w.documents[name]
	if doc != nil {
		if !overwrite {
			return errors.New("remote destination already exists")
		}
		return doc.Save(context.Background(), w.remote, text)
	}
	if !create {
		return errors.New("open the remote file before saving")
	}
	// Never overwrite an unread destination: there is no revision to compare.
	doc, err := w.remote.Create(name, text)
	if err != nil {
		return fmt.Errorf("save to a new name, or open the destination first: %w", err)
	}
	if w.documents == nil {
		w.documents = make(map[string]*editor.Document)
	}
	w.documents[name] = doc
	return nil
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

// Hold the destination revision while the user confirms an overwrite.
func (w *Window) PrepareSaveAs(name string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.target = nil
	w.targetName = ""
	if w.doc == nil || !path.IsAbs(name) || path.Clean(name) != name {
		return false, errors.New("choose an absolute remote file path")
	}
	if name == w.name {
		return false, errors.New("use Save for the current file")
	}
	target, err := editor.Open(context.Background(), w.remote, name)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	w.targetName = name
	w.target = target
	return target != nil, nil
}
func (w *Window) SaveAs(name, text string, replace bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if name == "" || w.targetName != name {
		return errors.New("select a destination first")
	}
	target := w.target
	w.target = nil
	w.targetName = ""
	var err error
	if target == nil {
		target, err = w.remote.Create(name, text)
	} else if replace {
		err = target.Save(context.Background(), w.remote, text)
	} else {
		return errors.New("overwrite not confirmed")
	}
	if err != nil {
		return err
	}
	w.name = name
	w.doc = target
	return nil
}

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
	if err = respond(req.ID, plugin.HelloResponse{APIVersion: 1, PluginID: packageID, Version: packageVersion, Capabilities: []plugin.Capability{"remote-editor"}}); err != nil {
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
	if runtime.GOOS == "linux" && packageID == "org.bashes.editorv2" {
		if err := registerDesktopIcon(editorIcon); err != nil {
			fmt.Fprintln(os.Stderr, "Remote Editor desktop icon:", err)
		}
	}
	var appMenu *menu.Menu
	var windowContext atomic.Pointer[context.Context]
	if runtime.GOOS == "darwin" && packageID == "org.bashes.editorv2" {
		appMenu = menu.NewMenu()
		appMenu.Append(menu.AppMenu())
		file := appMenu.AddSubmenu("File")
		command := func(id string) func(*menu.CallbackData) {
			return func(*menu.CallbackData) {
				if ctx := windowContext.Load(); ctx != nil {
					rt.EventsEmit(*ctx, "editor:file-command", id)
				}
			}
		}
		file.AddText("New Text File", keys.CmdOrCtrl("n"), command("workbench.action.files.newUntitledFile"))
		file.AddText("Save", keys.CmdOrCtrl("s"), command("workbench.action.files.save"))
		file.AddText("Save As…", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), command("workbench.action.files.saveAs"))
		appMenu.Append(menu.EditMenu())
		appMenu.AddSubmenu("Go").AddText("Go to File…", keys.CmdOrCtrl("p"), command("workbench.action.quickOpen"))
		appMenu.Append(menu.WindowMenu())
	}
	return wails.Run(&options.App{Title: windowTitle, Menu: appMenu, Width: 1000, Height: 720, AssetServer: &assetserver.Options{Assets: os.DirFS("ui")}, Bind: []interface{}{w},
		Linux: &linux.Options{Icon: editorIcon, ProgramName: editorAppID},
		OnDomReady: func(ctx context.Context) {
			setDockIcon()
			windowContext.Store(&ctx)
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
						rt.EventsEmit(ctx, "editor:invoked")
					}
				}
			}()
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if !w.dirty.Load() {
				return false
			}
			// Wails uses fixed Yes/No responses for Windows question dialogs.
			choice, err := rt.MessageDialog(ctx, rt.MessageDialogOptions{
				Type:          rt.QuestionDialog,
				Title:         "Unsaved changes",
				Message:       "Discard all unsaved changes and close the editor?",
				Buttons:       []string{"Yes", "No"},
				DefaultButton: "No",
				CancelButton:  "No",
			})
			return err != nil || choice != "Yes"
		}})
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
