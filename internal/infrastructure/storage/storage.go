package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
)

// ObjectMeta describes a stored object.
type ObjectMeta struct {
	Key         string    `json:"key"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ObjectStorage defines a provider-agnostic interface for employee documents, receipts, and payslip PDFs.
type ObjectStorage interface {
	Put(ctx context.Context, key string, r io.Reader, contentType string) (ObjectMeta, error)
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	URL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// New creates the configured ObjectStorage implementation.
func New(cfg config.StorageConfig) (ObjectStorage, error) {
	switch cfg.Driver {
	case "local":
		return NewLocalStorage(cfg.LocalDir, cfg.BaseURL)
	case "s3":
		return NewS3Storage(cfg), nil
	default:
		return nil, fmt.Errorf("unsupported storage driver: %s", cfg.Driver)
	}
}

// LocalStorage stores objects on the local filesystem (ideal for development and single-node deployments).
type LocalStorage struct {
	rootDir string
	baseURL string
}

func NewLocalStorage(rootDir, baseURL string) (*LocalStorage, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve local storage dir: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create local storage dir: %w", err)
	}
	return &LocalStorage{
		rootDir: absRoot,
		baseURL: strings.TrimRight(baseURL, "/"),
	}, nil
}

func (s *LocalStorage) safePath(key string) (string, error) {
	clean := filepath.Clean(strings.TrimLeft(key, "/"))
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", errors.New("invalid object key")
	}
	full := filepath.Join(s.rootDir, clean)
	if !strings.HasPrefix(full, s.rootDir+string(filepath.Separator)) {
		return "", errors.New("object key escapes storage root")
	}
	return full, nil
}

func (s *LocalStorage) Put(_ context.Context, key string, r io.Reader, contentType string) (ObjectMeta, error) {
	path, err := s.safePath(key)
	if err != nil {
		return ObjectMeta{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return ObjectMeta{}, fmt.Errorf("create parent dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return ObjectMeta{}, fmt.Errorf("open object file: %w", err)
	}
	defer func() { _ = f.Close() }()

	n, err := io.Copy(f, r)
	if err != nil {
		return ObjectMeta{}, fmt.Errorf("write object: %w", err)
	}
	return ObjectMeta{
		Key:         key,
		Size:        n,
		ContentType: contentType,
		UpdatedAt:   time.Now().UTC(),
	}, nil
}

func (s *LocalStorage) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := s.safePath(key)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (s *LocalStorage) Delete(_ context.Context, key string) error {
	path, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *LocalStorage) URL(_ context.Context, key string, _ time.Duration) (string, error) {
	if _, err := s.safePath(key); err != nil {
		return "", err
	}
	if s.baseURL != "" {
		return s.baseURL + "/" + strings.TrimLeft(key, "/"), nil
	}
	return "file://" + filepath.Join(s.rootDir, strings.TrimLeft(key, "/")), nil
}

// S3Storage is a configured S3-compatible storage adapter placeholder ready for AWS SDK v2 wiring in Phase 4.
type S3Storage struct {
	cfg config.StorageConfig
}

func NewS3Storage(cfg config.StorageConfig) *S3Storage {
	return &S3Storage{cfg: cfg}
}

func (s *S3Storage) Put(context.Context, string, io.Reader, string) (ObjectMeta, error) {
	return ObjectMeta{}, errors.New("s3 storage driver requires aws-sdk-go-v2 adapter wiring")
}

func (s *S3Storage) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("s3 storage driver requires aws-sdk-go-v2 adapter wiring")
}

func (s *S3Storage) Delete(context.Context, string) error {
	return errors.New("s3 storage driver requires aws-sdk-go-v2 adapter wiring")
}

func (s *S3Storage) URL(_ context.Context, key string, _ time.Duration) (string, error) {
	if s.cfg.Endpoint != "" {
		return fmt.Sprintf("%s/%s/%s", strings.TrimRight(s.cfg.Endpoint, "/"), s.cfg.Bucket, strings.TrimLeft(key, "/")), nil
	}
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.cfg.Bucket, s.cfg.Region, strings.TrimLeft(key, "/")), nil
}
