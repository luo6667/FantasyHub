package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

const MaxDocumentBytes = 32 << 20

type DocumentFiles interface {
	Save(context.Context, uuid.UUID, model.SourceType, io.Reader) (path string, size int64, err error)
	Remove(string) error
	Open(string) (*os.File, error)
}

type DiskDocuments struct{ directory string }

func NewDiskDocuments(directory string) DiskDocuments {
	return DiskDocuments{directory: directory}
}

func (d DiskDocuments) Save(ctx context.Context, id uuid.UUID, source model.SourceType, input io.Reader) (string, int64, error) {
	suffix := ".md"
	switch source {
	case model.SourceTypePDF:
		suffix = ".pdf"
	}
	directory, err := filepath.Abs(d.directory)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", 0, err
	}
	path := filepath.Join(directory, id.String()+suffix)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", 0, err
	}
	size, err := io.Copy(file, io.LimitReader(uploadReader{ctx, input}, MaxDocumentBytes+1))
	err = errors.Join(err, file.Close())
	if err == nil && (size == 0 || size > MaxDocumentBytes) {
		err = fmt.Errorf("%w: upload must contain between 1 byte and 32 MiB", ErrInvalidInput)
	}
	if err != nil {
		return "", 0, errors.Join(err, os.Remove(path))
	}
	return path, size, nil
}

func (d DiskDocuments) uploadPath(path string) (string, error) {
	clean, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	directory, err := filepath.Abs(d.directory)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(directory, clean)
	if err != nil || !filepath.IsLocal(rel) || rel != filepath.Base(rel) || rel == "." {
		return "", errors.New("upload path is outside the document directory")
	}
	ext := filepath.Ext(rel)
	if ext != ".md" && ext != ".pdf" {
		return "", errors.New("invalid upload file extension")
	}
	if _, err := uuid.Parse(rel[:len(rel)-len(ext)]); err != nil {
		return "", errors.New("upload filename is not a document ID")
	}
	return clean, nil
}

func (d DiskDocuments) Open(path string) (*os.File, error) {
	clean, err := d.uploadPath(path)
	if err != nil {
		return nil, err
	}
	before, err := os.Lstat(clean)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errors.New("invalid document file")
	}
	file, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		_ = file.Close()
		return nil, errors.New("invalid document file")
	}
	return file, nil
}

func (d DiskDocuments) Remove(path string) error {
	clean, err := d.uploadPath(path)
	if err != nil {
		return err
	}
	if err := os.Remove(clean); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type uploadReader struct {
	ctx   context.Context
	input io.Reader
}

func (r uploadReader) Read(dst []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.input.Read(dst)
}
