package editor

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
)

type memoryRemote struct{ text string }

func (r *memoryRemote) ReadText(context.Context, string, int) (string, error) { return r.text, nil }
func (r *memoryRemote) Replace(_ context.Context, _ string, expected [32]byte, text string) error {
	if sha256.Sum256([]byte(r.text)) != expected {
		return ErrConflict
	}
	r.text = text
	return nil
}

func TestIndependentEditorsDetectConflictingSaves(t *testing.T) {
	ctx := context.Background()
	r := &memoryRemote{"original"}
	a, err := Open(ctx, r, "/example")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, r, "/example")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Save(ctx, r, "edited"); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(ctx, r, "other"); !errors.Is(err, ErrConflict) {
		t.Fatalf("save: %v", err)
	}
	if r.text != "edited" || b.Original() != "original" {
		t.Fatal("conflict overwrote remote or baseline")
	}
	if err := a.Save(ctx, r, "next"); err != nil {
		t.Fatal(err)
	}
}

func TestRejectUnsupportedText(t *testing.T) {
	for _, text := range []string{"a\x00b", "\xff", strings.Repeat("x", MaxDocumentBytes+1)} {
		if _, err := Open(context.Background(), &memoryRemote{text}, "/file"); err == nil {
			t.Fatal("unexpected success")
		}
	}
}
