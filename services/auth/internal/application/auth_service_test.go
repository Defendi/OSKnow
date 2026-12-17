package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
)

type memoryAuthRepo struct {
	usersByID    map[string]*domain.User
	usersByEmail map[string]*domain.User
	workspaces   map[string]*domain.Workspace
	sessions     map[string]*domain.Session
	seq          int
}

func newMemoryAuthRepo() *memoryAuthRepo {
	return &memoryAuthRepo{
		usersByID:    make(map[string]*domain.User),
		usersByEmail: make(map[string]*domain.User),
		workspaces:   make(map[string]*domain.Workspace),
		sessions:     make(map[string]*domain.Session),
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
