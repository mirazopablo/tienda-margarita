package storage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStorageSaveAndDelete(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatalf("NewLocalStorage() error = %v", err)
	}

	ctx := context.Background()

	if _, err := store.Save(ctx, "bad.txt", "text/plain", strings.NewReader("nope")); err == nil {
		t.Fatal("expected unsupported content type error")
	}

	publicURL, err := store.Save(ctx, "photo.jpg", "image/jpeg", bytes.NewReader([]byte("fake-jpeg")))
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if !strings.HasPrefix(publicURL, "/uploads/") || !strings.HasSuffix(publicURL, ".jpg") {
		t.Fatalf("unexpected publicURL: %s", publicURL)
	}

	savedFile := filepath.Join(dir, strings.TrimPrefix(publicURL, "/uploads/"))
	if _, err := os.Stat(savedFile); err != nil {
		t.Fatalf("expected file on disk, got err = %v", err)
	}

	if err := store.Delete(ctx, "/uploads/../escape.jpg"); err == nil {
		t.Fatal("expected path traversal delete to fail")
	}

	if err := store.Delete(ctx, publicURL); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(savedFile); !os.IsNotExist(err) {
		t.Fatalf("expected file to be deleted, stat err = %v", err)
	}

	// Deleting a missing file should be idempotent.
	if err := store.Delete(ctx, publicURL); err != nil {
		t.Fatalf("expected idempotent Delete(), got %v", err)
	}
}

