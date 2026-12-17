package infrastructure

import (
	"strings"
	"testing"
)

func TestArgon2idPasswordHasher_HashAndVerify(t *testing.T) {
	hasher := NewArgon2idPasswordHasher()

	hash1, err := hasher.Hash("SenhaSegura123")
	if err != nil {
		t.Fatalf("erro inesperado ao gerar hash: %v", err)
	}
	hash2, err := hasher.Hash("SenhaSegura123")
	if err != nil {
		t.Fatalf("erro inesperado ao gerar segundo hash: %v", err)
	}

	if !strings.HasPrefix(hash1, "$argon2id$v=19$") {
		t.Fatalf("formato PHC inesperado: %s", hash1)
	}
	if hash1 == hash2 {
		t.Fatal("dois hashes da mesma senha não devem ser idênticos (salt aleatório)")
	}

	ok, err := hasher.Verify("SenhaSegura123", hash1)
	if err != nil || !ok {
		t.Fatalf("verificação de senha válida falhou: ok=%v err=%v", ok, err)
	}

	ok, err = hasher.Verify("SenhaErrada123", hash1)
	if err != nil {
		t.Fatalf("erro inesperado ao verificar senha inválida: %v", err)
	}
	if ok {
		t.Fatal("senha inválida não deveria passar na verificação")
	}
}

func TestArgon2idPasswordHasher_InvalidInputs(t *testing.T) {
	hasher := NewArgon2idPasswordHasher()

	if _, err := hasher.Hash(""); err == nil {
		t.Fatal("esperava erro para senha vazia")
	}

	if ok, err := hasher.Verify("Senha123", "formato-invalido"); err == nil || ok {
		t.Fatalf("esperava erro para hash malformado, obteve ok=%v err=%v", ok, err)
	}
}
