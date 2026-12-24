package infrastructure

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	ldap "github.com/go-ldap/ldap/v3"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

type fakeLDAPConn struct {
	bindFn   func(username, password string) error
	searchFn func(req *ldap.SearchRequest) (*ldap.SearchResult, error)
	binds    []string
	filters  []string
	timeout  time.Duration
	closed   bool
}

func (f *fakeLDAPConn) Bind(username, password string) error {
	f.binds = append(f.binds, username)
	if f.bindFn != nil {
		return f.bindFn(username, password)
	}
	return nil
}

func (f *fakeLDAPConn) Search(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
	f.filters = append(f.filters, req.Filter)
	if f.searchFn != nil {
		return f.searchFn(req)
	}
	return &ldap.SearchResult{}, nil
}

func (f *fakeLDAPConn) SetTimeout(t time.Duration) {
	f.timeout = t
}

func (f *fakeLDAPConn) Close() error {
	f.closed = true
	return nil
}

func TestNewLLDAPProvider_RejectsEmptyBindPassword(t *testing.T) {
	_, err := NewLLDAPProvider(LLDAPConfig{
		URL:          "ldap://lldap:3890",
		BaseDN:       "dc=gotryx,dc=com,dc=br",
		BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
		BindPassword: "",
	})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("esperava ErrInvalidInput para BindPassword vazio, obteve %v", err)
	}
}

func TestLLDAPProvider_Authenticate_AdminAndCommonUser(t *testing.T) {
	adminGroups := []string{"OSKnow_Admin", "employees"}
	var activeGroups []string

	newProvider := func() (*LLDAPProvider, *fakeLDAPConn) {
		conn := &fakeLDAPConn{
			bindFn: func(dn, password string) error {
				if dn == "uid=admin,ou=people,dc=gotryx,dc=com,dc=br" && password == "svc-pass" {
					return nil
				}
				if dn == "uid=admin.gotryx,ou=people,dc=gotryx,dc=com,dc=br" && password == "Admin@123456" {
					return nil
				}
				if dn == "uid=cliente.gotryx,ou=people,dc=gotryx,dc=com,dc=br" && password == "Cliente@123456" {
					return nil
				}
				return &ldap.Error{ResultCode: ldap.LDAPResultInvalidCredentials}
			},
			searchFn: func(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
				if req.BaseDN == "ou=people,dc=gotryx,dc=com,dc=br" {
					if strings.Contains(req.Filter, "admin.gotryx") {
						return &ldap.SearchResult{
							Entries: []*ldap.Entry{
								ldap.NewEntry("uid=admin.gotryx,ou=people,dc=gotryx,dc=com,dc=br", map[string][]string{
									"uid":         {"admin.gotryx"},
									"mail":        {"Admin@GoTryx.Local"},
									"displayName": {"Admin GoTryx"},
								}),
							},
						}, nil
					}
					if strings.Contains(req.Filter, "cliente.gotryx") {
						return &ldap.SearchResult{
							Entries: []*ldap.Entry{
								ldap.NewEntry("uid=cliente.gotryx,ou=people,dc=gotryx,dc=com,dc=br", map[string][]string{
									"uid":  {"cliente.gotryx"},
									"mail": {"cliente@gotryx.local"},
									"cn":   {"Cliente GoTryx"},
								}),
							},
						}, nil
					}
					return &ldap.SearchResult{}, nil
				}
				entries := make([]*ldap.Entry, 0, len(activeGroups))
				for _, g := range activeGroups {
					entries = append(entries, ldap.NewEntry("cn="+g+",ou=groups,dc=gotryx,dc=com,dc=br", map[string][]string{
						"cn": {g},
					}))
				}
				return &ldap.SearchResult{Entries: entries}, nil
			},
		}

		p, err := NewLLDAPProvider(LLDAPConfig{
			URL:          "ldap://lldap:3890",
			BaseDN:       "dc=gotryx,dc=com,dc=br",
			BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
			BindPassword: "svc-pass",
			AdminGroup:   "osknow_admin",
			Timeout:      3 * time.Second,
			DialFunc: func(_ context.Context, _ string, _ time.Duration) (LDAPConn, error) {
				return conn, nil
			},
		})
		if err != nil {
			t.Fatalf("erro ao criar provedor: %v", err)
		}
		return p, conn
	}

	// 1. Admin autenticado (comparação case-insensitive de OSKnow_Admin vs osknow_admin)
	activeGroups = adminGroups
	p, conn := newProvider()
	info, err := p.Authenticate(context.Background(), "admin.gotryx", "Admin@123456")
	if err != nil {
		t.Fatalf("autenticação admin falhou: %v", err)
	}
	if !info.IsAdmin {
		t.Fatalf("esperava IsAdmin=true para membro de osknow_admin")
	}
	if info.Email != "admin@gotryx.local" || info.DisplayName != "Admin GoTryx" || info.UID != "admin.gotryx" {
		t.Fatalf("dados inesperados: %+v", info)
	}
	if !conn.closed {
		t.Fatalf("conexão LDAP deveria ser fechada")
	}

	// 2. Remoção do grupo admin -> rebaixado para usuário comum
	activeGroups = []string{"employees"}
	p2, _ := newProvider()
	info2, err := p2.Authenticate(context.Background(), "admin.gotryx", "Admin@123456")
	if err != nil {
		t.Fatalf("reautenticação falhou: %v", err)
	}
	if info2.IsAdmin {
		t.Fatalf("esperava IsAdmin=false após remoção do grupo osknow_admin")
	}

	// 3. Usuário comum (fallback displayName -> cn)
	activeGroups = nil
	p3, _ := newProvider()
	info3, err := p3.Authenticate(context.Background(), "cliente.gotryx", "Cliente@123456")
	if err != nil {
		t.Fatalf("autenticação usuário comum falhou: %v", err)
	}
	if info3.IsAdmin || info3.DisplayName != "Cliente GoTryx" {
		t.Fatalf("dados inesperados para usuário comum: %+v", info3)
	}

	// 4. Senha incorreta -> ErrInvalidCredentials
	p4, _ := newProvider()
	if _, err := p4.Authenticate(context.Background(), "admin.gotryx", "SenhaErrada"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperava ErrInvalidCredentials, obteve %v", err)
	}
}

func TestLLDAPProvider_RejectsEmptyPasswordWithoutDial(t *testing.T) {
	dialCalled := false
	p, err := NewLLDAPProvider(LLDAPConfig{
		URL:          "ldap://lldap:3890",
		BaseDN:       "dc=gotryx,dc=com,dc=br",
		BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
		BindPassword: "svc-pass",
		DialFunc: func(_ context.Context, _ string, _ time.Duration) (LDAPConn, error) {
			dialCalled = true
			return &fakeLDAPConn{}, nil
		},
	})
	if err != nil {
		t.Fatalf("erro ao criar provedor: %v", err)
	}

	if _, err := p.Authenticate(context.Background(), "admin.gotryx", ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("esperava ErrInvalidInput para senha vazia, obteve %v", err)
	}
	if dialCalled {
		t.Fatalf("não deveria abrir conexão LDAP quando senha está vazia (proibido bind anônimo)")
	}
}

func TestLLDAPProvider_PreventsLDAPInjectionRFC4515And4514(t *testing.T) {
	payloads := []string{
		"admin)(|(uid=*",
		"*)(objectClass=*",
		`user\2a\00admin`,
	}

	for _, payload := range payloads {
		conn := &fakeLDAPConn{
			searchFn: func(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
				// Garante que o payload bruto nunca aparece sem escape no filtro LDAP.
				if strings.Contains(req.Filter, payload) {
					t.Errorf("filtro LDAP não escapado para payload %q: %s", payload, req.Filter)
				}
				return &ldap.SearchResult{}, nil
			},
		}

		p, err := NewLLDAPProvider(LLDAPConfig{
			URL:          "ldap://lldap:3890",
			BaseDN:       "dc=gotryx,dc=com,dc=br",
			BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
			BindPassword: "svc-pass",
			DialFunc: func(_ context.Context, _ string, _ time.Duration) (LDAPConn, error) {
				return conn, nil
			},
		})
		if err != nil {
			t.Fatalf("erro ao criar provedor: %v", err)
		}

		_, err = p.Authenticate(context.Background(), payload, "SomePass123")
		if !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("payload %q deveria retornar ErrInvalidCredentials, obteve %v", payload, err)
		}
		if len(conn.filters) != 1 {
			t.Fatalf("esperava 1 busca LDAP, obteve %d", len(conn.filters))
		}
		expectedEscaped := ldap.EscapeFilter(payload)
		if !strings.Contains(conn.filters[0], expectedEscaped) {
			t.Errorf("filtro deveria conter valor escapado RFC 4515 %q, obteve %s", expectedEscaped, conn.filters[0])
		}
	}

	// Valida escape RFC 4514 em BuildUserDN
	dn := BuildUserDN("admin,ou=evil+cn=x", "ou=people,dc=gotryx,dc=com,dc=br")
	if strings.Contains(dn, "uid=admin,ou=evil") {
		t.Fatalf("BuildUserDN não escapou caracteres especiais RFC 4514: %s", dn)
	}
}

func TestLLDAPProvider_UnavailableReturnsErrLLDAPUnavailable(t *testing.T) {
	p, err := NewLLDAPProvider(LLDAPConfig{
		URL:          "ldap://lldap:3890",
		BaseDN:       "dc=gotryx,dc=com,dc=br",
		BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
		BindPassword: "svc-pass",
		DialFunc: func(_ context.Context, _ string, _ time.Duration) (LDAPConn, error) {
			return nil, errors.New("connection refused")
		},
	})
	if err != nil {
		t.Fatalf("erro ao criar provedor: %v", err)
	}

	if _, err := p.Authenticate(context.Background(), "admin.gotryx", "Admin@123456"); !errors.Is(err, domain.ErrLLDAPUnavailable) {
		t.Fatalf("esperava ErrLLDAPUnavailable, obteve %v", err)
	}
}

func TestLLDAPProvider_MemberOfAttributeGrantsAdmin(t *testing.T) {
	conn := &fakeLDAPConn{
		searchFn: func(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
			if req.BaseDN == "ou=people,dc=gotryx,dc=com,dc=br" {
				return &ldap.SearchResult{
					Entries: []*ldap.Entry{
						ldap.NewEntry("uid=ops.admin,ou=people,dc=gotryx,dc=com,dc=br", map[string][]string{
							"uid":         {"ops.admin"},
							"mail":        {"ops@gotryx.local"},
							"displayName": {"Ops Admin"},
							"memberOf":    {"cn=osknow_admin,ou=groups,dc=gotryx,dc=com,dc=br"},
						}),
					},
				}, nil
			}
			return &ldap.SearchResult{}, nil
		},
	}

	p, err := NewLLDAPProvider(LLDAPConfig{
		URL:          "ldap://lldap:3890",
		BaseDN:       "dc=gotryx,dc=com,dc=br",
		BindDN:       "uid=admin,ou=people,dc=gotryx,dc=com,dc=br",
		BindPassword: "svc-pass",
		AdminGroup:   "osknow_admin",
		DialFunc: func(_ context.Context, _ string, _ time.Duration) (LDAPConn, error) {
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("erro ao criar provedor: %v", err)
	}

	info, err := p.Authenticate(context.Background(), "ops.admin", "Secret@123")
	if err != nil {
		t.Fatalf("falha inesperada: %v", err)
	}
	if !info.IsAdmin {
		t.Fatalf("esperava IsAdmin=true via atributo memberOf")
	}
}
