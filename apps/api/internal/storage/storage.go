package storage

import (
	"context"
	"io"
)

// StorageProvider abstracts file persistence so v1 local disk can later be swapped for S3/R2.
type StorageProvider interface {
	Save(ctx context.Context, filename string, contentType string, r io.Reader) (string, error)
	Delete(ctx context.Context, publicURL string) error
}

