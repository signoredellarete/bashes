package editor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	"github.com/pkg/sftp"
)

// SFTPRemote uses the tab's dedicated client, never a Files transfer session.
type SFTPRemote struct{ Client *sftp.Client }

func (r SFTPRemote) DeleteFile(name string, documents map[string]*Document) error {
	if !path.IsAbs(name) || path.Clean(name) != name || name == "/" {
		return errors.New("invalid remote file path")
	}
	info, err := r.Client.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("only regular files can be deleted")
	}
	if doc := documents[name]; doc != nil {
		current, err := r.ReadText(context.Background(), name, MaxDocumentBytes)
		if err != nil {
			return err
		}
		if current != doc.Original() {
			return ErrConflict
		}
	}
	if err := r.Client.Remove(name); err != nil {
		return err
	}
	delete(documents, name)
	return nil
}

// RenameFile keeps the open document's revision, so a later save still
// detects changes made by another client before the rename.
func (r SFTPRemote) RenameFile(from, to string, documents map[string]*Document) error {
	for _, name := range []string{from, to} {
		if !path.IsAbs(name) || path.Clean(name) != name || name == "/" {
			return errors.New("invalid remote file path")
		}
	}
	info, err := r.Client.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("only regular files can be renamed")
	}
	if from == to {
		return nil
	}
	if _, err := r.Client.Lstat(to); err == nil {
		return errors.New("destination already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	// Use ordinary SFTP rename, not the overwrite-capable POSIX extension.
	if err := r.Client.Rename(from, to); err != nil {
		return err
	}
	delete(documents, to)
	if doc := documents[from]; doc != nil {
		delete(documents, from)
		doc.path = to
		documents[to] = doc
	}
	return nil
}

func (r SFTPRemote) ReadText(ctx context.Context, name string, limit int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := r.Client.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("editor requires a regular file")
	}
	if limit < 0 || limit > MaxDocumentBytes {
		return "", ErrTooLarge
	}
	if info.Size() > int64(limit) {
		return "", ErrTooLarge
	}
	f, err := r.Client.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", ErrTooLarge
	}
	return string(data), ctx.Err()
}

func (r SFTPRemote) Replace(ctx context.Context, name string, expected [32]byte, draft string) error {
	if err := validate(draft); err != nil {
		return err
	}
	if _, ok := r.Client.HasExtension("posix-rename@openssh.com"); !ok {
		return errors.New("server does not support safe atomic replacement")
	}
	check := func() error {
		text, err := r.ReadText(ctx, name, MaxDocumentBytes)
		if os.IsNotExist(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if sha256.Sum256([]byte(text)) != expected {
			return ErrConflict
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	info, err := r.Client.Lstat(name)
	if err != nil {
		return err
	}
	return r.stage(name, draft, info.Mode().Perm(), func(temp string) error {
		if err := check(); err != nil {
			return err
		}
		return r.Client.PosixRename(temp, name)
	})
}

// Link a completed private draft without replacing a concurrently created file.
func (r SFTPRemote) Create(name, draft string) (*Document, error) {
	if err := validate(draft); err != nil {
		return nil, err
	}
	err := r.stage(name, draft, 0600, func(temp string) error { return r.Client.Link(temp, name) })
	if err != nil {
		return nil, fmt.Errorf("create new file (requires server hard-link support): %w", err)
	}
	return &Document{path: name, base: draft}, nil
}

func (r SFTPRemote) stage(name, draft string, mode os.FileMode, promote func(string) error) error {
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	// Use a private staging directory: a server's default create mode may
	// otherwise expose a partially written configuration to other users.
	dir := path.Join(path.Dir(name), ".bashes-edit-"+hex.EncodeToString(suffix[:]))
	if err := r.Client.Mkdir(dir); err != nil {
		return err
	}
	defer r.Client.RemoveDirectory(dir)
	if err := r.Client.Chmod(dir, 0700); err != nil {
		return err
	}
	temp := path.Join(dir, "draft")
	f, err := r.Client.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	defer r.Client.Remove(temp)
	_, writeErr := io.WriteString(f, draft)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := r.Client.Chmod(temp, mode); err != nil {
		return err
	}
	return promote(temp)
}
