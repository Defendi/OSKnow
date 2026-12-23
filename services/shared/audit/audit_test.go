package audit

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSanitizeEventMasksSecretsAndPrefixes(t *testing.T) {
	ev := AuditEvent{
		WorkspaceID:      "ws-1",
		ActorType:        ActorAgent,
		ActorID:          "user-1",
		CredentialPrefix: "Bearer osk_mcp_1234567890abcdef",
		ResourceType:     "document",
		Action:           "document.read",
		Outcome:          OutcomeSuccess,
		Metadata: map[string]any{
			"password":      "supersecret",
			"api_key":       "osk_api_secret_987654",
			"client_secret": "xyz",
			"nested": map[string]any{
				"auth_token": "abc",
				"note":       "Header Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig and osk_live_abcdefgh123456",
			},
			"safe_field": "ok",
		},
	}

	got := SanitizeEvent(ev)

	if got.OccurredAt.IsZero() {
		t.Fatal("esperava OccurredAt preenchido")
	}
	if got.CorrelationID != "unknown" {
		t.Errorf("esperava CorrelationID 'unknown', obteve %q", got.CorrelationID)
	}
	if strings.Contains(got.CredentialPrefix, "abcdef") {
		t.Fatalf("CredentialPrefix vazou segredo completo: %q", got.CredentialPrefix)
	}
	if !strings.HasPrefix(got.CredentialPrefix, "osk_mcp_") {
		t.Fatalf("CredentialPrefix deveria preservar prefixo, obteve %q", got.CredentialPrefix)
	}

	if got.Metadata["password"] != redactedPlaceholder {
		t.Errorf("password não foi mascarado: %v", got.Metadata["password"])
	}
	if got.Metadata["api_key"] != redactedPlaceholder {
		t.Errorf("api_key não foi mascarado: %v", got.Metadata["api_key"])
	}
	if got.Metadata["client_secret"] != redactedPlaceholder {
		t.Errorf("client_secret não foi mascarado: %v", got.Metadata["client_secret"])
	}
	if got.Metadata["safe_field"] != "ok" {
		t.Errorf("safe_field não deveria ser alterado: %v", got.Metadata["safe_field"])
	}

	nested := got.Metadata["nested"].(map[string]any)
	if nested["auth_token"] != redactedPlaceholder {
		t.Errorf("auth_token aninhado não foi mascarado: %v", nested["auth_token"])
	}
	note := nested["note"].(string)
	if strings.Contains(note, "eyJhbGciOiJIUzI1NiJ9") || strings.Contains(note, "abcdefgh123456") {
		t.Fatalf("tokens em texto livre não foram mascarados: %q", note)
	}
}

func TestAsyncRabbitPublisherNonBlockingWithoutBroker(t *testing.T) {
	pub, err := NewAsyncRabbitPublisher("amqp://invalid:invalid@127.0.0.1:59999/", "", nil)
	if err != nil {
		t.Fatalf("NewAsyncRabbitPublisher não deveria falhar na criação: %v", err)
	}
	defer func() { _ = pub.Close() }()

	start := time.Now()
	for i := 0; i < 50; i++ {
		pub.Publish(AuditEvent{
			WorkspaceID:  "ws-1",
			ActorType:    ActorHuman,
			ActorID:      "u-1",
			ResourceType: "document",
			Action:       "document.create",
			Outcome:      OutcomeSuccess,
		})
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("Publish bloqueou além do esperado: %v", elapsed)
	}
}

func TestIntegrationAuditRabbitPublisher(t *testing.T) {
	amqpURL := strings.TrimSpace(os.Getenv("OSKNOW_TEST_RABBITMQ_URL"))
	if amqpURL == "" {
		t.Skip("OSKNOW_TEST_RABBITMQ_URL não definida; pulando teste de integração RabbitMQ")
	}

	pub, err := NewAsyncRabbitPublisher(amqpURL, "osknow.audit.events.test", nil)
	if err != nil {
		t.Fatalf("falha ao criar AsyncRabbitPublisher: %v", err)
	}
	defer func() { _ = pub.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pub.Ping(ctx); err != nil {
		t.Fatalf("Ping RabbitMQ falhou: %v", err)
	}

	pub.Publish(AuditEvent{
		WorkspaceID:      "00000000-0000-0000-0000-000000000001",
		ActorType:        ActorSystem,
		ActorID:          "integration-test",
		CredentialPrefix: "osk_api_test",
		ResourceType:     "audit",
		Action:           "audit.ping",
		Outcome:          OutcomeSuccess,
		CorrelationID:    "corr-int-1",
	})
}
