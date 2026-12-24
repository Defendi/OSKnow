package domain

import "errors"

var (
	ErrUnauthorized      = errors.New("usuário não autenticado")
	ErrForbidden         = errors.New("acesso negado ao workspace")
	ErrNotFound          = errors.New("recurso não encontrado")
	ErrValidation        = errors.New("dados inválidos")
	ErrConflict          = errors.New("conflito de estado")
	ErrLastAdmin         = errors.New("não é possível remover ou rebaixar o único Administrador do workspace")
	ErrInvalidToken      = errors.New("token de convite inválido")
	ErrInvitationExpired = errors.New("convite expirado")
	ErrPayloadTooLarge      = errors.New("arquivo excede o tamanho máximo permitido")
	ErrUnsupportedMediaType = errors.New("tipo de arquivo não suportado")
	ErrQuotaExceeded        = errors.New("quota do workspace excedida")
	ErrWorkspaceSuspended   = errors.New("workspace suspenso pelo administrador")
	ErrSSRFBlocked          = errors.New("destino bloqueado pela política anti-SSRF")
)
