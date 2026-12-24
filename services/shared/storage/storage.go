package storage

import (
	"context"
	"errors"
	"io"
)

var (
	ErrObjectNotFound       = errors.New("objeto não encontrado no storage")
	ErrInvalidStorageKey    = errors.New("chave de armazenamento inválida")
	ErrInvalidStorageConfig = errors.New("configuração de storage inválida")
	ErrObjectAlreadyExists  = errors.New("objeto já existente no storage")
)

// StoredObject descreve um objeto gravado de forma imutável no storage.
type StoredObject struct {
	StorageKey  string `json:"storage_key"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	ContentType string `json:"content_type"`
}

// StoredObjectMeta contém metadados básicos retornados na leitura de um objeto.
type StoredObjectMeta struct {
	StorageKey string
	SizeBytes  int64
}

// StorageAdapter abstrai o armazenamento imutável de arquivos originais e derivados.
type StorageAdapter interface {
	PutImmutable(ctx context.Context, workspaceID, objectID, sha256Hex, contentType string, data io.Reader) (StoredObject, error)
	Get(ctx context.Context, storageKey string) (io.ReadCloser, StoredObjectMeta, error)
	Exists(ctx context.Context, storageKey string) (bool, error)
}

// DeletableStorageAdapter estende StorageAdapter com operações idempotentes de remoção.
type DeletableStorageAdapter interface {
	StorageAdapter
	Delete(ctx context.Context, storageKey string) error
	DeletePrefix(ctx context.Context, prefix string) error
}
