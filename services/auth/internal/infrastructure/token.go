package infrastructure

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

const sessionTokenBytes = 32

// SecureTokenGenerator gera tokens opacos aleatórios e seus respectivos hashes SHA-256.
type SecureTokenGenerator struct{}

// NewSecureTokenGenerator cria um gerador de tokens criptográficos.
func NewSecureTokenGenerator() *SecureTokenGenerator {
	return &SecureTokenGenerator{}
}

// Generate produz um token opaco base64url (para cookie) e seu hash SHA-256 hexadecimal (para banco).
func (g *SecureTokenGenerator) Generate() (string, string, error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("falha ao gerar token de sessão: %w", err)
	}

	rawToken := base64.RawURLEncoding.EncodeToString(buf)
	return rawToken, g.Hash(rawToken), nil
}

// Hash deriva o digest SHA-256 em hexadecimal de um token bruto.
func (g *SecureTokenGenerator) Hash(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
