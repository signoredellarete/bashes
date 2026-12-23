package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func unpack(data []byte, dir, id string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	for count := 0; count < 8192; count++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if name == id && h.Typeflag == tar.TypeDir {
			continue
		}
		rel, ok := strings.CutPrefix(name, id+"/")
		local, err := filepath.Localize(rel)
		if !ok || err != nil || !fs.ValidPath(rel) || rel == "." || strings.ContainsAny(rel, "\\:") {
			return errors.New("invalid plugin archive path")
		}
		dest := filepath.Join(dir, local)
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(dest, 0700)
		case tar.TypeReg:
			total += h.Size
			if total > 256<<20 || h.Size < 0 {
				return errors.New("expanded plugin exceeds size limit")
			}
			if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				return err
			}
			mode := fs.FileMode(0600)
			if h.Mode&0111 != 0 {
				mode = 0700
			}
			f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if e != nil {
				return e
			}
			_, e = io.CopyN(f, tr, h.Size)
			err = errors.Join(e, f.Close())
		default:
			return errors.New("unsupported entry in plugin archive")
		}
		if err != nil {
			return err
		}
	}
	return errors.New("too many plugin archive entries")
}

func (r *Registry) Install(o Offer, data []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !managedID(o.ID) {
		return errors.New("unknown official plugin")
	}
	if err := os.MkdirAll(r.root, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(filepath.Dir(r.root), ".plugin-install-")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(work)
		}
	}()
	next := filepath.Join(work, "new")
	if err = os.Mkdir(next, 0700); err != nil {
		return err
	}
	if err = unpack(data, next, o.ID); err != nil {
		return err
	}
	m, err := LoadManifest(next)
	if err != nil {
		return err
	}
	if m.ID != o.ID || m.Version != o.Version || !m.CompatibleWith(r.hostAPIVersion) {
		return errors.New("package does not match the advertised plugin or host API")
	}
	if _, err = m.Executable(next, r.goos, r.goarch); err != nil {
		return err
	}
	dest := filepath.Join(r.root, o.ID)
	backup := filepath.Join(work, "previous")
	inv, err := r.inventory()
	if err != nil {
		return err
	}
	for _, item := range inv.Plugins {
		if item.ID != o.ID {
			continue
		}
		if item.Directory != "" && filepath.Clean(item.Directory) != dest {
			return errors.New("existing plugin is installed in another directory")
		}
		if item.Version != "" && !newer(o.Version, item.Version) {
			return errors.New("this plugin version or a newer one is already installed")
		}
		// Do not change consent on a failed install. Ask for explicit disablement
		// before updating if the previous permission grant is insufficient.
		if item.Enabled {
			if action := m.ToolbarAction(); action != nil && action.Connection != "none" &&
				(item.Action == nil || item.Action.Connection == "none" || (item.Action.Connection == "existing" && action.Connection == "on-demand")) {
				return errors.New("new SSH access requested: disable the current plugin, update it, then enable it again")
			}
			known := stringSet(item.Permissions)
			if !item.Available {
				return errors.New("disable the missing plugin before reinstalling")
			}
			for _, p := range m.Permissions {
				if _, ok := known[string(p)]; !ok {
					return errors.New("new permissions requested: disable the current plugin, update it, then enable it again")
				}
			}
		}
	}
	old := false
	if info, e := os.Lstat(dest); e == nil {
		if !info.IsDir() {
			return errors.New("invalid plugin destination")
		}
		if existing, readErr := LoadManifest(dest); readErr != nil || existing.ID != o.ID {
			return errors.New("refusing to replace an unrecognized directory")
		}
		if e = os.Rename(dest, backup); e != nil {
			return e
		}
		old = true
	} else if !os.IsNotExist(e) {
		return e
	}
	if err = os.Rename(next, dest); err != nil {
		if old {
			if e := os.Rename(backup, dest); e != nil {
				cleanup = false
				return fmt.Errorf("install failed; previous plugin retained at %s: %w", backup, e)
			}
		}
		return err
	}
	return nil
}

// Uninstall only accepts package IDs supported by the managed installer.
func (r *Registry) Uninstall(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !managedID(id) {
		return errors.New("unknown managed plugin")
	}
	settings, err := r.settings.Load()
	if err != nil {
		return err
	}
	if _, enabled := stringSet(settings.EnabledPlugins)[id]; enabled {
		return errors.New("disable the plugin before uninstalling it")
	}
	dir := filepath.Join(r.root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("invalid plugin directory")
	}
	m, err := LoadManifest(dir)
	if err != nil || m.ID != id {
		return errors.New("refusing to remove an unrecognized package")
	}
	return os.RemoveAll(dir)
}
