# Spec Delta

## Purpose

Assegurar conformidade open source sob Licença MIT, postura de segurança endurecida, escalabilidade horizontal validada e pacote de release reproduzível.

## ADDED Requirements

### Requirement: Conformidade MIT e documentação pública de self-hosting
The repository MUST maintain consistent MIT licensing across all modules and dependencies, providing `LICENSE`, `README` (self-hosting quickstart), `CONTRIBUTING.md`, `SECURITY.md`, and `CHANGELOG.md`.

#### Scenario: Auditoria de licenças antes do release
- **WHEN** a verificação automatizada de licenças analisa dependências de Go, Python e TypeScript
- **THEN** nenhuma dependência incompatível com a Licença MIT permanece no pacote de release

### Requirement: Validação de segurança, carga e empacotamento reproduzível
The system SHALL pass security hardening checks with zero open critical/high vulnerabilities and reproducible horizontal load tests, producing versioned Docker images and Chrome/Firefox Clipper packages.

#### Scenario: Escalabilidade horizontal idempotente de workers
- **WHEN** múltiplas réplicas de workers Python consomem simultaneamente a fila de ingestão sob carga
- **THEN** nenhum documento ou versão é duplicado por concorrência
