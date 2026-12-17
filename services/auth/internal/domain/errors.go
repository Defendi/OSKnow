package domain

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrInvalidInput indica dados de entrada inválidos ou malformados.
	ErrInvalidInput = errors.New("dados de entrada inválidos")
	// ErrEmailAlreadyExists indica tentativa de cadastro com e-mail já registrado.
	ErrEmailAlreadyExists = errors.New("e-mail já cadastrado")
	// ErrInvalidCredentials indica falha de autenticação sem revelar detalhes.
	ErrInvalidCredentials = errors.New("credenciais inválidas")
	// ErrUnauthorized indica ausência ou invalidade de sessão ativa.
	ErrUnauthorized = errors.New("não autorizado")
	// ErrEmailNotVerified indica conta OAuth sem e-mail verificado.
	ErrEmailNotVerified = errors.New("e-mail não verificado pelo provedor")
	// ErrOAuthCancelled indica cancelamento ou negação de consentimento OAuth.
	ErrOAuthCancelled = errors.New("autenticação OAuth cancelada")
	// ErrOAuthStateInvalid indica state OAuth ausente, expirado ou adulterado.
	ErrOAuthStateInvalid = errors.New("estado OAuth inválido")
	// ErrOAuthExchangeFailed indica falha na comunicação com o provedor OAuth/OIDC.
	ErrOAuthExchangeFailed = errors.New("falha na comunicação com o provedor OAuth")
)

// RateLimitError representa bloqueio temporário por excesso de tentativas de login.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("muitas tentativas de login; tente novamente em %d segundos", int(e.RetryAfter.Seconds()))
}
