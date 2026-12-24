package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// S3Config define os parâmetros de conexão para armazenamento compatível com S3.
type S3Config struct {
	Endpoint        string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	UsePathStyle    bool
}

// S3StorageAdapter fornece a estrutura plugável para buckets compatíveis com S3.
type S3StorageAdapter struct {
	cfg S3Config
}

// NewS3StorageAdapter valida de forma fail-closed as credenciais e configuração S3 obrigatórias.
func NewS3StorageAdapter(cfg S3Config) (*S3StorageAdapter, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, fmt.Errorf("%w: S3_BUCKET obrigatório", ErrInvalidStorageConfig)
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, fmt.Errorf("%w: S3_REGION obrigatório", ErrInvalidStorageConfig)
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, fmt.Errorf("%w: credenciais S3 obrigatórias", ErrInvalidStorageConfig)
	}
	return &S3StorageAdapter{cfg: cfg}, nil
}

func (a *S3StorageAdapter) PutImmutable(ctx context.Context, _, _, _, _ string, _ io.Reader) (StoredObject, error) {
	if err := ctx.Err(); err != nil {
		return StoredObject{}, err
	}
	return StoredObject{}, errors.New("driver S3 requer cliente S3 habilitado no ambiente")
}

func (a *S3StorageAdapter) Get(ctx context.Context, _ string) (io.ReadCloser, StoredObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return nil, StoredObjectMeta{}, err
	}
	return nil, StoredObjectMeta{}, errors.New("driver S3 requer cliente S3 habilitado no ambiente")
}

func (a *S3StorageAdapter) Exists(ctx context.Context, _ string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return false, errors.New("driver S3 requer cliente S3 habilitado no ambiente")
}

func (a *S3StorageAdapter) Delete(ctx context.Context, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("driver S3 requer cliente S3 habilitado no ambiente")
}

func (a *S3StorageAdapter) DeletePrefix(ctx context.Context, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("driver S3 requer cliente S3 habilitado no ambiente")
}

var _ DeletableStorageAdapter = (*S3StorageAdapter)(nil)
