package application

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
)

type memoryAuthRepo struct {
	usersByID       map[string]*domain.User
	usersByEmail    map[string]*domain.User
	oauthIdentities map[string]string
	workspaces      map[string]*domain.Workspace
	sessions        map[string]*domain.Session
	seq             int
}

func newMemoryAuthRepo() *memoryAuthRepo {
	return &memoryAuthRepo{
		usersByID:       make(map[string]*domain.User),
		usersByEmail:    make(map[string]*domain.User),
		oauthIdentities: make(map[string]string),
		workspaces:      make(map[string]*domain.Workspace),
		sessions:        make(map[string]*domain.Session),
	}
}

func (m *memoryAuthRepo) nextID(prefix string) string {
	m.seq++
	return prefix + "-" + string(rune('0'+m.seq))
}

func (m *memoryAuthRepo) CreateUserWithPersonalWorkspace(_ context.Context, params domain.CreateUserWithWorkspaceParams) (*domain.User, *domain.Workspace, error) {
	key := strings.ToLower(params.Email)
	if _, exists := m.usersByEmail[key]; exists {
		return nil, nil, domain.ErrEmailAlreadyExists
	}

	now := time.Now().UTC()
	user := &domain.User{
		ID:            m.nextID("user"),
		Email:         params.Email,
		Name:          params.Name,
		PasswordHash:  params.PasswordHash,
		EmailVerified: params.EmailVerified,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	m.usersByID[user.ID] = user
	m.usersByEmail[key] = user

	ws := &domain.Workspace{
		ID:          m.nextID("ws"),
		Name:        params.WorkspaceName,
		Slug:        params.WorkspaceSlug,
		IsPersonal:  true,
		OwnerUserID: user.ID,
		Role:        "Administrador",
		CreatedAt:   now,
	}
	m.workspaces[ws.ID] = ws
	return user, ws, nil
}

func (m *memoryAuthRepo) GetUserByEmail(_ context.Context, email string) (*domain.User, error) {
	user, ok := m.usersByEmail[strings.ToLower(email)]
	if !ok {
		return nil, nil
	}
	cp := *user
	return &cp, nil
}

func (m *memoryAuthRepo) EnsurePersonalWorkspace(_ context.Context, userID, workspaceName, workspaceSlug string) (*domain.Workspace, error) {
	for _, ws := range m.workspaces {
		if ws.OwnerUserID == userID && ws.IsPersonal {
			cp := *ws
			return &cp, nil
		}
	}
	ws := &domain.Workspace{
		ID:          m.nextID("ws"),
		Name:        workspaceName,
		Slug:        workspaceSlug,
		IsPersonal:  true,
		OwnerUserID: userID,
		Role:        "Administrador",
		CreatedAt:   time.Now().UTC(),
	}
	m.workspaces[ws.ID] = ws
	return ws, nil
}

func (m *memoryAuthRepo) RecordFailedLogin(_ context.Context, userID string, attempts int, lastFailedAt time.Time, lockedUntil *time.Time) error {
	user := m.usersByID[userID]
	user.FailedLoginAttempts = attempts
	t := lastFailedAt
	user.LastFailedLoginAt = &t
	if lockedUntil != nil {
		lu := *lockedUntil
		user.LockedUntil = &lu
	} else {
		user.LockedUntil = nil
	}
	return nil
}

func (m *memoryAuthRepo) ResetLoginFailures(_ context.Context, userID string) error {
	user := m.usersByID[userID]
	user.FailedLoginAttempts = 0
	user.LastFailedLoginAt = nil
	user.LockedUntil = nil
	return nil
}

func (m *memoryAuthRepo) CreateSession(_ context.Context, params domain.CreateSessionParams) (*domain.Session, error) {
	sess := &domain.Session{
		ID:                m.nextID("sess"),
		UserID:            params.UserID,
		ActiveWorkspaceID: params.ActiveWorkspaceID,
		TokenHash:         params.TokenHash,
		UserAgent:         params.UserAgent,
		IPAddress:         params.IPAddress,
		ExpiresAt:         params.ExpiresAt,
		CreatedAt:         time.Now().UTC(),
	}
	m.sessions[params.TokenHash] = sess
	return sess, nil
}

func (m *memoryAuthRepo) GetSessionByTokenHash(_ context.Context, tokenHash string, now time.Time) (*domain.SessionInfo, error) {
	sess, ok := m.sessions[tokenHash]
	if !ok || sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
		return nil, nil
	}
	user := m.usersByID[sess.UserID]
	if user == nil || !user.IsActive {
		return nil, nil
	}
	var wsCopy *domain.Workspace
	if ws, exists := m.workspaces[sess.ActiveWorkspaceID]; exists {
		cp := *ws
		wsCopy = &cp
	}
	return &domain.SessionInfo{
		User:      *user,
		Workspace: wsCopy,
		ExpiresAt: sess.ExpiresAt,
	}, nil
}

func (m *memoryAuthRepo) RevokeSessionByTokenHash(_ context.Context, tokenHash string, revokedAt time.Time) error {
	if sess, ok := m.sessions[tokenHash]; ok && sess.RevokedAt == nil {
		t := revokedAt
		sess.RevokedAt = &t
	}
	return nil
}

func (m *memoryAuthRepo) RevokeUserSessions(_ context.Context, userID, exceptTokenHash string, revokedAt time.Time) error {
	for tokenHash, sess := range m.sessions {
		if sess.UserID != userID || sess.RevokedAt != nil {
			continue
		}
		if exceptTokenHash != "" && tokenHash == exceptTokenHash {
			continue
		}
		t := revokedAt
		sess.RevokedAt = &t
	}
	return nil
}

func (m *memoryAuthRepo) FindOrCreateUserByOAuth(ctx context.Context, params domain.OAuthIdentityParams) (*domain.User, *domain.Workspace, error) {
	oauthKey := params.Provider + ":" + params.ProviderUserID
	if userID, ok := m.oauthIdentities[oauthKey]; ok {
		user := m.usersByID[userID]
		ws, err := m.EnsurePersonalWorkspace(ctx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		return user, ws, err
	}

	emailKey := strings.ToLower(params.Email)
	if existing, ok := m.usersByEmail[emailKey]; ok {
		m.oauthIdentities[oauthKey] = existing.ID
		ws, err := m.EnsurePersonalWorkspace(ctx, existing.ID, params.WorkspaceName, params.WorkspaceSlug)
		return existing, ws, err
	}

	now := time.Now().UTC()
	user := &domain.User{
		ID:            m.nextID("user"),
		Email:         emailKey,
		Name:          params.Name,
		EmailVerified: params.EmailVerified,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	m.usersByID[user.ID] = user
	m.usersByEmail[emailKey] = user
	m.oauthIdentities[oauthKey] = user.ID

	ws, err := m.EnsurePersonalWorkspace(ctx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
	return user, ws, err
}

func (m *memoryAuthRepo) UpsertLLDAPUser(ctx context.Context, params domain.LLDAPIdentityParams) (*domain.User, *domain.Workspace, error) {
	emailKey := strings.ToLower(params.Email)
	var found *domain.User
	for _, u := range m.usersByID {
		if u.AuthProvider == "lldap" && u.ExternalID == params.ExternalID && params.ExternalID != "" {
			found = u
			break
		}
	}
	if found == nil {
		if existing, ok := m.usersByEmail[emailKey]; ok {
			found = existing
		}
	}

	now := time.Now().UTC()
	if found != nil {
		if !found.IsActive {
			return nil, nil, domain.ErrAccountInactive
		}
		found.AuthProvider = "lldap"
		found.ExternalID = params.ExternalID
		found.PlatformRole = params.PlatformRole
		found.EmailVerified = true
		found.LastLoginAt = &now
		found.UpdatedAt = now
		ws, err := m.EnsurePersonalWorkspace(ctx, found.ID, params.WorkspaceName, params.WorkspaceSlug)
		cp := *found
		return &cp, ws, err
	}

	user := &domain.User{
		ID:            m.nextID("user"),
		Email:         emailKey,
		Name:          params.Name,
		AuthProvider:  "lldap",
		ExternalID:    params.ExternalID,
		PlatformRole:  params.PlatformRole,
		EmailVerified: true,
		IsActive:      true,
		LastLoginAt:   &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	m.usersByID[user.ID] = user
	m.usersByEmail[emailKey] = user
	ws, err := m.EnsurePersonalWorkspace(ctx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
	cp := *user
	return &cp, ws, err
}

func (m *memoryAuthRepo) UpdateLastLoginAt(_ context.Context, userID string, loggedInAt time.Time) error {
	if u, ok := m.usersByID[userID]; ok {
		t := loggedInAt
		u.LastLoginAt = &t
	}
	return nil
}

func (m *memoryAuthRepo) GetUserByID(_ context.Context, userID string) (*domain.User, error) {
	u, ok := m.usersByID[userID]
	if !ok {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (m *memoryAuthRepo) UpdateUserProfile(_ context.Context, params domain.UpdateUserProfileParams) (*domain.User, error) {
	u, ok := m.usersByID[params.UserID]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	u.Name = params.Name
	if params.AvatarURL != nil {
		u.AvatarURL = *params.AvatarURL
	}
	u.ContactEmail = params.ContactEmail
	u.JobTitle = params.JobTitle
	u.Bio = params.Bio
	u.UpdatedAt = time.Now().UTC()
	cp := *u
	return &cp, nil
}

func (m *memoryAuthRepo) UpdateUserAvatar(_ context.Context, userID, avatarURL string) error {
	u, ok := m.usersByID[userID]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.AvatarURL = avatarURL
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *memoryAuthRepo) UpdateUserPassword(_ context.Context, userID, passwordHash string) error {
	u, ok := m.usersByID[userID]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func newTestAuthService(now time.Time) (*AuthService, *memoryAuthRepo, *time.Time) {
	repo := newMemoryAuthRepo()
	hasher := infrastructure.NewArgon2idPasswordHasher()
	tokens := infrastructure.NewSecureTokenGenerator()
	clock := now
	svc := NewAuthService(repo, hasher, tokens).WithClock(func() time.Time { return clock })
	return svc, repo, &clock
}

func TestRegister_SuccessAndDuplicate(t *testing.T) {
	svc, repo, _ := newTestAuthService(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	ctx := context.Background()

	res, err := svc.Register(ctx, RegisterInput{
		Email:    "Maria@OSKnow.dev",
		Name:     "Maria Silva",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("cadastro falhou: %v", err)
	}

	if res.User.Email != "maria@osknow.dev" {
		t.Errorf("e-mail deveria ser normalizado, obteve %q", res.User.Email)
	}
	if !res.Workspace.IsPersonal || res.Workspace.Role != "Administrador" {
		t.Errorf("workspace pessoal inválido: %+v", res.Workspace)
	}
	if res.RawToken == "" {
		t.Fatal("token de sessão não gerado")
	}

	storedUser := repo.usersByEmail["maria@osknow.dev"]
	if storedUser.PasswordHash == "Password123" || !strings.HasPrefix(storedUser.PasswordHash, "$argon2id$") {
		t.Fatal("senha deve ser persistida como hash Argon2id")
	}

	_, err = svc.Register(ctx, RegisterInput{
		Email:    "maria@osknow.dev",
		Name:     "Outra Maria",
		Password: "Password123",
	})
	if !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("esperava ErrEmailAlreadyExists, obteve %v", err)
	}
}

func TestRegister_ValidationErrors(t *testing.T) {
	svc, _, _ := newTestAuthService(time.Now().UTC())
	ctx := context.Background()

	cases := []RegisterInput{
		{Email: "invalido", Name: "Teste", Password: "Password123"},
		{Email: "user@osknow.dev", Name: "   ", Password: "Password123"},
		{Email: "user@osknow.dev", Name: "Teste", Password: "short1"},
		{Email: "user@osknow.dev", Name: "Teste", Password: "onlyletters"},
		{Email: "user@osknow.dev", Name: "Teste", Password: "12345678"},
	}

	for _, tc := range cases {
		if _, err := svc.Register(ctx, tc); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("esperava ErrInvalidInput para %+v, obteve %v", tc, err)
		}
	}
}

func TestLogin_ThrottlingAndReset(t *testing.T) {
	base := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	svc, _, clock := newTestAuthService(base)
	ctx := context.Background()

	_, err := svc.Register(ctx, RegisterInput{
		Email:    "joao@osknow.dev",
		Name:     "João",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("erro no cadastro: %v", err)
	}

	// Falhas 1 a 4 retornam ErrInvalidCredentials genérico
	for i := 1; i <= 4; i++ {
		*clock = base.Add(time.Duration(i) * time.Second)
		_, err := svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "WrongPassword1"})
		if !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("tentativa %d: esperava ErrInvalidCredentials, obteve %v", i, err)
		}
	}

	// 5ª falha dentro de 15 minutos aciona bloqueio de 1 minuto (429)
	*clock = base.Add(5 * time.Second)
	_, err = svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "WrongPassword1"})
	var rateErr *domain.RateLimitError
	if !errors.As(err, &rateErr) {
		t.Fatalf("5ª falha: esperava RateLimitError, obteve %v", err)
	}
	if rateErr.RetryAfter != 1*time.Minute {
		t.Errorf("esperava RetryAfter=1m na 5ª falha, obteve %v", rateErr.RetryAfter)
	}

	// Mesmo com senha correta durante bloqueio, continua bloqueado
	*clock = base.Add(30 * time.Second)
	_, err = svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "Password123"})
	if !errors.As(err, &rateErr) {
		t.Fatalf("durante bloqueio deveria retornar RateLimitError, obteve %v", err)
	}

	// Após expirar bloqueio (1m5s), 6ª falha dobra o bloqueio para 2 minutos
	*clock = base.Add(70 * time.Second)
	_, err = svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "WrongPassword1"})
	if !errors.As(err, &rateErr) || rateErr.RetryAfter != 2*time.Minute {
		t.Fatalf("6ª falha deveria bloquear por 2m, obteve %v", err)
	}

	// Após expirar bloqueio de 2m, login válido funciona e reseta contador
	*clock = base.Add(4 * time.Minute)
	res, err := svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "Password123"})
	if err != nil {
		t.Fatalf("login válido após expiração falhou: %v", err)
	}
	if res.RawToken == "" {
		t.Fatal("sessão não emitida após login válido")
	}

	// Nova falha após sucesso começa novamente em 1 (não bloqueia imediatamente)
	*clock = base.Add(5 * time.Minute)
	_, err = svc.Login(ctx, LoginInput{Email: "joao@osknow.dev", Password: "WrongPassword1"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("após reset, 1ª falha deveria retornar ErrInvalidCredentials, obteve %v", err)
	}
}

func TestLogin_WindowResetAfter15Minutes(t *testing.T) {
	base := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	svc, repo, clock := newTestAuthService(base)
	ctx := context.Background()

	_, err := svc.Register(ctx, RegisterInput{
		Email:    "ana@osknow.dev",
		Name:     "Ana",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("erro no cadastro: %v", err)
	}

	for i := 1; i <= 4; i++ {
		_, _ = svc.Login(ctx, LoginInput{Email: "ana@osknow.dev", Password: "WrongPassword1"})
	}

	// Avança além de 15 minutos
	*clock = base.Add(16 * time.Minute)
	_, err = svc.Login(ctx, LoginInput{Email: "ana@osknow.dev", Password: "WrongPassword1"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("após janela de 15m, contador deveria reiniciar e retornar ErrInvalidCredentials, obteve %v", err)
	}
	if repo.usersByEmail["ana@osknow.dev"].FailedLoginAttempts != 1 {
		t.Errorf("esperava FailedLoginAttempts=1, obteve %d", repo.usersByEmail["ana@osknow.dev"].FailedLoginAttempts)
	}
}

func TestLogout_RevokesSession(t *testing.T) {
	svc, _, _ := newTestAuthService(time.Now().UTC())
	ctx := context.Background()

	res, err := svc.Register(ctx, RegisterInput{
		Email:    "carlos@osknow.dev",
		Name:     "Carlos",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("erro no cadastro: %v", err)
	}

	info, err := svc.GetSession(ctx, res.RawToken)
	if err != nil || info.User.Email != "carlos@osknow.dev" {
		t.Fatalf("sessão ativa esperada, obteve info=%+v err=%v", info, err)
	}

	if err := svc.Logout(ctx, res.RawToken); err != nil {
		t.Fatalf("erro no logout: %v", err)
	}

	if _, err := svc.GetSession(ctx, res.RawToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("sessão revogada deveria retornar ErrUnauthorized, obteve %v", err)
	}
}

type spyPasswordHasher struct {
	inner       domain.PasswordHasher
	verifyCalls int
	lastHash    string
}

func (s *spyPasswordHasher) Hash(password string) (string, error) {
	return s.inner.Hash(password)
}

func (s *spyPasswordHasher) Verify(password, encodedHash string) (bool, error) {
	s.verifyCalls++
	s.lastHash = encodedHash
	return s.inner.Verify(password, encodedHash)
}

func TestLogin_UnknownUserExecutesDummyVerify(t *testing.T) {
	repo := newMemoryAuthRepo()
	spy := &spyPasswordHasher{inner: infrastructure.NewArgon2idPasswordHasher()}
	tokens := infrastructure.NewSecureTokenGenerator()
	svc := NewAuthService(repo, spy, tokens)

	_, err := svc.Login(context.Background(), LoginInput{
		Email:    "inexistente@osknow.dev",
		Password: "Password123",
	})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperava ErrInvalidCredentials, obteve %v", err)
	}
	if spy.verifyCalls != 1 {
		t.Fatalf("esperava Verify chamado 1 vez para mitigar timing side-channel, obteve %d", spy.verifyCalls)
	}
	if spy.lastHash != dummyArgon2idHash {
		t.Fatalf("esperava Verify com dummyArgon2idHash, obteve %q", spy.lastHash)
	}
}

func TestGoogleOAuth_FirstAndSecondLoginWithMockOIDC(t *testing.T) {
	emailVerified := true
	oidcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "mock-access-token",
				"token_type":   "Bearer",
			})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer mock-access-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":            "google-sub-123",
				"email":          "sso-user@osknow.dev",
				"email_verified": emailVerified,
				"name":           "SSO User",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer oidcServer.Close()

	repo := newMemoryAuthRepo()
	hasher := infrastructure.NewArgon2idPasswordHasher()
	tokens := infrastructure.NewSecureTokenGenerator()
	provider := infrastructure.NewGoogleOAuthProvider(infrastructure.GoogleOAuthConfig{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURI:  "http://localhost:8080/auth/google/callback",
		AuthURL:      oidcServer.URL + "/auth",
		TokenURL:     oidcServer.URL + "/token",
		UserInfoURL:  oidcServer.URL + "/userinfo",
		HTTPClient:   oidcServer.Client(),
	})

	svc := NewAuthService(repo, hasher, tokens).WithOAuth(provider, "super-secret-session-key")
	ctx := context.Background()

	// 1º acesso via Google SSO -> cria conta + workspace pessoal
	authURL, stateCookie, _, err := svc.StartGoogleLogin("/workspaces/abc?tab=notes")
	if err != nil {
		t.Fatalf("erro ao iniciar OAuth: %v", err)
	}
	parsedAuthURL, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("URL OAuth inválida: %v", err)
	}
	state := parsedAuthURL.Query().Get("state")

	res1, returnTo, err := svc.CompleteGoogleLogin(ctx, state, stateCookie, "auth-code-1", "", "agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("erro no callback OAuth: %v", err)
	}
	if returnTo != "/workspaces/abc?tab=notes" {
		t.Errorf("return_to inesperado: %q", returnTo)
	}
	if !res1.Workspace.IsPersonal || res1.Workspace.Role != "Administrador" {
		t.Errorf("workspace pessoal inválido: %+v", res1.Workspace)
	}
	if len(repo.usersByID) != 1 || len(repo.workspaces) != 1 {
		t.Fatalf("esperava 1 usuário e 1 workspace, obteve users=%d ws=%d", len(repo.usersByID), len(repo.workspaces))
	}

	// 2º acesso Google SSO -> reutiliza conta e workspace sem duplicar
	authURL2, stateCookie2, _, err := svc.StartGoogleLogin("")
	if err != nil {
		t.Fatalf("erro no segundo StartGoogleLogin: %v", err)
	}
	parsed2, _ := url.Parse(authURL2)
	res2, returnTo2, err := svc.CompleteGoogleLogin(ctx, parsed2.Query().Get("state"), stateCookie2, "auth-code-2", "", "agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("erro no segundo callback OAuth: %v", err)
	}
	if returnTo2 != "/" {
		t.Errorf("esperava return_to='/', obteve %q", returnTo2)
	}
	if res2.User.ID != res1.User.ID || res2.Workspace.ID != res1.Workspace.ID {
		t.Fatalf("segundo login deveria reutilizar usuário e workspace existentes")
	}
	if len(repo.usersByID) != 1 || len(repo.workspaces) != 1 {
		t.Fatalf("não deveria duplicar usuário/workspace: users=%d ws=%d", len(repo.usersByID), len(repo.workspaces))
	}
}

func TestGoogleOAuth_SecurityValidations(t *testing.T) {
	oidcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":            "sub-unverified",
			"email":          "unverified@osknow.dev",
			"email_verified": false,
			"name":           "Unverified",
		})
	}))
	defer oidcServer.Close()

	repo := newMemoryAuthRepo()
	provider := infrastructure.NewGoogleOAuthProvider(infrastructure.GoogleOAuthConfig{
		ClientID:     "cid",
		ClientSecret: "csec",
		RedirectURI:  "http://localhost:8080/auth/google/callback",
		AuthURL:      oidcServer.URL + "/auth",
		TokenURL:     oidcServer.URL + "/token",
		UserInfoURL:  oidcServer.URL + "/userinfo",
		HTTPClient:   oidcServer.Client(),
	})
	svc := NewAuthService(repo, infrastructure.NewArgon2idPasswordHasher(), infrastructure.NewSecureTokenGenerator()).
		WithOAuth(provider, "secret-key")
	ctx := context.Background()

	// 1. Open Redirect em return_to deve ser sanitizado para "/"
	maliciousTargets := []string{"https://evil.com", "//evil.com", "/\\evil.com", "http://evil.com/phish", "/ok\r\nLocation: evil"}
	for _, target := range maliciousTargets {
		if got := SanitizeReturnTo(target); got != "/" {
			t.Errorf("SanitizeReturnTo(%q) = %q; esperava \"/\"", target, got)
		}
	}

	// 2. State ausente ou inválido -> ErrOAuthStateInvalid
	authURL, stateCookie, _, _ := svc.StartGoogleLogin("/home")
	parsed, _ := url.Parse(authURL)
	validState := parsed.Query().Get("state")

	if _, _, err := svc.CompleteGoogleLogin(ctx, "wrong-state", stateCookie, "code", "", "", ""); !errors.Is(err, domain.ErrOAuthStateInvalid) {
		t.Fatalf("state divergente deveria retornar ErrOAuthStateInvalid, obteve %v", err)
	}
	if _, _, err := svc.CompleteGoogleLogin(ctx, validState, "tampered.cookie", "code", "", "", ""); !errors.Is(err, domain.ErrOAuthStateInvalid) {
		t.Fatalf("cookie adulterado deveria retornar ErrOAuthStateInvalid, obteve %v", err)
	}

	// 3. Consentimento cancelado -> ErrOAuthCancelled
	if _, _, err := svc.CompleteGoogleLogin(ctx, validState, stateCookie, "", "access_denied", "", ""); !errors.Is(err, domain.ErrOAuthCancelled) {
		t.Fatalf("cancelamento deveria retornar ErrOAuthCancelled, obteve %v", err)
	}

	// 4. email_verified = false -> ErrEmailNotVerified e nenhuma conta criada
	if _, _, err := svc.CompleteGoogleLogin(ctx, validState, stateCookie, "code", "", "", ""); !errors.Is(err, domain.ErrEmailNotVerified) {
		t.Fatalf("email não verificado deveria retornar ErrEmailNotVerified, obteve %v", err)
	}
	if len(repo.usersByID) != 0 {
		t.Fatalf("não deveria criar usuário quando email_verified=false")
	}
}

type stubLLDAPProvider struct {
	authFn func(ctx context.Context, username, password string) (*domain.LLDAPUserInfo, error)
}

func (s *stubLLDAPProvider) Authenticate(ctx context.Context, username, password string) (*domain.LLDAPUserInfo, error) {
	return s.authFn(ctx, username, password)
}

func TestLoginLLDAP_JITAdminDemotionInactiveAndUnavailable(t *testing.T) {
	base := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	svc, repo, _ := newTestAuthService(base)
	ctx := context.Background()

	// 1. LLDAP desabilitado -> ErrLLDAPDisabled
	if _, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: "Admin@123456"}); !errors.Is(err, domain.ErrLLDAPDisabled) {
		t.Fatalf("esperava ErrLLDAPDisabled, obteve %v", err)
	}
	if status := svc.ProvidersStatus(); status.LLDAP {
		t.Fatalf("esperava LLDAP=false quando não configurado")
	}

	isAdmin := true
	lldapErr := error(nil)
	svc.WithLLDAP(&stubLLDAPProvider{
		authFn: func(_ context.Context, username, password string) (*domain.LLDAPUserInfo, error) {
			if lldapErr != nil {
				return nil, lldapErr
			}
			if password != "Admin@123456" {
				return nil, domain.ErrInvalidCredentials
			}
			return &domain.LLDAPUserInfo{
				UID:         username,
				Email:       "admin@gotryx.local",
				DisplayName: "Admin GoTryx",
				IsAdmin:     isAdmin,
			}, nil
		},
	}, true)

	if status := svc.ProvidersStatus(); !status.LLDAP || !status.Local {
		t.Fatalf("esperava LLDAP=true e Local=true, obteve %+v", status)
	}

	// 2. Senha vazia -> ErrInvalidInput
	if _, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: ""}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("esperava ErrInvalidInput para senha vazia, obteve %v", err)
	}

	// 3. Primeiro login admin -> JIT cria usuário admin + workspace pessoal
	res1, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: "Admin@123456"})
	if err != nil {
		t.Fatalf("login LLDAP admin falhou: %v", err)
	}
	if res1.User.PlatformRole != "admin" || res1.User.AuthProvider != "lldap" || res1.RawToken == "" {
		t.Fatalf("resultado LLDAP admin inesperado: %+v", res1.User)
	}
	if !res1.Workspace.IsPersonal || res1.Workspace.Role != "Administrador" {
		t.Fatalf("workspace pessoal não criado no JIT: %+v", res1.Workspace)
	}

	// 4. Remoção do grupo admin -> próximo login rebaixa platform_role para user preservando workspace
	isAdmin = false
	res2, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: "Admin@123456"})
	if err != nil {
		t.Fatalf("relogin LLDAP falhou: %v", err)
	}
	if res2.User.PlatformRole != "user" || res2.Workspace.ID != res1.Workspace.ID {
		t.Fatalf("esperava rebaixamento para user preservando workspace: user=%+v ws=%+v", res2.User, res2.Workspace)
	}

	// 5. Conta desativada -> ErrAccountInactive
	repo.usersByID[res1.User.ID].IsActive = false
	if _, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: "Admin@123456"}); !errors.Is(err, domain.ErrAccountInactive) {
		t.Fatalf("esperava ErrAccountInactive para conta desativada, obteve %v", err)
	}

	// 6. LLDAP indisponível -> ErrLLDAPUnavailable
	lldapErr = domain.ErrLLDAPUnavailable
	if _, err := svc.LoginLLDAP(ctx, LLDAPLoginInput{Username: "admin.gotryx", Password: "Admin@123456"}); !errors.Is(err, domain.ErrLLDAPUnavailable) {
		t.Fatalf("esperava ErrLLDAPUnavailable, obteve %v", err)
	}
}

func TestChangePassword_RevokesOtherSessions(t *testing.T) {
	base := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	svc, _, _ := newTestAuthService(base)
	ctx := context.Background()

	reg, err := svc.Register(ctx, RegisterInput{
		Email:    "sec@osknow.dev",
		Name:     "Sec User",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("cadastro falhou: %v", err)
	}

	login2, err := svc.Login(ctx, LoginInput{
		Email:    "sec@osknow.dev",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("segundo login falhou: %v", err)
	}

	// Altera senha mantendo a sessão atual (login2) e revogando a sessão antiga (reg).
	err = svc.ChangePassword(ctx, ChangePasswordInput{
		UserID:              reg.User.ID,
		CurrentPassword:     "Password123",
		NewPassword:         "NewPassword456",
		CurrentSessionToken: login2.RawToken,
	})
	if err != nil {
		t.Fatalf("ChangePassword falhou: %v", err)
	}

	if _, err := svc.GetSession(ctx, reg.RawToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("outra sessão deveria ter sido revogada após troca de senha, obteve %v", err)
	}
	if info, err := svc.GetSession(ctx, login2.RawToken); err != nil || info.User.ID != reg.User.ID {
		t.Fatalf("sessão atual deveria permanecer válida, obteve info=%+v err=%v", info, err)
	}

	// Sem CurrentSessionToken, todas as sessões ativas são revogadas.
	err = svc.ChangePassword(ctx, ChangePasswordInput{
		UserID:          reg.User.ID,
		CurrentPassword: "NewPassword456",
		NewPassword:     "FinalPassword789",
	})
	if err != nil {
		t.Fatalf("segunda troca de senha falhou: %v", err)
	}
	if _, err := svc.GetSession(ctx, login2.RawToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("todas as sessões deveriam ser revogadas quando sem sessão atual, obteve %v", err)
	}
}

func TestLogin_InactiveAccount_ValidatesPasswordBeforeReturningInactive(t *testing.T) {
	repo := newMemoryAuthRepo()
	spy := &spyPasswordHasher{inner: infrastructure.NewArgon2idPasswordHasher()}
	tokens := infrastructure.NewSecureTokenGenerator()
	svc := NewAuthService(repo, spy, tokens)
	ctx := context.Background()

	res, err := svc.Register(ctx, RegisterInput{
		Email:    "inativo@osknow.dev",
		Name:     "Usuario Inativo",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("cadastro falhou: %v", err)
	}
	repo.usersByID[res.User.ID].IsActive = false
	storedHash := repo.usersByID[res.User.ID].PasswordHash

	// Senha incorreta em conta inativa -> ErrInvalidCredentials (evita enumeração) e valida contra hash real.
	_, err = svc.Login(ctx, LoginInput{
		Email:    "inativo@osknow.dev",
		Password: "WrongPassword1",
	})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("conta inativa com senha incorreta deveria retornar ErrInvalidCredentials, obteve %v", err)
	}
	if spy.lastHash != storedHash {
		t.Fatalf("esperava Verify contra hash real do usuário antes de checar IsActive")
	}

	// Senha correta em conta inativa -> ErrAccountInactive.
	_, err = svc.Login(ctx, LoginInput{
		Email:    "inativo@osknow.dev",
		Password: "Password123",
	})
	if !errors.Is(err, domain.ErrAccountInactive) {
		t.Fatalf("conta inativa com senha correta deveria retornar ErrAccountInactive, obteve %v", err)
	}
}
