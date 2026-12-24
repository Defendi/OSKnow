package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	ldap "github.com/go-ldap/ldap/v3"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

const (
	defaultLLDAPTimeout    = 5 * time.Second
	defaultLLDAPAdminGroup = "osknow_admin"
)

// LLDAPConfig reúne os parâmetros de conexão e pesquisa do diretório LLDAP (LDAP v3).
type LLDAPConfig struct {
	URL             string
	BaseDN          string
	BindDN          string
	BindPassword    string
	UserSearchBase  string
	GroupSearchBase string
	AdminGroup      string
	Timeout         time.Duration
	DialFunc        func(ctx context.Context, url string, timeout time.Duration) (LDAPConn, error)
}

// LDAPConn abstrai as operações mínimas de uma conexão LDAP v3 para testes unitários herméticos.
type LDAPConn interface {
	Bind(username, password string) error
	Search(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error)
	SetTimeout(t time.Duration)
	Close() error
}

// LLDAPProvider implementa domain.LLDAPProvider usando fluxo 2-step bind seguro via LDAP v3.
type LLDAPProvider struct {
	cfg      LLDAPConfig
	dialFunc func(ctx context.Context, url string, timeout time.Duration) (LDAPConn, error)
}

// NewLLDAPProvider valida a configuração e instancia o provedor LLDAP.
func NewLLDAPProvider(cfg LLDAPConfig) (*LLDAPProvider, error) {
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.BaseDN = strings.TrimSpace(cfg.BaseDN)
	cfg.BindDN = strings.TrimSpace(cfg.BindDN)
	cfg.UserSearchBase = strings.TrimSpace(cfg.UserSearchBase)
	cfg.GroupSearchBase = strings.TrimSpace(cfg.GroupSearchBase)
	cfg.AdminGroup = strings.TrimSpace(cfg.AdminGroup)

	if cfg.URL == "" {
		return nil, fmt.Errorf("%w: LLDAP_URL obrigatório", domain.ErrInvalidInput)
	}
	if cfg.BaseDN == "" {
		return nil, fmt.Errorf("%w: LLDAP_BASE_DN obrigatório", domain.ErrInvalidInput)
	}
	if cfg.BindDN == "" {
		return nil, fmt.Errorf("%w: LLDAP_BIND_DN obrigatório", domain.ErrInvalidInput)
	}
	if cfg.BindPassword == "" {
		return nil, fmt.Errorf("%w: LLDAP_BIND_PASSWORD obrigatório (bind anônimo proibido)", domain.ErrInvalidInput)
	}
	if cfg.UserSearchBase == "" {
		cfg.UserSearchBase = "ou=people," + cfg.BaseDN
	}
	if cfg.GroupSearchBase == "" {
		cfg.GroupSearchBase = "ou=groups," + cfg.BaseDN
	}
	if cfg.AdminGroup == "" {
		cfg.AdminGroup = defaultLLDAPAdminGroup
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultLLDAPTimeout
	}

	dial := cfg.DialFunc
	if dial == nil {
		dial = defaultLDAPDial
	}

	return &LLDAPProvider{
		cfg:      cfg,
		dialFunc: dial,
	}, nil
}

func defaultLDAPDial(_ context.Context, targetURL string, timeout time.Duration) (LDAPConn, error) {
	conn, err := ldap.DialURL(targetURL, ldap.DialWithDialer(&net.Dialer{Timeout: timeout}))
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(timeout)
	return conn, nil
}

// Authenticate executa autenticação em 2 passos contra o LLDAP com escape RFC 4514/4515 e bloqueio de bind anônimo.
func (p *LLDAPProvider) Authenticate(ctx context.Context, username, password string) (*domain.LLDAPUserInfo, error) {
	trimmedUser := strings.TrimSpace(username)
	if trimmedUser == "" || password == "" {
		return nil, fmt.Errorf("%w: usuário e senha são obrigatórios", domain.ErrInvalidInput)
	}
	if p.cfg.BindPassword == "" {
		return nil, fmt.Errorf("%w: credencial de serviço LLDAP ausente", domain.ErrLLDAPUnavailable)
	}

	conn, err := p.dialFunc(ctx, p.cfg.URL, p.cfg.Timeout)
	if err != nil {
		return nil, fmt.Errorf("%w: falha ao conectar no diretório", domain.ErrLLDAPUnavailable)
	}
	defer func() {
		_ = conn.Close()
	}()
	conn.SetTimeout(p.cfg.Timeout)

	// Passo 1: Bind com a conta de serviço para pesquisa segura.
	if err := conn.Bind(p.cfg.BindDN, p.cfg.BindPassword); err != nil {
		return nil, fmt.Errorf("%w: falha no bind da conta de serviço", domain.ErrLLDAPUnavailable)
	}

	// Passo 2: Pesquisa do usuário aplicando escape obrigatório RFC 4515.
	escapedUser := ldap.EscapeFilter(trimmedUser)
	userFilter := fmt.Sprintf("(|(uid=%s)(mail=%s))", escapedUser, escapedUser)
	userReq := ldap.NewSearchRequest(
		p.cfg.UserSearchBase,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		2,
		int(p.cfg.Timeout.Seconds()),
		false,
		userFilter,
		[]string{"uid", "mail", "displayName", "cn", "memberOf"},
		nil,
	)

	userRes, err := conn.Search(userReq)
	if err != nil {
		if isLDAPNetworkOrUnavailableErr(err) {
			return nil, fmt.Errorf("%w: falha ao pesquisar usuário", domain.ErrLLDAPUnavailable)
		}
		return nil, domain.ErrInvalidCredentials
	}
	if userRes == nil || len(userRes.Entries) != 1 {
		return nil, domain.ErrInvalidCredentials
	}

	entry := userRes.Entries[0]
	if strings.TrimSpace(entry.DN) == "" {
		return nil, domain.ErrInvalidCredentials
	}

	// Passo 3: User Bind com o DN exato retornado pelo diretório e a senha do usuário.
	if err := conn.Bind(entry.DN, password); err != nil {
		if isLDAPInvalidCredentialsErr(err) {
			return nil, domain.ErrInvalidCredentials
		}
		if isLDAPNetworkOrUnavailableErr(err) {
			return nil, fmt.Errorf("%w: falha durante validação de credenciais", domain.ErrLLDAPUnavailable)
		}
		return nil, domain.ErrInvalidCredentials
	}

	// Passo 4: Re-bind com a conta de serviço para consultar os grupos do usuário.
	if err := conn.Bind(p.cfg.BindDN, p.cfg.BindPassword); err != nil {
		return nil, fmt.Errorf("%w: falha ao reestabelecer sessão de serviço", domain.ErrLLDAPUnavailable)
	}

	groups := make([]string, 0)
	groupSeen := make(map[string]struct{})
	addGroup := func(name string) {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if _, exists := groupSeen[key]; exists {
			return
		}
		groupSeen[key] = struct{}{}
		groups = append(groups, trimmed)
	}

	// Extrai grupos presentes no atributo memberOf (quando retornado pelo diretório).
	for _, memberOf := range entry.GetAttributeValues("memberOf") {
		addGroup(extractCNFromGroupValue(memberOf))
	}

	// Pesquisa grupos em ou=groups aplicando escape RFC 4515 sobre o DN do usuário.
	escapedDN := ldap.EscapeFilter(entry.DN)
	groupFilter := fmt.Sprintf("(&(objectClass=groupOfUniqueNames)(|(member=%s)(uniqueMember=%s)))", escapedDN, escapedDN)
	groupReq := ldap.NewSearchRequest(
		p.cfg.GroupSearchBase,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0,
		int(p.cfg.Timeout.Seconds()),
		false,
		groupFilter,
		[]string{"cn"},
		nil,
	)

	groupRes, err := conn.Search(groupReq)
	if err != nil {
		if isLDAPNetworkOrUnavailableErr(err) {
			return nil, fmt.Errorf("%w: falha ao consultar grupos do usuário", domain.ErrLLDAPUnavailable)
		}
	} else if groupRes != nil {
		for _, gEntry := range groupRes.Entries {
			addGroup(gEntry.GetAttributeValue("cn"))
		}
	}

	email := strings.ToLower(strings.TrimSpace(entry.GetAttributeValue("mail")))
	if email == "" {
		return nil, fmt.Errorf("%w: usuário LLDAP sem atributo de e-mail configurado", domain.ErrInvalidInput)
	}

	uid := strings.TrimSpace(entry.GetAttributeValue("uid"))
	if uid == "" {
		uid = trimmedUser
	}

	displayName := strings.TrimSpace(entry.GetAttributeValue("displayName"))
	if displayName == "" {
		displayName = strings.TrimSpace(entry.GetAttributeValue("cn"))
	}
	if displayName == "" {
		displayName = uid
	}

	isAdmin := false
	for _, g := range groups {
		if strings.EqualFold(g, p.cfg.AdminGroup) {
			isAdmin = true
			break
		}
	}

	return &domain.LLDAPUserInfo{
		UID:         uid,
		DN:          entry.DN,
		Email:       email,
		DisplayName: displayName,
		Groups:      groups,
		IsAdmin:     isAdmin,
	}, nil
}

// BuildUserDN constrói um DN seguro aplicando escape RFC 4514 no valor do RDN.
func BuildUserDN(uid, userSearchBase string) string {
	return fmt.Sprintf("uid=%s,%s", ldap.EscapeDN(strings.TrimSpace(uid)), strings.TrimSpace(userSearchBase))
}

func extractCNFromGroupValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsedDN, err := ldap.ParseDN(trimmed)
	if err == nil && len(parsedDN.RDNs) > 0 {
		for _, attr := range parsedDN.RDNs[0].Attributes {
			if strings.EqualFold(attr.Type, "cn") {
				return strings.TrimSpace(attr.Value)
			}
		}
	}
	return trimmed
}

func isLDAPInvalidCredentialsErr(err error) bool {
	if err == nil {
		return false
	}
	var ldapErr *ldap.Error
	if errors.As(err, &ldapErr) {
		switch ldapErr.ResultCode {
		case ldap.LDAPResultInvalidCredentials,
			ldap.LDAPResultInappropriateAuthentication,
			ldap.LDAPResultNoSuchObject,
			ldap.LDAPResultUnwillingToPerform:
			return true
		}
	}
	return false
}

func isLDAPNetworkOrUnavailableErr(err error) bool {
	if err == nil {
		return false
	}
	var ldapErr *ldap.Error
	if errors.As(err, &ldapErr) {
		switch ldapErr.ResultCode {
		case ldap.ErrorNetwork,
			ldap.LDAPResultUnavailable,
			ldap.LDAPResultBusy,
			ldap.LDAPResultTimeLimitExceeded,
			ldap.LDAPResultOperationsError,
			ldap.LDAPResultOther:
			return true
		}
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
