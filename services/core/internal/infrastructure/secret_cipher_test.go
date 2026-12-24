package infrastructure

import (
	"testing"
)

func TestNewSecretCipherFromEnv_ProductionValidation(t *testing.T) {
	t.Run("rejeita chave ausente em produção", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", "")
		t.Setenv("SESSION_SECRET", "session-secret-with-more-than-32-characters!!")

		if _, err := NewSecretCipherFromEnv(); err == nil {
			t.Fatal("esperava erro quando WEBHOOK_SECRET_ENCRYPTION_KEY está ausente em produção")
		}
	})

	t.Run("rejeita chave curta em produção", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", "curta-demais-123")
		t.Setenv("SESSION_SECRET", "session-secret-with-more-than-32-characters!!")

		if _, err := NewSecretCipherFromEnv(); err == nil {
			t.Fatal("esperava erro para chave com menos de 32 caracteres em produção")
		}
	})

	t.Run("rejeita chave padrão de desenvolvimento em produção", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", devWebhookEncryptionKey)
		t.Setenv("SESSION_SECRET", "session-secret-with-more-than-32-characters!!")

		if _, err := NewSecretCipherFromEnv(); err == nil {
			t.Fatal("esperava erro para chave padrão de dev em produção")
		}
	})

	t.Run("rejeita chave igual a SESSION_SECRET em produção", func(t *testing.T) {
		shared := "shared-secret-value-with-more-than-32-chars!"
		t.Setenv("APP_ENV", "production")
		t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", shared)
		t.Setenv("SESSION_SECRET", shared)

		if _, err := NewSecretCipherFromEnv(); err == nil {
			t.Fatal("esperava erro quando WEBHOOK_SECRET_ENCRYPTION_KEY == SESSION_SECRET em produção")
		}
	})

	t.Run("aceita chave dedicada válida em produção e cifra/decifra corretamente", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", "dedicated-webhook-encryption-key-prod-32+chars")
		t.Setenv("SESSION_SECRET", "different-session-secret-value-32+chars-prod")

		c, err := NewSecretCipherFromEnv()
		if err != nil {
			t.Fatalf("esperava sucesso em produção com chave válida, obteve erro: %v", err)
		}

		enc, err := c.Encrypt("whsec_super_secret")
		if err != nil {
			t.Fatalf("erro ao cifrar: %v", err)
		}
		if enc == "whsec_super_secret" {
			t.Fatal("segredo não foi cifrado")
		}
		plain, err := c.Decrypt(enc)
		if err != nil {
			t.Fatalf("erro ao decifrar: %v", err)
		}
		if plain != "whsec_super_secret" {
			t.Fatalf("texto decifrado divergente: %q", plain)
		}
	})
}

func TestNewSecretCipherFromEnv_DevelopmentFallback(t *testing.T) {
	for _, env := range []string{"", "development", "test"} {
		t.Run("APP_ENV="+env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", "")
			t.Setenv("WEBHOOK_SECRET_KEY", "")
			t.Setenv("SESSION_SECRET", "")

			c, err := NewSecretCipherFromEnv()
			if err != nil {
				t.Fatalf("esperava fallback de desenvolvimento em APP_ENV=%q, obteve erro: %v", env, err)
			}
			enc, err := c.Encrypt("dev-secret")
			if err != nil {
				t.Fatalf("erro ao cifrar: %v", err)
			}
			plain, err := c.Decrypt(enc)
			if err != nil || plain != "dev-secret" {
				t.Fatalf("round-trip falhou: plain=%q err=%v", plain, err)
			}
		})
	}
}
