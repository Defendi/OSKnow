package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FilesystemStorageAdapter implementa StorageAdapter sobre volume local/Docker persistente.
type FilesystemStorageAdapter struct {
	baseDir string
}

// NewFilesystemStorageAdapter inicializa o adaptador de filesystem validando e preparando o diretório raiz.
func NewFilesystemStorageAdapter(rootDir string) (*FilesystemStorageAdapter, error) {
	trimmed := strings.TrimSpace(rootDir)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: STORAGE_ROOT obrigatório para driver filesystem", ErrInvalidStorageConfig)
	}
	absBase, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return nil, fmt.Errorf("%w: caminho raiz inválido", ErrInvalidStorageConfig)
	}
	if err := os.MkdirAll(absBase, 0o750); err != nil {
		return nil, fmt.Errorf("%w: diretório raiz inacessível", ErrInvalidStorageConfig)
	}
	return &FilesystemStorageAdapter{baseDir: absBase}, nil
}

// PutImmutable grava dados de forma atômica e imutável sob <baseDir>/<workspaceID>/originals/<sha256_or_id>.
func (a *FilesystemStorageAdapter) PutImmutable(ctx context.Context, workspaceID, objectID, sha256Hex, contentType string, data io.Reader) (StoredObject, error) {
	if err := ctx.Err(); err != nil {
		return StoredObject{}, err
	}
	if data == nil {
		return StoredObject{}, fmt.Errorf("%w: stream de dados obrigatório", ErrInvalidStorageKey)
	}
	if !isSafeSegment(workspaceID) {
		return StoredObject{}, fmt.Errorf("%w: workspace_id inválido", ErrInvalidStorageKey)
	}

	targetName := strings.ToLower(strings.TrimSpace(sha256Hex))
	if targetName == "" {
		targetName = strings.TrimSpace(objectID)
	} else if !isValidHexSHA256(targetName) {
		return StoredObject{}, fmt.Errorf("%w: sha256 inválido", ErrInvalidStorageKey)
	}
	if !isSafeSegment(targetName) {
		return StoredObject{}, fmt.Errorf("%w: identificador de objeto inválido", ErrInvalidStorageKey)
	}

	storageKey := workspaceID + "/originals/" + targetName
	finalPath, err := a.resolveSafePath(storageKey)
	if err != nil {
		return StoredObject{}, err
	}

	parentDir := filepath.Dir(finalPath)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return StoredObject{}, errors.New("falha ao preparar diretório de destino no storage")
	}

	tmpFile, err := os.CreateTemp(parentDir, ".tmp-*")
	if err != nil {
		return StoredObject{}, errors.New("falha ao criar arquivo temporário no storage")
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), data)
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return StoredObject{}, errors.New("falha ao gravar dados no storage")
	}
	if closeErr != nil {
		return StoredObject{}, errors.New("falha ao finalizar arquivo no storage")
	}

	actualHash := hex.EncodeToString(hasher.Sum(nil))
	if sha256Hex != "" && actualHash != strings.ToLower(strings.TrimSpace(sha256Hex)) {
		return StoredObject{}, fmt.Errorf("%w: checksum SHA-256 divergente", ErrInvalidStorageKey)
	}

	// Vincula atomicamente sem sobrescrever objetos existentes.
	if err := os.Link(tmpPath, finalPath); err != nil {
		if errors.Is(err, os.ErrExist) {
			return StoredObject{
				StorageKey:  storageKey,
				SHA256:      actualHash,
				SizeBytes:   written,
				ContentType: contentType,
			}, nil
		}
		return StoredObject{}, errors.New("falha ao consolidar objeto imutável no storage")
	}

	cleanupTmp = false
	_ = os.Remove(tmpPath)

	return StoredObject{
		StorageKey:  storageKey,
		SHA256:      actualHash,
		SizeBytes:   written,
		ContentType: contentType,
	}, nil
}

// Get abre um objeto armazenado validando estritamente contra path traversal.
func (a *FilesystemStorageAdapter) Get(ctx context.Context, storageKey string) (io.ReadCloser, StoredObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return nil, StoredObjectMeta{}, err
	}
	fullPath, err := a.resolveSafePath(storageKey)
	if err != nil {
		return nil, StoredObjectMeta{}, err
	}

	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		return nil, StoredObjectMeta{}, ErrObjectNotFound
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, StoredObjectMeta{}, ErrObjectNotFound
		}
		return nil, StoredObjectMeta{}, errors.New("falha ao abrir objeto no storage")
	}

	return f, StoredObjectMeta{
		StorageKey: storageKey,
		SizeBytes:  info.Size(),
	}, nil
}

// Exists verifica se a chave existe dentro do diretório raiz configurado.
func (a *FilesystemStorageAdapter) Exists(ctx context.Context, storageKey string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	fullPath, err := a.resolveSafePath(storageKey)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, errors.New("falha ao verificar objeto no storage")
	}
	return !info.IsDir(), nil
}

// Delete remove um objeto armazenado de forma idempotente validando estritamente contra path traversal.
func (a *FilesystemStorageAdapter) Delete(ctx context.Context, storageKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullPath, err := a.resolveSafePath(storageKey)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return errors.New("falha ao remover objeto no storage")
	}
	return nil
}

// DeletePrefix remove recursivamente um diretório derivado (ex.: <workspaceID>/processed/<jobID>) de forma idempotente.
func (a *FilesystemStorageAdapter) DeletePrefix(ctx context.Context, prefix string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	normalized := strings.TrimSuffix(strings.TrimSpace(prefix), "/")
	fullPath, err := a.resolveSafePath(normalized)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return errors.New("falha ao remover prefixo no storage")
	}
	return nil
}

var _ DeletableStorageAdapter = (*FilesystemStorageAdapter)(nil)

func (a *FilesystemStorageAdapter) resolveSafePath(storageKey string) (string, error) {
	if strings.ContainsRune(storageKey, '\x00') || strings.Contains(storageKey, "\\") {
		return "", ErrInvalidStorageKey
	}
	trimmed := strings.TrimSpace(storageKey)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return "", ErrInvalidStorageKey
	}

	parts := strings.Split(trimmed, "/")
	if len(parts) != 3 {
		return "", ErrInvalidStorageKey
	}
	if !isSafeSegment(parts[0]) || (parts[1] != "originals" && parts[1] != "processed") || !isSafeSegment(parts[2]) {
		return "", ErrInvalidStorageKey
	}

	joined := filepath.Join(a.baseDir, parts[0], parts[1], parts[2])
	cleaned := filepath.Clean(joined)
	if !strings.HasPrefix(cleaned, a.baseDir+string(filepath.Separator)) {
		return "", ErrInvalidStorageKey
	}
	return cleaned, nil
}

func isSafeSegment(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isValid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !isValid {
			return false
		}
	}
	return true
}

func isValidHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}
