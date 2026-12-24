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
	// ErrAccountInactive indica conta desativada pelo administrador da plataforma.
	ErrAccountInactive = errors.New("conta desativada pelo administrador")
	// ErrLLDAPUnavailable indica falha de comunicação ou timeout com o diretório LLDAP.
	ErrLLDAPUnavailable = errors.New("diretório LLDAP temporariamente indisponível")
	// ErrLLDAPDisabled indica que a autenticação LLDAP está desabilitada na instância.
	ErrLLDAPDisabled = errors.New("autenticação LLDAP não habilitada")
	// ErrLocalAuthDisabled indica que o login local está desabilitado na instância.
	ErrLocalAuthDisabled = errors.New("autenticação local desabilitada")
	// ErrLocalRegistrationDisabled indica que o auto-cadastro local está desabilitado na instância.
	ErrLocalRegistrationDisabled = errors.New("cadastro local desabilitado")
	// ErrGoogleAuthDisabled indica que a autenticação Google está desabilitada na instância.
	ErrGoogleAuthDisabled = errors.New("autenticação Google desabilitada")
	// ErrUserNotFound indica que o usuário solicitado não foi encontrado.
	ErrUserNotFound = errors.New("usuário não encontrado")
	// ErrPasswordManagedBySSO indica tentativa de alterar senha em conta autenticada por provedor SSO.
	ErrPasswordManagedBySSO = errors.New("senha gerenciada pelo provedor de identidade SSO")
)

// RateLimitError representa bloqueio temporário por excesso de tentativas de login.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("muitas tentativas de login; tente novamente em %d segundos", int(e.RetryAfter.Seconds()))
}
