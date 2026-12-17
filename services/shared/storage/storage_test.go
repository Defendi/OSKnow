package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestFilesystemStorageAdapter_PutGetExists(t *testing.T) {
	root := t.TempDir()
	adapter, err := NewFilesystemStorageAdapter(root)
	if err != nil {
		t.Fatalf("erro ao criar adapter: %v", err)
	}

	payload := []byte("conteudo-original-imutavel")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	ctx := context.Background()
	wsID := "11111111-1111-4111-8111-111111111111"

	obj, err := adapter.PutImmutable(ctx, wsID, "obj-1", hexSum, "text/plain", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("erro no PutImmutable: %v", err)
	}
	if obj.SHA256 != hexSum || obj.SizeBytes != int64(len(payload)) {
		t.Fatalf("metadados inválidos: %+v", obj)
	}

	// Regravação com mesmo hash deve ser idempotente e não falhar
	obj2, err := adapter.PutImmutable(ctx, wsID, "obj-1", hexSum, "text/plain", bytes.NewReader(payload))
	if err != nil || obj2.StorageKey != obj.StorageKey {
		t.Fatalf("esperava idempotência na regravação: obj2=%+v err=%v", obj2, err)
	}

	exists, err := adapter.Exists(ctx, obj.StorageKey)
	if err != nil || !exists {
		t.Fatalf("esperava Exists=true, obtido %v err=%v", exists, err)
	}

	rc, meta, err := adapter.Get(ctx, obj.StorageKey)
	if err != nil {
		t.Fatalf("erro no Get: %v", err)
	}
	defer func() { _ = rc.Close() }()

	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(got, payload) || meta.SizeBytes != int64(len(payload)) {
		t.Fatalf("conteúdo lido divergente: got=%q meta=%+v err=%v", string(got), meta, err)
	}
}

func TestFilesystemStorageAdapter_PathTraversalAndNotFound(t *testing.T) {
	root := t.TempDir()
	adapter, err := NewFilesystemStorageAdapter(root)
	if err != nil {
		t.Fatalf("erro ao criar adapter: %v", err)
	}

	ctx := context.Background()
	maliciousKeys := []string{
		"../etc/passwd",
		"11111111-1111-4111-8111-111111111111/originals/../../etc/passwd",
		"/etc/passwd",
		"ws/other/file",
		"ws/originals/a\\b",
	}
	for _, key := range maliciousKeys {
		if _, _, err := adapter.Get(ctx, key); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("esperava ErrInvalidStorageKey para %q, obtido %v", key, err)
		}
		if _, err := adapter.Exists(ctx, key); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("esperava ErrInvalidStorageKey em Exists para %q, obtido %v", key, err)
		}
	}

	// Chave válida inexistente não deve vazar o caminho do host
	missingKey := "11111111-1111-4111-8111-111111111111/originals/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	_, _, err = adapter.Get(ctx, missingKey)
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("esperava ErrObjectNotFound, obtido %v", err)
	}
	if strings.Contains(err.Error(), root) {
		t.Fatalf("erro vazou caminho absoluto do host: %s", err.Error())
	}
}

func TestStorageFactory_S3FailClosed(t *testing.T) {
	_, err := NewStorageAdapter(Config{
		Driver: DriverS3,
		S3:     S3Config{Bucket: "osknow-bucket"}, // sem region e credenciais
	})
	if !errors.Is(err, ErrInvalidStorageConfig) {
		t.Fatalf("esperava ErrInvalidStorageConfig para S3 sem credenciais, obtido %v", err)
	}
}
