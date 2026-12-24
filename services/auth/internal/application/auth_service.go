package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

const (
	minPasswordLength      = 8
	maxPasswordLength      = 128
	maxNameLength          = 120
	maxJobTitleLength      = 120
	maxBioLength           = 300
	maxAvatarURLLength     = 3 * 1024 * 1024 // suporta data URI base64 de imagem até 2 MiB
	maxFailedLoginAttempts = 5
	failureWindow          = 15 * time.Minute
	baseLockDuration       = 1 * time.Minute
	maxLockDuration        = 15 * time.Minute
	defaultSessionTTL      = 7 * 24 * time.Hour
	oauthStateTTL          = 10 * time.Minute
	dummyArgon2idHash      = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

// RegisterInput representa os dados recebidos para cadastro local.
type RegisterInput struct {
	Email     string
	Name      string
	Password  string
	UserAgent string
	IPAddress string
}

// LoginInput representa os dados recebidos para login local.
type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IPAddress string
}

// LLDAPLoginInput representa os dados recebidos para login corporativo via LLDAP.
type LLDAPLoginInput struct {
	Username  string
	Password  string
	UserAgent string
	IPAddress string
}

// UpdateProfileInput representa os dados editáveis do perfil pessoal do usuário.
type UpdateProfileInput struct {
	UserID       string
	Name         string
	AvatarURL    *string
	ContactEmail string
	JobTitle     string
	Bio          string
}

// ChangePasswordInput representa os dados para troca de senha de uma conta local.
type ChangePasswordInput struct {
	UserID              string
	CurrentPassword     string
	NewPassword         string
	CurrentSessionToken string
}

// AuthService implementa os casos de uso de autenticação local, SSO OAuth, LLDAP e gestão de sessão.
type AuthService struct {
	repo                     domain.AuthRepository
	hasher                   domain.PasswordHasher
	tokens                   domain.TokenGenerator
	oauth                    domain.OAuthProvider
	oauthStateSecret         []byte
	lldap                    domain.LLDAPProvider
	lldapEnabled             bool
	localAuthEnabled         bool
	localRegistrationEnabled bool
	googleAuthEnabled        bool
	sessionTTL               time.Duration
	now                      func() time.Time
}

// NewAuthService cria uma instância do serviço de autenticação.
func NewAuthService(
	repo domain.AuthRepository,
	hasher domain.PasswordHasher,
	tokens domain.TokenGenerator,
) *AuthService {
	return &AuthService{
		repo:                     repo,
		hasher:                   hasher,
		tokens:                   tokens,
		localAuthEnabled:         true,
		localRegistrationEnabled: true,
		googleAuthEnabled:        true,
		sessionTTL:               defaultSessionTTL,
		now:                      func() time.Time { return time.Now().UTC() },
	}
}

// WithAuthFlags configura o enforcement das flags independentes de provedores de autenticação.
func (s *AuthService) WithAuthFlags(localEnabled, localRegistrationEnabled, googleEnabled bool) *AuthService {
	s.localAuthEnabled = localEnabled
	s.localRegistrationEnabled = localRegistrationEnabled
	s.googleAuthEnabled = googleEnabled
	return s
}

// WithOAuth configura o provedor OAuth/OIDC e o segredo HMAC usado para assinar o cookie de state.
func (s *AuthService) WithOAuth(provider domain.OAuthProvider, stateSecret string) *AuthService {
	s.oauth = provider
	if strings.TrimSpace(stateSecret) != "" {
		sum := sha256.Sum256([]byte(stateSecret))
		s.oauthStateSecret = sum[:]
	}
	return s
}

// WithLLDAP configura o provedor LLDAP (LDAP v3) e seu estado de habilitação.
func (s *AuthService) WithLLDAP(provider domain.LLDAPProvider, enabled bool) *AuthService {
	s.lldap = provider
	s.lldapEnabled = enabled && provider != nil
	return s
}

// ProvidersStatus retorna quais provedores de autenticação estão ativos na instância.
func (s *AuthService) ProvidersStatus() domain.AuthProvidersStatus {
	return domain.AuthProvidersStatus{
		Google:            s.googleAuthEnabled && s.oauth != nil && len(s.oauthStateSecret) > 0,
		LLDAP:             s.lldapEnabled && s.lldap != nil,
		Local:             s.localAuthEnabled,
		LocalRegistration: s.localAuthEnabled && s.localRegistrationEnabled,
	}
}

// WithClock permite sobrescrever o relógio para testes determinísticos.
func (s *AuthService) WithClock(now func() time.Time) *AuthService {
	if now != nil {
		s.now = now
	}
	return s
}

// Register valida os dados, cria usuário com hash seguro, provisiona workspace pessoal e emite sessão.
func (s *AuthService) Register(ctx context.Context, input RegisterInput) (*domain.AuthResult, error) {
	if !s.localAuthEnabled || !s.localRegistrationEnabled {
		return nil, domain.ErrLocalRegistrationDisabled
	}
	email, err := normalizeAndValidateEmail(input.Email)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > maxNameLength {
		return nil, fmt.Errorf("%w: nome é obrigatório e deve ter até %d caracteres", domain.ErrInvalidInput, maxNameLength)
	}

	if err := validatePasswordStrength(input.Password); err != nil {
		return nil, err
	}

	passwordHash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return nil, fmt.Errorf("falha ao processar credencial: %w", err)
	}

	wsName := fmt.Sprintf("Workspace de %s", name)
	wsSlug, err := buildPersonalWorkspaceSlug(name)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar identificador de workspace: %w", err)
	}

	user, ws, err := s.repo.CreateUserWithPersonalWorkspace(ctx, domain.CreateUserWithWorkspaceParams{
		Email:         email,
		Name:          name,
		PasswordHash:  passwordHash,
		EmailVerified: false,
		WorkspaceName: wsName,
		WorkspaceSlug: wsSlug,
	})
	if err != nil {
		return nil, err
	}

	return s.issueSession(ctx, *user, *ws, input.UserAgent, input.IPAddress)
}

// Login autentica usuário via e-mail e senha com proteção contra força bruta (5 falhas/15min).
func (s *AuthService) Login(ctx context.Context, input LoginInput) (*domain.AuthResult, error) {
	if !s.localAuthEnabled {
		return nil, domain.ErrLocalAuthDisabled
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" || input.Password == "" {
		return nil, fmt.Errorf("%w: e-mail e senha são obrigatórios", domain.ErrInvalidInput)
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil || user.PasswordHash == "" {
		_, _ = s.hasher.Verify(input.Password, dummyArgon2idHash)
		return nil, domain.ErrInvalidCredentials
	}

	now := s.now()
	if user.IsActive && user.LockedUntil != nil && user.LockedUntil.After(now) {
		return nil, &domain.RateLimitError{
			RetryAfter: user.LockedUntil.Sub(now),
		}
	}

	valid, err := s.hasher.Verify(input.Password, user.PasswordHash)
	if err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	if !valid {
		if !user.IsActive {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, s.handleFailedLogin(ctx, user, now)
	}

	if !user.IsActive {
		return nil, domain.ErrAccountInactive
	}

	if user.FailedLoginAttempts > 0 || user.LastFailedLoginAt != nil || user.LockedUntil != nil {
		if err := s.repo.ResetLoginFailures(ctx, user.ID); err != nil {
			return nil, err
		}
	}

	wsSlug, err := buildPersonalWorkspaceSlug(user.Name)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar identificador de workspace: %w", err)
	}
	wsName := "Workspace Pessoal"
	if strings.TrimSpace(user.Name) != "" {
		wsName = fmt.Sprintf("Workspace de %s", strings.TrimSpace(user.Name))
	}

	ws, err := s.repo.EnsurePersonalWorkspace(ctx, user.ID, wsName, wsSlug)
	if err != nil {
		return nil, err
	}

	_ = s.repo.UpdateLastLoginAt(ctx, user.ID, now)

	return s.issueSession(ctx, *user, *ws, input.UserAgent, input.IPAddress)
}

// LoginLLDAP autentica via diretório LLDAP, executa provisionamento JIT e sincroniza platform_role.
func (s *AuthService) LoginLLDAP(ctx context.Context, input LLDAPLoginInput) (*domain.AuthResult, error) {
	if !s.lldapEnabled || s.lldap == nil {
		return nil, domain.ErrLLDAPDisabled
	}

	username := strings.TrimSpace(input.Username)
	if username == "" || input.Password == "" {
		return nil, fmt.Errorf("%w: usuário e senha são obrigatórios", domain.ErrInvalidInput)
	}
	if len(username) > 255 {
		return nil, fmt.Errorf("%w: usuário excede o tamanho máximo permitido", domain.ErrInvalidInput)
	}

	lldapUser, err := s.lldap.Authenticate(ctx, username, input.Password)
	if err != nil {
		return nil, err
	}

	email, err := normalizeAndValidateEmail(lldapUser.Email)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(lldapUser.DisplayName)
	if name == "" {
		name = strings.TrimSpace(lldapUser.UID)
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if len([]rune(name)) > maxNameLength {
		name = string([]rune(name)[:maxNameLength])
	}

	platformRole := "user"
	if lldapUser.IsAdmin {
		platformRole = "admin"
	}

	wsName := fmt.Sprintf("Workspace de %s", name)
	wsSlug, err := buildPersonalWorkspaceSlug(name)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar identificador de workspace: %w", err)
	}

	user, ws, err := s.repo.UpsertLLDAPUser(ctx, domain.LLDAPIdentityParams{
		ExternalID:    strings.TrimSpace(lldapUser.UID),
		Email:         email,
		Name:          name,
		PlatformRole:  platformRole,
		WorkspaceName: wsName,
		WorkspaceSlug: wsSlug,
	})
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, domain.ErrAccountInactive
	}

	return s.issueSession(ctx, *user, *ws, input.UserAgent, input.IPAddress)
}

// Logout revoga imediatamente a sessão associada ao token bruto, se presente.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	tokenHash := s.tokens.Hash(rawToken)
	return s.repo.RevokeSessionByTokenHash(ctx, tokenHash, s.now())
}

// GetSession valida o token de sessão bruto e retorna os dados do usuário e workspace ativo.
func (s *AuthService) GetSession(ctx context.Context, rawToken string) (*domain.SessionInfo, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, domain.ErrUnauthorized
	}

	tokenHash := s.tokens.Hash(rawToken)
	info, err := s.repo.GetSessionByTokenHash(ctx, tokenHash, s.now())
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, domain.ErrUnauthorized
	}
	return info, nil
}

// GetProfile retorna o perfil completo do usuário autenticado com indicação de permissão para alterar senha.
func (s *AuthService) GetProfile(ctx context.Context, userID string) (*domain.UserProfile, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, domain.ErrUnauthorized
	}

	user, err := s.repo.GetUserByID(ctx, uid)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrUserNotFound
	}
	return toUserProfile(user), nil
}

// UpdateProfile valida e atualiza os dados de perfil do usuário autenticado.
func (s *AuthService) UpdateProfile(ctx context.Context, input UpdateProfileInput) (*domain.UserProfile, error) {
	uid := strings.TrimSpace(input.UserID)
	if uid == "" {
		return nil, domain.ErrUnauthorized
	}

	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > maxNameLength {
		return nil, fmt.Errorf("%w: nome é obrigatório e deve ter até %d caracteres", domain.ErrInvalidInput, maxNameLength)
	}

	contactEmail := strings.TrimSpace(input.ContactEmail)
	if contactEmail != "" {
		normalized, err := normalizeAndValidateEmail(contactEmail)
		if err != nil {
			return nil, fmt.Errorf("%w: e-mail de contato inválido", domain.ErrInvalidInput)
		}
		contactEmail = normalized
	}

	jobTitle := strings.TrimSpace(input.JobTitle)
	if len([]rune(jobTitle)) > maxJobTitleLength {
		return nil, fmt.Errorf("%w: cargo/função deve ter até %d caracteres", domain.ErrInvalidInput, maxJobTitleLength)
	}

	bio := strings.TrimSpace(input.Bio)
	if len([]rune(bio)) > maxBioLength {
		return nil, fmt.Errorf("%w: biografia deve ter até %d caracteres", domain.ErrInvalidInput, maxBioLength)
	}

	var sanitizedAvatar *string
	if input.AvatarURL != nil {
		trimmedAvatar := strings.TrimSpace(*input.AvatarURL)
		if err := validateAvatarURL(trimmedAvatar); err != nil {
			return nil, err
		}
		sanitizedAvatar = &trimmedAvatar
	}

	updated, err := s.repo.UpdateUserProfile(ctx, domain.UpdateUserProfileParams{
		UserID:       uid,
		Name:         name,
		AvatarURL:    sanitizedAvatar,
		ContactEmail: contactEmail,
		JobTitle:     jobTitle,
		Bio:          bio,
	})
	if err != nil {
		return nil, err
	}
	return toUserProfile(updated), nil
}

// UpdateAvatar valida e persiste uma URL ou data URI segura de avatar para o usuário autenticado.
func (s *AuthService) UpdateAvatar(ctx context.Context, userID, avatarURL string) (string, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return "", domain.ErrUnauthorized
	}

	trimmed := strings.TrimSpace(avatarURL)
	if trimmed == "" {
		return "", fmt.Errorf("%w: avatar é obrigatório", domain.ErrInvalidInput)
	}
	if err := validateAvatarURL(trimmed); err != nil {
		return "", err
	}

	if err := s.repo.UpdateUserAvatar(ctx, uid, trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// ChangePassword altera a senha de contas locais (bloqueia contas Google/LLDAP com ErrPasswordManagedBySSO).
func (s *AuthService) ChangePassword(ctx context.Context, input ChangePasswordInput) error {
	uid := strings.TrimSpace(input.UserID)
	if uid == "" {
		return domain.ErrUnauthorized
	}

	user, err := s.repo.GetUserByID(ctx, uid)
	if err != nil {
		return err
	}
	if user == nil {
		return domain.ErrUserNotFound
	}

	provider := strings.ToLower(strings.TrimSpace(user.AuthProvider))
	if provider != "" && provider != "local" {
		return domain.ErrPasswordManagedBySSO
	}

	if input.CurrentPassword == "" || input.NewPassword == "" {
		return fmt.Errorf("%w: senha atual e nova senha são obrigatórias", domain.ErrInvalidInput)
	}

	valid, err := s.hasher.Verify(input.CurrentPassword, user.PasswordHash)
	if err != nil || !valid {
		return domain.ErrInvalidCredentials
	}

	if err := validatePasswordStrength(input.NewPassword); err != nil {
		return err
	}

	newHash, err := s.hasher.Hash(input.NewPassword)
	if err != nil {
		return fmt.Errorf("falha ao processar nova credencial: %w", err)
	}

	if err := s.repo.UpdateUserPassword(ctx, uid, newHash); err != nil {
		return err
	}

	exceptHash := ""
	if rawToken := strings.TrimSpace(input.CurrentSessionToken); rawToken != "" {
		exceptHash = s.tokens.Hash(rawToken)
	}
	return s.repo.RevokeUserSessions(ctx, uid, exceptHash, s.now())
}

func toUserProfile(user *domain.User) *domain.UserProfile {
	provider := strings.ToLower(strings.TrimSpace(user.AuthProvider))
	if provider == "" {
		provider = "local"
	}
	role := strings.TrimSpace(user.PlatformRole)
	if role == "" {
		role = "user"
	}
	return &domain.UserProfile{
		ID:                user.ID,
		Email:             user.Email,
		Name:              user.Name,
		AuthProvider:      provider,
		PlatformRole:      role,
		AvatarURL:         user.AvatarURL,
		ContactEmail:      user.ContactEmail,
		JobTitle:          user.JobTitle,
		Bio:               user.Bio,
		CanChangePassword: provider == "local",
		LastLoginAt:       user.LastLoginAt,
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
	}
}

func validateAvatarURL(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > maxAvatarURLLength {
		return fmt.Errorf("%w: avatar excede o tamanho máximo permitido", domain.ErrInvalidInput)
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		if strings.ContainsAny(raw, "\r\n\t ") {
			return fmt.Errorf("%w: URL de avatar inválida", domain.ErrInvalidInput)
		}
		return nil
	}
	if strings.HasPrefix(lower, "data:image/png;base64,") ||
		strings.HasPrefix(lower, "data:image/jpeg;base64,") ||
		strings.HasPrefix(lower, "data:image/webp;base64,") {
		commaIdx := strings.IndexByte(raw, ',')
		if commaIdx < 0 || commaIdx+1 >= len(raw) {
			return fmt.Errorf("%w: data URI de avatar inválida", domain.ErrInvalidInput)
		}
		if _, err := base64.StdEncoding.DecodeString(raw[commaIdx+1:]); err != nil {
			return fmt.Errorf("%w: conteúdo base64 do avatar inválido", domain.ErrInvalidInput)
		}
		return nil
	}
	return fmt.Errorf("%w: esquema de avatar não permitido (use https://, http:// ou imagem PNG/JPEG/WebP)", domain.ErrInvalidInput)
}

type oauthStatePayload struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	ReturnTo string `json:"r"`
	Exp      int64  `json:"e"`
}

// StartGoogleLogin inicia o fluxo OAuth 2.0 / OIDC gerando state/nonce assinados e URL de redirecionamento.
func (s *AuthService) StartGoogleLogin(returnTo string) (string, string, time.Time, error) {
	if !s.googleAuthEnabled {
		return "", "", time.Time{}, domain.ErrGoogleAuthDisabled
	}
	if s.oauth == nil || len(s.oauthStateSecret) == 0 {
		return "", "", time.Time{}, fmt.Errorf("%w: provedor OAuth não configurado", domain.ErrOAuthExchangeFailed)
	}

	state, _, err := s.tokens.Generate()
	if err != nil {
		return "", "", time.Time{}, err
	}
	nonce, _, err := s.tokens.Generate()
	if err != nil {
		return "", "", time.Time{}, err
	}

	expiresAt := s.now().Add(oauthStateTTL)
	payload := oauthStatePayload{
		State:    state,
		Nonce:    nonce,
		ReturnTo: SanitizeReturnTo(returnTo),
		Exp:      expiresAt.Unix(),
	}

	cookieVal, err := s.signOAuthState(payload)
	if err != nil {
		return "", "", time.Time{}, err
	}

	return s.oauth.AuthCodeURL(state, nonce), cookieVal, expiresAt, nil
}

// CompleteGoogleLogin valida state, troca code por userinfo, exige email_verified=true e inicia sessão.
func (s *AuthService) CompleteGoogleLogin(
	ctx context.Context,
	queryState string,
	cookieValue string,
	code string,
	oauthError string,
	userAgent string,
	ipAddress string,
) (*domain.AuthResult, string, error) {
	if !s.googleAuthEnabled {
		return nil, "/", domain.ErrGoogleAuthDisabled
	}
	if strings.TrimSpace(oauthError) != "" {
		return nil, "/", domain.ErrOAuthCancelled
	}
	if s.oauth == nil || len(s.oauthStateSecret) == 0 {
		return nil, "/", fmt.Errorf("%w: provedor OAuth não configurado", domain.ErrOAuthExchangeFailed)
	}

	payload, err := s.verifyOAuthState(cookieValue, queryState)
	if err != nil {
		return nil, "/", err
	}

	if strings.TrimSpace(code) == "" {
		return nil, "/", domain.ErrOAuthStateInvalid
	}

	userInfo, err := s.oauth.ExchangeAndFetchUserInfo(ctx, strings.TrimSpace(code))
	if err != nil {
		return nil, "/", err
	}

	if userInfo == nil || !userInfo.EmailVerified || strings.TrimSpace(userInfo.Sub) == "" || strings.TrimSpace(userInfo.Email) == "" {
		return nil, "/", domain.ErrEmailNotVerified
	}

	email, err := normalizeAndValidateEmail(userInfo.Email)
	if err != nil {
		return nil, "/", domain.ErrEmailNotVerified
	}

	name := strings.TrimSpace(userInfo.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if len([]rune(name)) > maxNameLength {
		name = string([]rune(name)[:maxNameLength])
	}

	wsName := fmt.Sprintf("Workspace de %s", name)
	wsSlug, err := buildPersonalWorkspaceSlug(name)
	if err != nil {
		return nil, "/", fmt.Errorf("falha ao gerar identificador de workspace: %w", err)
	}

	user, ws, err := s.repo.FindOrCreateUserByOAuth(ctx, domain.OAuthIdentityParams{
		Provider:       "google",
		ProviderUserID: userInfo.Sub,
		Email:          email,
		Name:           name,
		EmailVerified:  true,
		WorkspaceName:  wsName,
		WorkspaceSlug:  wsSlug,
	})
	if err != nil {
		return nil, "/", err
	}
	if !user.IsActive {
		return nil, "/", domain.ErrAccountInactive
	}
	_ = s.repo.UpdateLastLoginAt(ctx, user.ID, s.now())

	res, err := s.issueSession(ctx, *user, *ws, userAgent, ipAddress)
	if err != nil {
		return nil, "/", err
	}

	return res, SanitizeReturnTo(payload.ReturnTo), nil
}

// SanitizeReturnTo garante que o redirecionamento pós-login seja exclusivamente um caminho relativo interno seguro.
func SanitizeReturnTo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/\\") {
		return "/"
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return "/"
	}
	return trimmed
}

func (s *AuthService) signOAuthState(payload oauthStatePayload) (string, error) {
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("falha ao serializar state OAuth: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(rawJSON)
	mac := hmac.New(sha256.New, s.oauthStateSecret)
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (s *AuthService) verifyOAuthState(cookieValue, queryState string) (*oauthStatePayload, error) {
	if strings.TrimSpace(cookieValue) == "" || strings.TrimSpace(queryState) == "" {
		return nil, domain.ErrOAuthStateInvalid
	}

	parts := strings.Split(cookieValue, ".")
	if len(parts) != 2 {
		return nil, domain.ErrOAuthStateInvalid
	}

	mac := hmac.New(sha256.New, s.oauthStateSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := mac.Sum(nil)

	actualSig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(actualSig, expectedSig) {
		return nil, domain.ErrOAuthStateInvalid
	}

	rawJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, domain.ErrOAuthStateInvalid
	}

	var payload oauthStatePayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return nil, domain.ErrOAuthStateInvalid
	}

	if payload.Exp <= s.now().Unix() {
		return nil, domain.ErrOAuthStateInvalid
	}

	if subtle.ConstantTimeCompare([]byte(payload.State), []byte(queryState)) != 1 {
		return nil, domain.ErrOAuthStateInvalid
	}

	return &payload, nil
}

func (s *AuthService) handleFailedLogin(ctx context.Context, user *domain.User, now time.Time) error {
	attempts := 1
	if user.LastFailedLoginAt != nil && now.Sub(*user.LastFailedLoginAt) <= failureWindow {
		attempts = user.FailedLoginAttempts + 1
	}

	var lockedUntil *time.Time
	if attempts >= maxFailedLoginAttempts {
		exponent := attempts - maxFailedLoginAttempts
		if exponent > 4 {
			exponent = 4
		}
		lockDuration := baseLockDuration << exponent
		if lockDuration > maxLockDuration {
			lockDuration = maxLockDuration
		}
		until := now.Add(lockDuration)
		lockedUntil = &until

		if err := s.repo.RecordFailedLogin(ctx, user.ID, attempts, now, lockedUntil); err != nil {
			return err
		}
		return &domain.RateLimitError{RetryAfter: lockDuration}
	}

	if err := s.repo.RecordFailedLogin(ctx, user.ID, attempts, now, nil); err != nil {
		return err
	}
	return domain.ErrInvalidCredentials
}

func (s *AuthService) issueSession(
	ctx context.Context,
	user domain.User,
	ws domain.Workspace,
	userAgent string,
	ipAddress string,
) (*domain.AuthResult, error) {
	rawToken, tokenHash, err := s.tokens.Generate()
	if err != nil {
		return nil, err
	}

	expiresAt := s.now().Add(s.sessionTTL)
	_, err = s.repo.CreateSession(ctx, domain.CreateSessionParams{
		UserID:            user.ID,
		ActiveWorkspaceID: ws.ID,
		TokenHash:         tokenHash,
		UserAgent:         truncateString(strings.TrimSpace(userAgent), 512),
		IPAddress:         truncateString(strings.TrimSpace(ipAddress), 64),
		ExpiresAt:         expiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &domain.AuthResult{
		User:      user,
		Workspace: ws,
		RawToken:  rawToken,
		ExpiresAt: expiresAt,
	}, nil
}

func normalizeAndValidateEmail(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || len(trimmed) > 254 {
		return "", fmt.Errorf("%w: e-mail inválido", domain.ErrInvalidInput)
	}

	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return "", fmt.Errorf("%w: e-mail inválido", domain.ErrInvalidInput)
	}

	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		return "", fmt.Errorf("%w: e-mail inválido", domain.ErrInvalidInput)
	}
	return trimmed, nil
}

func validatePasswordStrength(password string) error {
	length := len([]rune(password))
	if length < minPasswordLength {
		return fmt.Errorf("%w: a senha deve ter no mínimo %d caracteres", domain.ErrInvalidInput, minPasswordLength)
	}
	if length > maxPasswordLength {
		return fmt.Errorf("%w: a senha deve ter no máximo %d caracteres", domain.ErrInvalidInput, maxPasswordLength)
	}

	var hasLetter, hasDigit bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("%w: a senha deve conter pelo menos uma letra e um número", domain.ErrInvalidInput)
	}
	return nil
}

func buildPersonalWorkspaceSlug(name string) (string, error) {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 32 {
			break
		}
	}

	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "workspace"
	}

	suffixBytes := make([]byte, 4)
	if _, err := rand.Read(suffixBytes); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(suffixBytes)), nil
}

func truncateString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
