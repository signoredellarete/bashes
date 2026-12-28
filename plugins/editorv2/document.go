// Package editor implements the document lifecycle independently of the editor
// window. A Remote is bound to one authenticated editor session by the host.
package editor

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxDocumentBytes = 4 << 20

var (
	ErrConflict = errors.New("remote file changed since it was opened")
	ErrNotText  = errors.New("editor requires UTF-8 text without NUL bytes")
	ErrTooLarge = errors.New("file exceeds editor size limit")
)

// ReadText must enforce the limit while reading and reject non-regular files.
// Replace stages the write, checks the expected revision before promotion,
// and leaves the original intact on failure. A missing target is a conflict.
type Remote interface {
	ReadText(ctx context.Context, path string, limit int) (string, error)
	Replace(ctx context.Context, path string, expected [32]byte, text string) error
}

// Document is owned by a single editing window. Save operations are serialized
// by its caller. No temp files or secret-bearing session data are exported.
type Document struct {
	path string
	base string
}

func validate(text string) error {
	if len(text) > MaxDocumentBytes {
		return ErrTooLarge
	}
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return ErrNotText
	}
	return nil
}

func Open(ctx context.Context, remote Remote, path string) (*Document, error) {
	text, err := remote.ReadText(ctx, path, MaxDocumentBytes)
	if err != nil {
		return nil, err
	}
	if err := validate(text); err != nil {
		return nil, err
	}
	return &Document{path: path, base: text}, nil
}

func (d *Document) Original() string { return d.base }

func (d *Document) Save(ctx context.Context, remote Remote, draft string) error {
	if err := validate(draft); err != nil {
		return err
	}
	if draft == d.base {
		return nil
	}
	if err := remote.Replace(ctx, d.path, sha256.Sum256([]byte(d.base)), draft); err != nil {
		return err
	}
	d.base = draft
	return nil
}
