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
	if err := r.Client.Chmod(temp, info.Mode().Perm()); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := r.Client.PosixRename(temp, name); err != nil {
		return fmt.Errorf("replace remote file: %w", err)
	}
	return nil
}
