package infrastructure

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
)

func TestSSRFValidator_BlocksPrivateLoopbackMetadataAndIPv6(t *testing.T) {
	v := NewSSRFValidator("", func(_ context.Context, host string) ([]net.IP, error) {
		switch host {
		case "public.example.com":
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		case "rebind.example.com":
			return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("169.254.169.254")}, nil
		case "private-dns.example.com":
			return []net.IP{net.ParseIP("10.0.0.5")}, nil
		default:
			return nil, errors.New("nxdomain")
		}
	})

	blockedURLs := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost:8080/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.1/internal",
		"http://172.16.0.10/internal",
		"http://192.168.1.1/admin",
		"http://[::1]:8080/hook",
		"http://[fc00::1]/hook",
		"http://[fe80::1]/hook",
		"https://rebind.example.com/hook",
		"https://private-dns.example.com/hook",
	}

	for _, raw := range blockedURLs {
		err := v.ValidateURL(context.Background(), raw)
		if !errors.Is(err, domain.ErrSSRFBlocked) {
			t.Errorf("esperava ErrSSRFBlocked para %q, obteve %v", raw, err)
		}
	}

	if err := v.ValidateURL(context.Background(), "https://public.example.com/webhook"); err != nil {
		t.Fatalf("esperava URL pública permitida, obteve %v", err)
	}

	if err := v.ValidateURL(context.Background(), "ftp://public.example.com/file"); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("esperava ErrValidation para esquema ftp, obteve %v", err)
	}
}

func TestSSRFValidator_AllowlistPermitsExplicitInternalHosts(t *testing.T) {
	v := NewSSRFValidator("n8n.internal,10.20.0.0/16", func(_ context.Context, host string) ([]net.IP, error) {
		if host == "n8n.internal" {
			return []net.IP{net.ParseIP("10.20.1.5")}, nil
		}
		return []net.IP{net.ParseIP("127.0.0.1")}, nil
	})

	if err := v.ValidateURL(context.Background(), "http://n8n.internal:5678/webhook/test"); err != nil {
		t.Fatalf("esperava host em allowlist permitido, obteve %v", err)
	}
	if err := v.ValidateURL(context.Background(), "http://10.20.5.9:8000/hook"); err != nil {
		t.Fatalf("esperava IP em CIDR allowlist permitido, obteve %v", err)
	}
	if err := v.ValidateURL(context.Background(), "http://169.254.169.254/latest/meta-data"); !errors.Is(err, domain.ErrSSRFBlocked) {
		t.Errorf("esperava metadata continuar bloqueado, obteve %v", err)
	}
}
