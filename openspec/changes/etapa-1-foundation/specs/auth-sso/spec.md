# Spec Delta

## Purpose

Fornecer autenticação local e SSO Google (OAuth 2.0 / OIDC) com gerenciamento seguro de sessões por cookies HttpOnly para proteger as áreas internas do OSKnow.

## ADDED Requirements

### Requirement: Autenticação local e proteção contra força bruta
The system SHALL authenticate users via email and password, returning a generic error on invalid credentials and applying progressive throttling after 5 consecutive failures within 15 minutes.

#### Scenario: Login local bem-sucedido
- **WHEN** o usuário envia credenciais válidas na tela de login
- **THEN** o sistema emite cookie de sessão `HttpOnly`, `Secure` e `SameSite=Lax` e redireciona para o Backoffice

#### Scenario: Falha de login e throttling progressivo
- **WHEN** o usuário erra a senha 5 vezes consecutivas em 15 minutos
- **THEN** o sistema retorna erro genérico sem revelar existência do e-mail e aplica bloqueio temporário progressivo

### Requirement: Autenticação via SSO Google (OAuth 2.0 / OIDC)
The system SHALL support authentication via Google OAuth 2.0 / OIDC, requiring a verified email to create or link an account automatically on first access.

#### Scenario: Primeiro acesso via SSO Google com e-mail verificado
- **WHEN** o usuário conclui o consentimento OAuth Google com `email_verified = true`
- **THEN** o sistema cria a conta (ou vincula à existente com o mesmo e-mail), cria o Workspace pessoal padrão e inicia a sessão

#### Scenario: Conta Google sem e-mail verificado ou consentimento cancelado
- **WHEN** o retorno OAuth não possui e-mail verificado ou o usuário cancela o consentimento
- **THEN** o sistema nega o acesso, exibe erro claro na tela de login e não cria conta parcial

### Requirement: Proteção de rotas e encerramento de sessão
The system MUST require a valid session cookie on all internal routes and SHALL invalidate the session immediately upon logout.

#### Scenario: Acesso sem sessão e retorno após login
- **WHEN** um usuário não autenticado acessa uma rota interna protegida
- **THEN** o sistema redireciona para a tela de login preservando a URL de destino para retorno após autenticação

#### Scenario: Logout invalida sessão ativa
- **WHEN** o usuário aciona o encerramento de sessão (logout)
- **THEN** o sistema invalida a sessão no servidor, limpa o cookie e bloqueia acessos subsequentes
