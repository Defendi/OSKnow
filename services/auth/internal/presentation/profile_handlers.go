package presentation

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

const (
	maxAvatarFileBytes      = 2 * 1024 * 1024 // 2 MiB
	maxAvatarMultipartBytes = maxAvatarFileBytes + (64 << 10)
	maxProfileJSONBytes     = 3 * 1024 * 1024 // permite data URI base64 de avatar até 2 MiB
)

// ProfileUseCases define os casos de uso de perfil pessoal do usuário autenticado.
type ProfileUseCases interface {
	GetProfile(ctx context.Context, userID string) (*domain.UserProfile, error)
	UpdateProfile(ctx context.Context, input application.UpdateProfileInput) (*domain.UserProfile, error)
	UpdateAvatar(ctx context.Context, userID, avatarURL string) (string, error)
	ChangePassword(ctx context.Context, input application.ChangePasswordInput) error
}

// ProfileHandler expõe os endpoints HTTP /api/v1/me* para o usuário autenticado.
type ProfileHandler struct {
	service  ProfileUseCases
	logger   *slog.Logger
	auditPub audit.Publisher
}

// NewProfileHandler instancia o handler HTTP de perfil do usuário.
func NewProfileHandler(service ProfileUseCases, logger *slog.Logger) *ProfileHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &ProfileHandler{
		service:  service,
		logger:   logger,
		auditPub: audit.NoopPublisher{},
	}
}

// WithAuditPublisher configura o publicador assíncrono de eventos de auditoria.
func (h *ProfileHandler) WithAuditPublisher(pub audit.Publisher) *ProfileHandler {
	if pub != nil {
		h.auditPub = pub
	}
	return h
}

type updateProfileRequest struct {
	Name         string  `json:"name"`
	AvatarURL    *string `json:"avatar_url"`
	ContactEmail string  `json:"contact_email"`
	JobTitle     string  `json:"job_title"`
	Bio          string  `json:"bio"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type updateAvatarJSONRequest struct {
	AvatarURL string `json:"avatar_url"`
}

// GetMe processa GET /api/v1/me retornando o perfil completo do usuário autenticado.
func (h *ProfileHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "contexto de usuário ausente")
		return
	}

	profile, err := h.service.GetProfile(r.Context(), userID)
	if err != nil {
		h.handleProfileError(w, err, "get_profile")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"user": profile})
}

// UpdateMe processa PATCH /api/v1/me atualizando nome, avatar_url, contact_email, job_title e bio.
func (h *ProfileHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "contexto de usuário ausente")
		return
	}

	var req updateProfileRequest
	if err := decodeJSONBodyWithLimit(w, r, &req, maxProfileJSONBytes); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	profile, err := h.service.UpdateProfile(r.Context(), application.UpdateProfileInput{
		UserID:       userID,
		Name:         req.Name,
		AvatarURL:    req.AvatarURL,
		ContactEmail: req.ContactEmail,
		JobTitle:     req.JobTitle,
		Bio:          req.Bio,
	})
	if err != nil {
		h.handleProfileError(w, err, "update_profile")
		return
	}

	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   strings.TrimSpace(r.Header.Get("X-Tenant-ID")),
		ActorType:     audit.ActorHuman,
		ActorID:       userID,
		ResourceType:  "user_profile",
		ResourceID:    userID,
		Action:        "profile.update",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})

	writeJSON(w, http.StatusOK, map[string]any{"user": profile})
}

// UploadAvatar processa POST /api/v1/me/avatar via multipart/form-data (PNG/JPEG/WebP <= 2 MiB) ou URL segura.
func (h *ProfileHandler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "contexto de usuário ausente")
		return
	}

	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	var avatarValue string

	if strings.HasPrefix(contentType, "application/json") {
		var req updateAvatarJSONRequest
		if err := decodeJSONBodyWithLimit(w, r, &req, maxProfileJSONBytes); err != nil {
			writeError(w, http.StatusBadRequest, "payload JSON inválido")
			return
		}
		avatarValue = req.AvatarURL
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, maxAvatarMultipartBytes)
		if err := r.ParseMultipartForm(maxAvatarFileBytes); err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeError(w, http.StatusBadRequest, "imagem de avatar excede o limite máximo de 2 MB")
				return
			}
			writeError(w, http.StatusBadRequest, "formulário multipart inválido para upload de avatar")
			return
		}

		file, _, err := r.FormFile("avatar")
		if err != nil {
			writeError(w, http.StatusBadRequest, "campo 'avatar' é obrigatório")
			return
		}
		defer func() { _ = file.Close() }()

		data, err := io.ReadAll(io.LimitReader(file, maxAvatarFileBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "falha ao ler arquivo de avatar")
			return
		}
		if len(data) == 0 {
			writeError(w, http.StatusBadRequest, "arquivo de avatar vazio")
			return
		}
		if len(data) > maxAvatarFileBytes {
			writeError(w, http.StatusBadRequest, "imagem de avatar excede o limite máximo de 2 MB")
			return
		}

		detectedMIME := detectAllowedAvatarMIME(data)
		if detectedMIME == "" {
			writeError(w, http.StatusBadRequest, "formato de imagem não permitido; envie PNG, JPEG ou WebP")
			return
		}

		avatarValue = fmt.Sprintf("data:%s;base64,%s", detectedMIME, base64.StdEncoding.EncodeToString(data))
	}

	savedURL, err := h.service.UpdateAvatar(r.Context(), userID, avatarValue)
	if err != nil {
		h.handleProfileError(w, err, "upload_avatar")
		return
	}

	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   strings.TrimSpace(r.Header.Get("X-Tenant-ID")),
		ActorType:     audit.ActorHuman,
		ActorID:       userID,
		ResourceType:  "user_profile",
		ResourceID:    userID,
		Action:        "profile.avatar_update",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})

	writeJSON(w, http.StatusOK, map[string]string{"avatar_url": savedURL})
}

// ChangePassword processa POST /api/v1/me/password para contas locais (bloqueia SSO com 403).
func (h *ProfileHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "contexto de usuário ausente")
		return
	}

	var req changePasswordRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	err := h.service.ChangePassword(r.Context(), application.ChangePasswordInput{
		UserID:              userID,
		CurrentPassword:     req.CurrentPassword,
		NewPassword:         req.NewPassword,
		CurrentSessionToken: readSessionCookie(r),
	})
	if err != nil {
		h.handleProfileError(w, err, "change_password")
		return
	}

	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   strings.TrimSpace(r.Header.Get("X-Tenant-ID")),
		ActorType:     audit.ActorHuman,
		ActorID:       userID,
		ResourceType:  "user_profile",
		ResourceID:    userID,
		Action:        "profile.password_change",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})

	writeJSON(w, http.StatusOK, map[string]string{"status": "password_updated"})
}

func (h *ProfileHandler) handleProfileError(w http.ResponseWriter, err error, operation string) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "não autorizado")
	case errors.Is(err, domain.ErrPasswordManagedBySSO):
		writeError(w, http.StatusForbidden, "senha gerenciada pelo provedor de identidade SSO")
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "senha atual incorreta")
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "usuário não encontrado")
	default:
		h.logger.Error("profile_internal_error", "operation", operation, "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno ao processar perfil")
	}
}

func detectAllowedAvatarMIME(data []byte) string {
	sniffLen := len(data)
	if sniffLen > 512 {
		sniffLen = 512
	}
	mime := http.DetectContentType(data[:sniffLen])
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
		return mime
	default:
		return ""
	}
}
