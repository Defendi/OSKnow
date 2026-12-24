package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExtractVhost(t *testing.T) {
	cases := []struct {
		name    string
		amqpURL string
		want    string
	}{
		{
			name:    "empty",
			amqpURL: "",
			want:    "/",
		},
		{
			name:    "no path",
			amqpURL: "amqp://user:pass@rabbitmq:5672",
			want:    "/",
		},
		{
			name:    "root slash",
			amqpURL: "amqp://user:pass@rabbitmq:5672/",
			want:    "/",
		},
		{
			name:    "escaped root vhost",
			amqpURL: "amqp://user:pass@rabbitmq:5672/%2F",
			want:    "/",
		},
		{
			name:    "custom vhost",
			amqpURL: "amqp://user:pass@rabbitmq:5672/osknow",
			want:    "osknow",
		},
		{
			name:    "nested custom vhost",
			amqpURL: "amqps://user:pass@mq.local:5671/prod/osknow",
			want:    "prod/osknow",
		},
		{
			name:    "invalid url fallback",
			amqpURL: "://url-invalida",
			want:    "/",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractVhost(tc.amqpURL); got != tc.want {
				t.Errorf("extractVhost(%q) = %q, esperava %q", tc.amqpURL, got, tc.want)
			}
		})
	}
}

func TestRabbitMQClient_ListQueues_CustomVhost(t *testing.T) {
	var gotPath string
	var gotUser, gotPass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotUser, gotPass, _ = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"name":                    "osknow.ingestion.jobs",
				"messages":                5,
				"messages_ready":          4,
				"messages_unacknowledged": 1,
				"consumers":               2,
			},
			{
				"name":                    "osknow.ingestion.dlq",
				"messages":                3,
				"messages_ready":          3,
				"messages_unacknowledged": 0,
				"consumers":               0,
			},
		})
	}))
	defer srv.Close()

	client := NewRabbitMQClient(srv.URL, "osknow", "secret", "amqp://osknow:secret@rabbitmq:5672/osknow")
	queues, err := client.ListQueues(context.Background())
	if err != nil {
		t.Fatalf("ListQueues retornou erro inesperado: %v", err)
	}

	if gotPath != "/api/queues/osknow" {
		t.Fatalf("esperava path /api/queues/osknow, obtido %q", gotPath)
	}
	if gotUser != "osknow" || gotPass != "secret" {
		t.Fatalf("credenciais basic auth inesperadas: user=%q", gotUser)
	}
	if len(queues) != 2 {
		t.Fatalf("esperava 2 filas, obtido %d", len(queues))
	}
	if queues[0].IsDLQ {
		t.Errorf("fila principal não deveria ter IsDLQ=true: %+v", queues[0])
	}
	if !queues[1].IsDLQ || queues[1].Messages != 3 {
		t.Errorf("fila DLQ deveria ter IsDLQ=true e Messages=3: %+v", queues[1])
	}
}

func TestRabbitMQClient_ListQueues_DefaultVhost(t *testing.T) {
	cases := []struct {
		name    string
		amqpURL string
	}{
		{name: "empty", amqpURL: ""},
		{name: "root slash", amqpURL: "amqp://osknow:secret@rabbitmq:5672/"},
		{name: "escaped root", amqpURL: "amqp://osknow:secret@rabbitmq:5672/%2F"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.EscapedPath()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[]`))
			}))
			defer srv.Close()

			client := NewRabbitMQClient(srv.URL, "guest", "guest", tc.amqpURL)
			if _, err := client.ListQueues(context.Background()); err != nil {
				t.Fatalf("ListQueues retornou erro inesperado: %v", err)
			}
			if gotPath != "/api/queues/%2F" {
				t.Errorf("esperava path /api/queues/%%2F, obtido %q", gotPath)
			}
		})
	}
}

func TestRabbitMQClient_PeekDLQ_CustomVhost(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"routing_key":"osknow.ingestion.jobs","redelivered":true,"payload":"{\"job_id\":\"1\",\"token\":\"abc\"}","properties":{"headers":{"x-retry-count":3}}}]`))
	}))
	defer srv.Close()

	client := NewRabbitMQClient(srv.URL, "osknow", "secret", "amqp://osknow:secret@rabbitmq:5672/osknow")
	msgs, err := client.PeekDLQ(context.Background(), "osknow.ingestion.dlq", 10)
	if err != nil {
		t.Fatalf("PeekDLQ retornou erro inesperado: %v", err)
	}
	if gotPath != "/api/queues/osknow/osknow.ingestion.dlq/get" {
		t.Fatalf("esperava path /api/queues/osknow/osknow.ingestion.dlq/get, obtido %q", gotPath)
	}
	if len(msgs) != 1 || msgs[0].RoutingKey != "osknow.ingestion.jobs" {
		t.Fatalf("mensagens DLQ inesperadas: %+v", msgs)
	}
}

func TestRabbitMQClient_ReprocessViaHTTP_CustomVhost(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.EscapedPath() {
		case "/api/queues/osknow/osknow.ingestion.dlq/get":
			_, _ = w.Write([]byte(`[{"routing_key":"osknow.ingestion.jobs","payload":"{\"job_id\":\"j1\"}","properties":{"headers":{"x-retry-count":3}}}]`))
		case "/api/exchanges/osknow/amq.default/publish":
			_, _ = w.Write([]byte(`{"routed":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewRabbitMQClient(srv.URL, "osknow", "secret", "amqp://osknow:secret@rabbitmq:5672/osknow")
	client.amqpURL = "" // força caminho HTTP mantendo vhost extraído

	count, err := client.ReprocessDLQ(context.Background(), "osknow.ingestion.dlq", "osknow.ingestion.jobs", 5)
	if err != nil {
		t.Fatalf("ReprocessDLQ via HTTP retornou erro inesperado: %v", err)
	}
	if count != 1 {
		t.Fatalf("esperava 1 mensagem reprocessada, obtido %d", count)
	}
	if len(paths) != 2 {
		t.Fatalf("esperava 2 chamadas HTTP, obtido %d (%v)", len(paths), paths)
	}
	if paths[0] != "/api/queues/osknow/osknow.ingestion.dlq/get" {
		t.Errorf("esperava leitura em /api/queues/osknow/osknow.ingestion.dlq/get, obtido %q", paths[0])
	}
	if paths[1] != "/api/exchanges/osknow/amq.default/publish" {
		t.Errorf("esperava publicação em /api/exchanges/osknow/amq.default/publish, obtido %q", paths[1])
	}
}
