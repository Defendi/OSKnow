package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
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

func TestFilesystemStorageDeleteAndDeletePrefix(t *testing.T) {
	root := t.TempDir()
	adapter, err := NewFilesystemStorageAdapter(root)
	if err != nil {
		t.Fatalf("erro ao criar adapter: %v", err)
	}

	var deletable DeletableStorageAdapter = adapter
	ctx := context.Background()
	wsID := "11111111-1111-4111-8111-111111111111"
	jobID := "22222222-2222-4222-8222-222222222222"

	payload := []byte("arquivo-importado-original")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	obj, err := deletable.PutImmutable(ctx, wsID, "obj-del", hexSum, "application/pdf", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("erro no PutImmutable: %v", err)
	}

	exists, err := deletable.Exists(ctx, obj.StorageKey)
	if err != nil || !exists {
		t.Fatalf("esperava arquivo existente antes do Delete, exists=%v err=%v", exists, err)
	}

	if err := deletable.Delete(ctx, obj.StorageKey); err != nil {
		t.Fatalf("erro ao remover objeto: %v", err)
	}

	exists, err = deletable.Exists(ctx, obj.StorageKey)
	if err != nil || exists {
		t.Fatalf("esperava arquivo removido após Delete, exists=%v err=%v", exists, err)
	}

	// Idempotência: remover novamente o mesmo objeto não deve falhar
	if err := deletable.Delete(ctx, obj.StorageKey); err != nil {
		t.Fatalf("esperava idempotência no segundo Delete, obtido %v", err)
	}

	// Cria diretório derivado {workspaceID}/processed/{jobID} com arquivos aninhados
	processedDir := filepath.Join(root, wsID, "processed", jobID, "pages")
	if err := os.MkdirAll(processedDir, 0o750); err != nil {
		t.Fatalf("erro ao criar diretório derivado: %v", err)
	}
	if err := os.WriteFile(filepath.Join(processedDir, "page-1.md"), []byte("# pagina 1"), 0o600); err != nil {
		t.Fatalf("erro ao criar arquivo derivado: %v", err)
	}

	prefix := wsID + "/processed/" + jobID
	if err := deletable.DeletePrefix(ctx, prefix); err != nil {
		t.Fatalf("erro ao remover prefixo derivado: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, wsID, "processed", jobID)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("esperava diretório derivado removido, statErr=%v", statErr)
	}

	// Idempotência em DeletePrefix (inclusive com barra final)
	if err := deletable.DeletePrefix(ctx, prefix+"/"); err != nil {
		t.Fatalf("esperava idempotência no DeletePrefix inexistente, obtido %v", err)
	}

	// Proteção anti-path-traversal e contra prefixos amplos demais
	malicious := []string{
		"",
		"../etc/passwd",
		wsID + "/originals/../../etc/passwd",
		"/etc/passwd",
		wsID,
		wsID + "/originals",
		wsID + "/processed",
		wsID + "/other/" + jobID,
		wsID + "/processed/a\\b",
	}
	for _, key := range malicious {
		if err := deletable.Delete(ctx, key); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("esperava ErrInvalidStorageKey em Delete(%q), obtido %v", key, err)
		}
		if err := deletable.DeletePrefix(ctx, key); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("esperava ErrInvalidStorageKey em DeletePrefix(%q), obtido %v", key, err)
		}
	}
}
