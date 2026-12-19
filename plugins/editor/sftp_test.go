package editor

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

func TestSFTPSaveAndConflict(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "config")
	if err := os.WriteFile(name, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	host, peer := net.Pipe()
	server, err := sftp.NewServer(peer, sftp.WithServerWorkingDirectory(dir))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); defer peer.Close(); _ = server.Serve() }()
	defer func() { host.Close(); <-done }()
	client, err := sftp.NewClientPipe(host, host)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	r := SFTPRemote{client}
	ctx := context.Background()
	doc, err := Open(ctx, r, "config")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(ctx, r, "second"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("third"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(ctx, r, "fourth"); !errors.Is(err, ErrConflict) {
		t.Fatalf("save: %v", err)
	}
	data, err := os.ReadFile(name)
	if err != nil || string(data) != "third" {
		t.Fatalf("remote = %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("staging leftovers: %v, %v", entries, err)
	}
	copy, err := r.Create("copy", "draft")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Create("copy", "overwrite"); err == nil {
		t.Fatal("replaced existing destination")
	}
	if err = copy.Save(ctx, r, "revised"); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "copy")); err != nil || string(content) != "revised" {
		t.Fatalf("copy: %q, %v", content, err)
	}
	from, to := filepath.Join(dir, "copy"), filepath.Join(dir, "renamed")
	docs := map[string]*Document{from: copy}
	if err := r.RenameFile(from, name, docs); err == nil {
		t.Fatal("renamed over existing file")
	}
	if err := r.RenameFile(from, to, docs); err != nil {
		t.Fatal(err)
	}
	if docs[from] != nil || docs[to] != copy {
		t.Fatal("lost open document")
	}
	if err := copy.Save(ctx, r, "after rename"); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(to); err != nil || string(content) != "after rename" {
		t.Fatalf("renamed: %q, %v", content, err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatal("old path still exists")
	}
	for _, invalid := range []string{dir, "relative", dir + "/../config", "/"} {
		if err := r.DeleteFile(invalid, docs); err == nil {
			t.Fatalf("accepted %q for deletion", invalid)
		}
	}
	docs[name] = doc
	if err := r.DeleteFile(name, docs); !errors.Is(err, ErrConflict) || docs[name] == nil {
		t.Fatalf("expected a conflict for a modified file: %v", err)
	}
	if err := r.DeleteFile(to, docs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(to); !os.IsNotExist(err) || docs[to] != nil {
		t.Fatal("deleted file or its draft still exists")
	}
	if _, err := r.Create(to, "new"); err != nil {
		t.Fatal(err)
	}
}
