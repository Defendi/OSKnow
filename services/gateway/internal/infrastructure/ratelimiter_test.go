package infrastructure

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestTokenBucketLimiter_IsolatedWorkspacesAndCredentials(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	limiter := NewTokenBucketLimiter(RateLimitConfig{
		WorkspaceRPM:    60,
		WorkspaceBurst:  3,
		CredentialRPM:   60,
		CredentialBurst: 2,
		Now:             clock,
	})

	// Credencial 1 no Workspace A consome seu burst (2) e a 3a é bloqueada
	if d := limiter.Check("ws-a", "apikey:key-1"); !d.Allowed || d.Remaining != 1 {
		t.Fatalf("esperava 1a req permitida com remaining=1, obtido %+v", d)
	}
	if d := limiter.Check("ws-a", "apikey:key-1"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("esperava 2a req permitida com remaining=0, obtido %+v", d)
	}
	d3 := limiter.Check("ws-a", "apikey:key-1")
	if d3.Allowed || d3.RetryAfterSeconds < 1 || d3.Scope != "credential" {
		t.Fatalf("esperava bloqueio na 3a req da credencial 1, obtido %+v", d3)
	}

	// Credencial 2 no mesmo Workspace A ainda opera normalmente (burst restante do ws-a = 1)
	if d := limiter.Check("ws-a", "apikey:key-2"); !d.Allowed {
		t.Fatalf("credencial 2 no ws-a não deveria ser afetada pela credencial 1: %+v", d)
	}

	// Agora o Workspace A atingiu o burst 3 -> próxima req de credencial 3 no ws-a é bloqueada por workspace
	dWs := limiter.Check("ws-a", "apikey:key-3")
	if dWs.Allowed || dWs.Scope != "workspace" || dWs.RetryAfterSeconds < 1 {
		t.Fatalf("esperava bloqueio por workspace no ws-a, obtido %+v", dWs)
	}

	// Workspace B e sua credencial operam normalmente sem qualquer impacto
	if d := limiter.Check("ws-b", "apikey:key-b1"); !d.Allowed {
		t.Fatalf("workspace B não deveria ser afetado pelo ws-a: %+v", d)
	}

	// Avança 2 segundos: reabastece 2 tokens (60 rpm = 1 token/s)
	mu.Lock()
	now = now.Add(2 * time.Second)
	mu.Unlock()

	if d := limiter.Check("ws-a", "apikey:key-1"); !d.Allowed {
		t.Fatalf("esperava liberação após refill de 2s, obtido %+v", d)
	}
}

func TestTokenBucketLimiter_TTLEvictionAndMaxEntries(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	limiter := NewTokenBucketLimiter(RateLimitConfig{
		WorkspaceRPM:    60,
		WorkspaceBurst:  5,
		CredentialRPM:   60,
		CredentialBurst: 5,
		IdleTTL:         5 * time.Minute,
		MaxEntries:      10,
		Now:             clock,
	})

	// Insere 25 chaves distintas; o mapa nunca pode ultrapassar MaxEntries=10.
	for i := 0; i < 25; i++ {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()

		d := limiter.Check("", fmt.Sprintf("ip:198.51.100.%d", i))
		if !d.Allowed {
			t.Fatalf("requisição inicial %d deveria ser permitida", i)
		}
		if got := limiter.Len(); got > 10 {
			t.Fatalf("teto MaxEntries violado: len=%d > 10", got)
		}
	}

	// Avança além do IdleTTL (6m): todos os baldes antigos devem ser removidos ao inserir nova chave.
	mu.Lock()
	now = now.Add(6 * time.Minute)
	mu.Unlock()

	if d := limiter.Check("", "ip:203.0.113.1"); !d.Allowed {
		t.Fatalf("esperava permissão para nova chave após TTL")
	}
	if got := limiter.Len(); got != 1 {
		t.Fatalf("esperava apenas 1 balde ativo após expiração por TTL, obtido %d", got)
	}

	// Teste de concorrência para validar ausência de data races sob eviction.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				_ = limiter.Check("", fmt.Sprintf("ip:10.%d.0.%d", id, i))
			}
		}(g)
	}
	wg.Wait()

	if got := limiter.Len(); got > 10 {
		t.Fatalf("teto MaxEntries violado sob concorrência: len=%d > 10", got)
	}
}
