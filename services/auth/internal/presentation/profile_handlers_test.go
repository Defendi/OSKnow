package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
	"github.com/osknow/osknow/services/shared/health"
)

type stubProfileRepo struct {
	users                  map[string]*domain.User
	revokedUserID          string
	revokedExceptTokenHash string
	revokeUserCalls        int
}

func (r *stubProfileRepo) CreateUserWithPersonalWorkspace(_ context.Context, _ domain.CreateUserWithWorkspaceParams) (*domain.User, *domain.Workspace, error) {
	return nil, nil, nil
}
func (r *stubProfileRepo) GetUserByEmail(_ context.Context, _ string) (*domain.User, error) {
	return nil, nil
}
func (r *stubProfileRepo) EnsurePersonalWorkspace(_ context.Context, _, _, _ string) (*domain.Workspace, error) {
	return nil, nil
}
func (r *stubProfileRepo) RecordFailedLogin(_ context.Context, _ string, _ int, _ time.Time, _ *time.Time) error {
	return nil
}
func (r *stubProfileRepo) ResetLoginFailures(_ context.Context, _ string) error { return nil }
func (r *stubProfileRepo) CreateSession(_ context.Context, _ domain.CreateSessionParams) (*domain.Session, error) {
	return nil, nil
}
func (r *stubProfileRepo) GetSessionByTokenHash(_ context.Context, _ string, _ time.Time) (*domain.SessionInfo, error) {
	return nil, nil
}
func (r *stubProfileRepo) RevokeSessionByTokenHash(_ context.Context, _ string, _ time.Time) error {
	return nil
}
func (r *stubProfileRepo) RevokeUserSessions(_ context.Context, userID, exceptTokenHash string, _ time.Time) error {
	r.revokeUserCalls++
	r.revokedUserID = userID
	r.revokedExceptTokenHash = exceptTokenHash
	return nil
}
func (r *stubProfileRepo) FindOrCreateUserByOAuth(_ context.Context, _ domain.OAuthIdentityParams) (*domain.User, *domain.Workspace, error) {
	return nil, nil, nil
}
func (r *stubProfileRepo) UpsertLLDAPUser(_ context.Context, _ domain.LLDAPIdentityParams) (*domain.User, *domain.Workspace, error) {
	return nil, nil, nil
}
func (r *stubProfileRepo) UpdateLastLoginAt(_ context.Context, _ string, _ time.Time) error {
	return nil
}

func (r *stubProfileRepo) GetUserByID(_ context.Context, userID string) (*domain.User, error) {
	u, ok := r.users[userID]
	if !ok {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (r *stubProfileRepo) UpdateUserProfile(_ context.Context, params domain.UpdateUserProfileParams) (*domain.User, error) {
	u, ok := r.users[params.UserID]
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

func (r *stubProfileRepo) UpdateUserAvatar(_ context.Context, userID, avatarURL string) error {
	u, ok := r.users[userID]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.AvatarURL = avatarURL
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *stubProfileRepo) UpdateUserPassword(_ context.Context, userID, passwordHash string) error {
	u, ok := r.users[userID]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func newTestProfileRouter(t *testing.T, repo *stubProfileRepo) (http.Handler, *infrastructure.Argon2idPasswordHasher) {
	t.Helper()
	hasher := infrastructure.NewArgon2idPasswordHasher()
	tokens := infrastructure.NewSecureTokenGenerator()
	svc := application.NewAuthService(repo, hasher, tokens)
	ph := NewProfileHandler(svc, nil)
	ah := NewAuthHandler(svc, false, nil).WithProfileHandler(ph)
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	}, ah)
	return router, hasher
}

func TestProfile_GetAndPatch_SuccessAndValidations(t *testing.T) {
	repo := &stubProfileRepo{
		users: map[string]*domain.User{
			"user-1": {
				ID:           "user-1",
				Email:        "maria@gotryx.local",
				Name:         "Maria Silva",
				AuthProvider: "lldap",
				PlatformRole: "admin",
				IsActive:     true,
			},
		},
	}
	router, _ := newTestProfileRouter(t, repo)

	// GET /api/v1/me sem X-User-ID retorna 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem X-User-ID, obtido %d", recUnauth.Code)
	}

	// GET /api/v1/me com X-User-ID retorna perfil completo
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqGet.Header.Set("X-User-ID", "user-1")
	recGet := httptest.NewRecorder()
	router.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK em GET /api/v1/me, obtido %d: %s", recGet.Code, recGet.Body.String())
	}
	var getResp struct {
		User domain.UserProfile `json:"user"`
	}
	if err := json.Unmarshal(recGet.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if getResp.User.CanChangePassword {
		t.Error("conta lldap deve retornar can_change_password=false")
	}
	if getResp.User.PlatformRole != "admin" {
		t.Errorf("platform_role esperado admin, obtido %s", getResp.User.PlatformRole)
	}

	// PATCH /api/v1/me válido
	patchBody := `{"name":"Maria Atualizada","contact_email":"contato@gotryx.com.br","job_title":"Arquiteta","bio":"Bio curta","avatar_url":"https://cdn.gotryx.com.br/avatar.png"}`
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(patchBody))
	reqPatch.Header.Set("X-User-ID", "user-1")
	reqPatch.Header.Set("Content-Type", "application/json")
	recPatch := httptest.NewRecorder()
	router.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK em PATCH /api/v1/me, obtido %d: %s", recPatch.Code, recPatch.Body.String())
	}
	var patchResp struct {
		User domain.UserProfile `json:"user"`
	}
	if err := json.Unmarshal(recPatch.Body.Bytes(), &patchResp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if patchResp.User.Name != "Maria Atualizada" || patchResp.User.JobTitle != "Arquiteta" {
		t.Errorf("dados não atualizados: %+v", patchResp.User)
	}

	// PATCH com bio > 300 chars retorna 400
	longBio := strings.Repeat("a", 301)
	reqBio := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"name":"Maria","bio":"`+longBio+`"}`))
	reqBio.Header.Set("X-User-ID", "user-1")
	recBio := httptest.NewRecorder()
	router.ServeHTTP(recBio, reqBio)
	if recBio.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 para bio > 300, obtido %d", recBio.Code)
	}

	// PATCH com esquema javascript: em avatar_url retorna 400
	reqXSS := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"name":"Maria","avatar_url":"javascript:alert(1)"}`))
	reqXSS.Header.Set("X-User-ID", "user-1")
	recXSS := httptest.NewRecorder()
	router.ServeHTTP(recXSS, reqXSS)
	if recXSS.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 para avatar_url javascript:, obtido %d", recXSS.Code)
	}

	// PATCH com contact_email inválido retorna 400
	reqBadEmail := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"name":"Maria","contact_email":"invalido"}`))
	reqBadEmail.Header.Set("X-User-ID", "user-1")
	recBadEmail := httptest.NewRecorder()
	router.ServeHTTP(recBadEmail, reqBadEmail)
	if recBadEmail.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 para contact_email inválido, obtido %d", recBadEmail.Code)
	}
}

func TestProfile_ChangePassword_LocalAndSSO(t *testing.T) {
	hasher := infrastructure.NewArgon2idPasswordHasher()
	initialHash, err := hasher.Hash("SenhaAtual123")
	if err != nil {
		t.Fatalf("erro ao gerar hash: %v", err)
	}

	repo := &stubProfileRepo{
		users: map[string]*domain.User{
			"local-1": {
				ID:           "local-1",
				Email:        "local@osknow.local",
				Name:         "Usuario Local",
				AuthProvider: "local",
				PlatformRole: "user",
				PasswordHash: initialHash,
				IsActive:     true,
			},
			"sso-1": {
				ID:           "sso-1",
				Email:        "sso@osknow.local",
				Name:         "Usuario LLDAP",
				AuthProvider: "lldap",
				PlatformRole: "user",
				IsActive:     true,
			},
		},
	}
	router, _ := newTestProfileRouter(t, repo)

	// Conta LLDAP recebe 403 Forbidden
	reqSSO := httptest.NewRequest(http.MethodPost, "/api/v1/me/password", strings.NewReader(`{"current_password":"a","new_password":"NovaSenha123"}`))
	reqSSO.Header.Set("X-User-ID", "sso-1")
	recSSO := httptest.NewRecorder()
	router.ServeHTTP(recSSO, reqSSO)
	if recSSO.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para conta LLDAP, obtido %d: %s", recSSO.Code, recSSO.Body.String())
	}

	// Conta local com senha atual incorreta recebe 401
	reqWrong := httptest.NewRequest(http.MethodPost, "/api/v1/me/password", strings.NewReader(`{"current_password":"Errada123","new_password":"NovaSenha123"}`))
	reqWrong.Header.Set("X-User-ID", "local-1")
	recWrong := httptest.NewRecorder()
	router.ServeHTTP(recWrong, reqWrong)
	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 para senha atual incorreta, obtido %d", recWrong.Code)
	}

	// Conta local com senha atual correta atualiza hash com sucesso e revoga demais sessões preservando o cookie atual
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/me/password", strings.NewReader(`{"current_password":"SenhaAtual123","new_password":"NovaSenha456"}`))
	reqOK.Header.Set("X-User-ID", "local-1")
	reqOK.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "current-session-token"})
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK ao alterar senha local, obtido %d: %s", recOK.Code, recOK.Body.String())
	}

	ok, err := hasher.Verify("NovaSenha456", repo.users["local-1"].PasswordHash)
	if err != nil || !ok {
		t.Fatalf("nova senha deveria validar contra hash atualizado (ok=%v, err=%v)", ok, err)
	}
	if repo.revokeUserCalls != 1 || repo.revokedUserID != "local-1" || repo.revokedExceptTokenHash == "" {
		t.Fatalf("esperava revogação das demais sessões do usuário preservando sessão atual: calls=%d user=%q exceptHash=%q",
			repo.revokeUserCalls, repo.revokedUserID, repo.revokedExceptTokenHash)
	}
}

func TestProfile_UploadAvatar_PNGAndRejectsInvalidMIMEAndOversize(t *testing.T) {
	repo := &stubProfileRepo{
		users: map[string]*domain.User{
			"user-1": {
				ID:           "user-1",
				Email:        "avatar@osknow.local",
				Name:         "Avatar User",
				AuthProvider: "local",
				PlatformRole: "user",
				IsActive:     true,
			},
		},
	}
	router, _ := newTestProfileRouter(t, repo)

	buildMultipart := func(filename string, content []byte) (*bytes.Buffer, string) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		part, err := writer.CreateFormFile("avatar", filename)
		if err != nil {
			t.Fatalf("erro ao criar form file: %v", err)
		}
		if _, err := io.Copy(part, bytes.NewReader(content)); err != nil {
			t.Fatalf("erro ao copiar bytes: %v", err)
		}
		_ = writer.Close()
		return &buf, writer.FormDataContentType()
	}

	// PNG válido (magic bytes)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	buf, ct := buildMultipart("foto.png", pngBytes)
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/me/avatar", buf)
	reqOK.Header.Set("X-User-ID", "user-1")
	reqOK.Header.Set("Content-Type", ct)
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK para upload PNG, obtido %d: %s", recOK.Code, recOK.Body.String())
	}
	if !strings.HasPrefix(repo.users["user-1"].AvatarURL, "data:image/png;base64,") {
		t.Errorf("avatar_url inesperado: %s", repo.users["user-1"].AvatarURL)
	}

	// SVG malicioso rejeitado com 400
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	bufSVG, ctSVG := buildMultipart("xss.svg", svgBytes)
	reqSVG := httptest.NewRequest(http.MethodPost, "/api/v1/me/avatar", bufSVG)
	reqSVG.Header.Set("X-User-ID", "user-1")
	reqSVG.Header.Set("Content-Type", ctSVG)
	recSVG := httptest.NewRecorder()
	router.ServeHTTP(recSVG, reqSVG)
	if recSVG.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 para arquivo SVG, obtido %d", recSVG.Code)
	}

	// Arquivo > 2 MiB rejeitado com 400
	oversize := make([]byte, (2*1024*1024)+10)
	copy(oversize, pngBytes)
	bufBig, ctBig := buildMultipart("big.png", oversize)
	reqBig := httptest.NewRequest(http.MethodPost, "/api/v1/me/avatar", bufBig)
	reqBig.Header.Set("X-User-ID", "user-1")
	reqBig.Header.Set("Content-Type", ctBig)
	recBig := httptest.NewRecorder()
	router.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 para avatar > 2 MiB, obtido %d", recBig.Code)
	}
}
