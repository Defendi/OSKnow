# Release Notes — OSKnow v1.0.3

**Data de lançamento:** 2026-12-23  
**Versão anterior:** `v1.0.2`  
**Demandas contempladas:** `OSK-57`

---

## Visão Geral da Versão

A versão **v1.0.3** adiciona a exibição dinâmica da versão do OSKnow no rodapé da tela de login do Backoffice (`OSK-57`), facilitando a identificação rápida da versão implantada em cada ambiente diretamente pela interface web.

---

## Melhorias e Novas Funcionalidades

### Exibição Dinâmica da Versão na Tela de Login (`OSK-57`)
- **Injeção de versão em tempo de build:** configuração em `web/vite.config.ts`, `web/vitest.config.ts` e tipagem em `web/src/vite-env.d.ts` para expor a versão definida em `web/package.json` (`1.0.3`) sem duplicação manual de strings na interface.
- **Rodapé da tela de login:** renderização discreta da versão atual do OSKnow no rodapé de `web/src/presentation/login-view.ts`, com estilização responsiva em `web/src/presentation/styles.css`.
- **Testes unitários:** validação automatizada da renderização da versão no rodapé em `web/tests/unit/login-view.test.ts`.

---

## Correções Aplicadas (Bug Fixes)

- Nenhuma correção de bug isolada nesta versão; entrega focada na exibição dinâmica da versão na tela de login (`OSK-57`) mantendo total compatibilidade com a `v1.0.2`.

---

## Segurança e Governança

- **Exposição segura de metadados:** apenas o número de versão semântica da aplicação (`v1.0.3`) é exposto no rodapé do login, sem vazar informações sensíveis de infraestrutura, host, banco de dados ou credenciais.
- **Rastreabilidade de implantação:** alinha a versão exibida na interface ao `web/package.json` e à tag de release publicada no repositório.

---

## Guia de Atualização

Esta versão não exige migrações de banco de dados nem alterações de variáveis de ambiente (`.env`). Basta reconstruir o container do Backoffice (`web-backoffice`).

### 1. Atualizar o código e reconstruir o Backoffice

Em ambiente local (`docker-compose.yml`):

```bash
git pull origin main
docker compose build --pull web-backoffice
docker compose up -d web-backoffice
```

Em produção (`docker-compose.prod.yml`):

```bash
git pull origin main
docker compose -f docker-compose.prod.yml up -d --build web-backoffice
```

### 2. Validar operação pós-atualização

Acesse a tela de login do OSKnow e confirme a exibição da versão **`v1.0.3`** no rodapé.
