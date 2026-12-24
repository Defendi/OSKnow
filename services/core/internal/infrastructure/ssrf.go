package infrastructure

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

var blockedCIDRs = mustParseCIDRs([]string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"::/128",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
	"ff00::/8",
})

func mustParseCIDRs(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// LookupIPFunc permite injetar resolução DNS determinística em testes unitários.
type LookupIPFunc func(ctx context.Context, host string) ([]net.IP, error)

// SSRFValidator valida URLs e endereços resolvidos contra SSRF (com DNS pinning).
type SSRFValidator struct {
	allowHosts    map[string]struct{}
	allowPrefixes []netip.Prefix
	lookupIP      LookupIPFunc
}

// NewSSRFValidatorFromEnv cria um validador carregando SSRF_ALLOWLIST e WEBHOOK_ALLOWED_INTERNAL_HOSTS.
func NewSSRFValidatorFromEnv() *SSRFValidator {
	raw := strings.TrimSpace(os.Getenv("SSRF_ALLOWLIST"))
	extra := strings.TrimSpace(os.Getenv("WEBHOOK_ALLOWED_INTERNAL_HOSTS"))
	combined := raw
	if extra != "" {
		if combined != "" {
			combined += "," + extra
		} else {
			combined = extra
		}
	}
	return NewSSRFValidator(combined, nil)
}

// NewSSRFValidator cria um validador anti-SSRF com lista de exceções opcional (hosts ou CIDRs separados por vírgula).
func NewSSRFValidator(allowlistCSV string, lookup LookupIPFunc) *SSRFValidator {
	v := &SSRFValidator{
		allowHosts: make(map[string]struct{}),
		lookupIP:   lookup,
	}
	if v.lookupIP == nil {
		v.lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		}
	}
	for _, item := range strings.Split(allowlistCSV, ",") {
		entry := strings.ToLower(strings.TrimSpace(item))
		if entry == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(entry); err == nil {
			v.allowPrefixes = append(v.allowPrefixes, pfx)
			continue
		}
		if addr, err := netip.ParseAddr(entry); err == nil {
			v.allowPrefixes = append(v.allowPrefixes, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		v.allowHosts[entry] = struct{}{}
	}
	return v
}

// ValidateURL valida esquema (http/https), host, resolução DNS e bloqueia IPs privados/loopback/metadata.
func (v *SSRFValidator) ValidateURL(ctx context.Context, rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("%w: URL é obrigatória", domain.ErrValidation)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: URL inválida", domain.ErrValidation)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: apenas esquemas http e https são permitidos", domain.ErrValidation)
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		return fmt.Errorf("%w: host da URL é obrigatório", domain.ErrValidation)
	}

	if v.isHostAllowlisted(host) {
		return nil
	}

	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("%w: host interno (%s) não permitido", domain.ErrSSRFBlocked, host)
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if v.isAddrBlocked(addr) {
			return fmt.Errorf("%w: endereço IP (%s) bloqueado", domain.ErrSSRFBlocked, addr.String())
		}
		return nil
	}

	ips, err := v.lookupIP(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("%w: não foi possível resolver o host %s", domain.ErrSSRFBlocked, host)
	}
	for _, ip := range ips {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok {
			return fmt.Errorf("%w: endereço IP inválido para %s", domain.ErrSSRFBlocked, host)
		}
		if v.isAddrBlocked(addr) {
			return fmt.Errorf("%w: host %s resolve para endereço privado/bloqueado (%s)", domain.ErrSSRFBlocked, host, addr.Unmap().String())
		}
	}
	return nil
}

// SafeDialContext realiza DNS pinning validando cada IP resolvido antes de abrir a conexão TCP.
func (v *SSRFValidator) SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("%w: endereço inválido", domain.ErrSSRFBlocked)
		}
		lowerHost := strings.ToLower(strings.TrimSpace(host))
		if v.isHostAllowlisted(lowerHost) {
			return dialer.DialContext(ctx, network, address)
		}

		if parsedAddr, parseErr := netip.ParseAddr(lowerHost); parseErr == nil {
			if v.isAddrBlocked(parsedAddr) {
				return nil, fmt.Errorf("%w: IP bloqueado (%s)", domain.ErrSSRFBlocked, parsedAddr.Unmap().String())
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(parsedAddr.Unmap().String(), port))
		}

		if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
			return nil, fmt.Errorf("%w: host interno (%s) não permitido", domain.ErrSSRFBlocked, lowerHost)
		}

		ips, lookupErr := v.lookupIP(ctx, lowerHost)
		if lookupErr != nil || len(ips) == 0 {
			return nil, fmt.Errorf("%w: falha ao resolver DNS para %s", domain.ErrSSRFBlocked, lowerHost)
		}

		var pinned string
		for _, ip := range ips {
			parsedAddr, ok := netip.AddrFromSlice(ip)
			if !ok {
				return nil, fmt.Errorf("%w: endereço IP inválido", domain.ErrSSRFBlocked)
			}
			if v.isAddrBlocked(parsedAddr) {
				return nil, fmt.Errorf("%w: DNS rebinding/IP bloqueado (%s)", domain.ErrSSRFBlocked, parsedAddr.Unmap().String())
			}
			if pinned == "" {
				pinned = parsedAddr.Unmap().String()
			}
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(pinned, port))
	}
}

// NewSafeHTTPClient cria um http.Client protegido contra SSRF e redirects para destinos bloqueados.
func (v *SSRFValidator) NewSafeHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	transport := &http.Transport{
		DialContext:           v.SafeDialContext(&net.Dialer{Timeout: timeout}),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("%w: limite de redirecionamentos excedido", domain.ErrSSRFBlocked)
			}
			return v.ValidateURL(req.Context(), req.URL.String())
		},
	}
}

func (v *SSRFValidator) isHostAllowlisted(host string) bool {
	_, ok := v.allowHosts[strings.ToLower(strings.TrimSpace(host))]
	return ok
}

func (v *SSRFValidator) isAddrBlocked(addr netip.Addr) bool {
	unmapped := addr.Unmap()
	for _, pfx := range v.allowPrefixes {
		if pfx.Contains(unmapped) {
			return false
		}
	}
	if unmapped.IsLoopback() || unmapped.IsPrivate() || unmapped.IsLinkLocalUnicast() || unmapped.IsLinkLocalMulticast() || unmapped.IsMulticast() || unmapped.IsUnspecified() {
		return true
	}
	for _, blocked := range blockedCIDRs {
		if blocked.Contains(unmapped) {
			return true
		}
	}
	return false
}
