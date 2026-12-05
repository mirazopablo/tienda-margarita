package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var allowedExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// LocalStorage saves uploaded files to a local directory and returns their public URL path.
type LocalStorage struct {
	baseDir string
}

// NewLocalStorage ensures baseDir exists and returns a LocalStorage instance.
func NewLocalStorage(baseDir string) (*LocalStorage, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	return &LocalStorage{baseDir: baseDir}, nil
}

// Save writes an image stream with a randomized filename and returns `/uploads/<file>`.
func (s *LocalStorage) Save(_ context.Context, _ string, contentType string, r io.Reader) (string, error) {
	ext, ok := allowedExtensions[strings.ToLower(contentType)]
	if !ok {
		return "", fmt.Errorf("unsupported content type: %s", contentType)
	}

	token, err := randomHex(16)
	if err != nil {
		return "", fmt.Errorf("generate filename: %w", err)
	}

	filename := token + ext
	targetPath := filepath.Join(s.baseDir, filename)

	dst, err := os.Create(targetPath)
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, r); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}

	return "/uploads/" + filename, nil
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

