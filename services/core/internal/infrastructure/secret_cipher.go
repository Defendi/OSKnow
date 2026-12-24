package infrastructure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const cipherPrefix = "enc:v1:"

// SecretCipher cifra e decifra segredos de webhook em repouso usando AES-256-GCM.
type SecretCipher struct {
	key []byte
}

// NewSecretCipherFromEnv inicializa a cifra a partir de WEBHOOK_SECRET_ENCRYPTION_KEY, WEBHOOK_SECRET_KEY ou SESSION_SECRET.
func NewSecretCipherFromEnv() (*SecretCipher, error) {
	raw := strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_ENCRYPTION_KEY"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_KEY"))
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("SESSION_SECRET"))
	}
	if raw == "" {
		raw = "osknow-dev-webhook-encryption-key"
	}
	return NewSecretCipher(raw)
}

// NewSecretCipher deriva uma chave simétrica de 32 bytes (AES-256) a partir de uma chave hex, base64 ou passphrase.
func NewSecretCipher(rawKey string) (*SecretCipher, error) {
	trimmed := strings.TrimSpace(rawKey)
	if trimmed == "" {
		return nil, errors.New("chave de cifragem de webhook obrigatória")
	}

	var key []byte
	if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == 32 {
		key = decoded
	} else if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) == 32 {
		key = decoded
	} else {
		sum := sha256.Sum256([]byte(trimmed))
		key = sum[:]
	}

	return &SecretCipher{key: key}, nil
}

// Encrypt cifra um segredo em texto claro com AES-256-GCM e retorna string prefixada com enc:v1:.
func (c *SecretCipher) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("falha ao inicializar AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("falha ao inicializar GCM: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("falha ao gerar nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return cipherPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decifra um segredo armazenado com AES-256-GCM.
func (c *SecretCipher) Decrypt(encoded string) (string, error) {
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, cipherPrefix) {
		return trimmed, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, cipherPrefix))
	if err != nil {
		return "", fmt.Errorf("ciphertext inválido: %w", err)
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("falha ao inicializar AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("falha ao inicializar GCM: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext truncado")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("falha ao decifrar segredo: %w", err)
	}
	return string(plain), nil
}
