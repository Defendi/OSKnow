# Design System — OSKnow (*Digital Binder*)

> **Conceito Visual:** *Digital Binder* — estética editorial acolhedora e precisa inspirada em fichários digitais de pesquisa, equilibrando leitura confortável em longas sessões com densidade informacional clara para organização em **Coleções** e **Cadernos**.  
> **Temas Suportados:** **Tema Claro (padrão)** e **Tema Escuro (alternável pelo usuário)**, com persistência da preferência do usuário.  
> **Pacote de Ícones e Logos:** `docs/images/osknow-logo-light.svg`, `docs/images/osknow-logo-dark.svg`, `docs/images/osknow-mark.svg`, `docs/images/osknow-mark-dark.svg` e ícones web/extensão em `docs/images/icons/`.

---

## 1. Tokens de Cor (CSS Custom Properties)

O sistema de temas utiliza variáveis CSS definidas em `:root` (Tema Claro padrão) e sobrescritas via `[data-theme="dark"]`.

### 1.1 Tema Claro (Padrão) e Tema Escuro

| Token CSS | Papel Visual | Tema Claro (`:root`) | Tema Escuro (`[data-theme="dark"]`) |
|---|---|---|---|
| `--bg-canvas` | Fundo principal da aplicação | `#FAF9F6` *(Marfim quente)* | `#141210` *(Carvão quente)* |
| `--bg-sidebar` | Fundo da sidebar e painéis laterais | `#F5F3EE` | `#1C1917` |
| `--bg-surface` | Fundo de cards editoriais e containers | `#FFFFFF` | `#24211D` |
| `--bg-surface-hover` | Estado hover em listas e cartões | `#F0EDE6` | `#2C2823` |
| `--border-subtle` | Bordas de separação, cards e divisores | `#E7E5E4` | `#332F2A` |
| `--text-primary` | Texto principal e títulos | `#1C1917` *(Carvão)* | `#F5F5F4` *(Off-white)* |
| `--text-secondary` | Metadados, legendas e rótulos auxiliares | `#57534E` | `#A8A29E` |
| `--accent-primary` | Ação primária, links ativos e foco | `#0F766E` *(Deep Teal)* | `#14B8A6` *(Teal)* |
| `--accent-primary-hover` | Hover em ações primárias | `#115E59` | `#2DD4BF` |
| `--accent-subtle` | Fundo suave de itens selecionados e badges | `#CCFBF1` | `#134E4A` |

### 1.2 Tokens Semânticos de Estado

| Token CSS | Papel | Tema Claro | Tema Escuro |
|---|---|---|---|
| `--status-success` | Saúde operacional, concluído, sincronizado | `#15803D` | `#4ADE80` |
| `--status-warning` | Alerta de quota (`80%`), processamento pendente | `#B45309` | `#FBBF24` |
| `--status-danger` | Erro, falha de permissão, revogação | `#B91C1C` | `#F87171` |
| `--shadow-card` | Elevação sutil de card editorial | `0 1px 3px rgba(28,25,23,0.06)` | `0 1px 3px rgba(0,0,0,0.35)` |

### 1.3 Persistência e Alternância de Tema

- **Padrão inicial:** Tema Claro (`#FAF9F6`).
- **Alternador:** Controle acessível na barra superior/header do Backoffice e no cabeçalho do `OSKnow Clipper`.
- **Persistência:** A escolha do usuário (`light` | `dark`) é persistida em preferência local do navegador (`localStorage` sob chave `osknow:theme`) e aplicada antes da renderização inicial para evitar *flash* de tema incorreto.

---

## 2. Tipografia

| Uso | Família | Fallback | Características |
|---|---|---|---|
| **Interface & Leitura Editorial** | `Inter` | `system-ui, -apple-system, sans-serif` | Pesos `400`, `500`, `600`, `700`; altura de linha `1.65` no corpo do documento |
| **Código, Versões & Metadados Técnicos** | `JetBrains Mono` | `ui-monospace, SFMono-Regular, monospace` | Pesos `400`, `500`; uso em blocos de código, badges de versão (`v1`, `v2`), prefixos de API Key/Token e hashes |

### Escala Tipográfica Base
- **Título do Documento (`H1`):** `1.875rem` (`30px`), peso `700`, `letter-spacing: -0.02em`.
- **Subtítulos (`H2` / `H3`):** `1.375rem` (`22px`) / `1.125rem` (`18px`), peso `600`.
- **Corpo Editorial:** `1rem` (`16px`), largura máxima da coluna de texto de `72ch` para conforto visual.
- **Metadados / Sidebar:** `0.875rem` (`14px`) e `0.75rem` (`12px`).

---

## 3. Geometria, Espaçamento e Layout de 3 Colunas

### 3.1 Geometria e Superfícies
- **Raio de borda:** `8px` para cards editoriais e containers principais; `6px` para botões, inputs e itens de sidebar; `9999px` para chips de tags e badges de versão.
- **Bordas:** `1px solid var(--border-subtle)` como elemento primário de definição estrutural (menos sombras pesadas, mais precisão editorial).

### 3.2 Layout Principal (3 Colunas Recolhíveis)
Aplicado às telas internas de trabalho (`cadernos.html`, `documento.html`):
1. **Coluna Esquerda — Sidebar de Navegação (`260px`, recolhível):**
   - Seletor de **Workspace** ativo no topo;
   - Árvore de **Coleções** e **Cadernos** representados com cartões compactos e ícones sutis;
   - Atalhos para Importar, Busca e Configurações no rodapé da sidebar.
2. **Coluna Central — Área Editorial (`flex: 1`, centrada):**
   - Barra superior enxuta com breadcrumb (`Workspace / Coleção / Caderno`), atalho de busca rápida (`Ctrl+K`) e alternador de tema Claro/Escuro;
   - Card editorial (`--bg-surface`) com o conteúdo processado do documento ou grade de documentos do Caderno, com tabelas responsivas (`overflow-x: auto` interno ao container, sem quebra horizontal da página).
3. **Coluna Direita — Inspetor Contextual (`300px`, recolhível):**
   - Abas/seções organizadas para **Metadados** (autor, origem, URL/arquivo), **Tags & Categorias**, **Anexos & Arquivo Original**, **Histórico de Versões** (`v1`..`vN` com diff e restauração) e **Documentos Relacionados**.

### 3.3 Busca Rápida (`Ctrl+K`)
- Modal centralizado (*Command Palette*) acionado por `Ctrl+K` (ou `Cmd+K` no macOS) ou clique na barra de busca superior, permitindo saltar rapidamente entre Workspaces, Coleções, Cadernos e resultados instantâneos de documentos.

---

## 4. Componentes Base

- **Cartão de Caderno / Documento:** Superfície `--bg-surface`, borda `--border-subtle`, título, resumo de 2 linhas, chips de tags, badge de origem (`Clipper`, `.enex`, `PDF`, `Word`, `.md`, `Manual`) e badge de versão (`vN`).
- **Botões:** Primário (`--accent-primary`, texto branco), Secundário (borda `--border-subtle`, fundo `--bg-surface`) e Fantasma (transparente para ações de barra/recolhimento).
- **Badges de Versão e Origem:** Tipografia `JetBrains Mono` (`12px`), fundo `--accent-subtle` ou `--bg-sidebar`.
- **Estados Vazios (Empty States):** Ilustração/ícone sutil, título objetivo e ação recomendada (ex.: solicitar acesso ao Administrador ou iniciar primeira captura/importação).
- **Alertas de Quota e Saúde:** Faixas discretas utilizando tokens semânticos (`--status-warning` em `80%`, `--status-danger` em `100%` ou serviço indisponível).

---

## 5. Mapa Completo das Páginas HTML5 do Backoffice

Todas as páginas residem no `web-backoffice` (HTML5 + TypeScript) e comunicam-se exclusivamente com a REST API / Gateway em Go:

| Página | Rota / Arquivo | Responsabilidade Principal |
|---|---|---|
| **Login & SSO** | `login.html` | Formulário de login local (e-mail/senha com feedback genérico em falha) + botão destacado de **SSO Google (OAuth 2.0 / OIDC)** + alternador de tema Claro/Escuro |
| **Navegação em Cadernos** | `cadernos.html` | Layout de 3 colunas recolhíveis (Workspace, Coleções, Cadernos), listagem e filtros de documentos do Caderno selecionado, ações em lote para editores e busca rápida `Ctrl+K` |
| **Leitor de Documento** | `documento.html` | Card editorial central com conteúdo processado, inspetor direito (metadados, tags, anexos, download do original, relacionados) e modal/aba de histórico de versões (`diff` + restauração `vN+1`) |
| **Importação de Acervos** | `importar.html` | Seleção de Workspace/Coleção/Caderno de destino, área de upload individual e em lote (`.enex`, `.pdf`, `.docx`/`.doc`, `.md`, `.txt`, `.html`) e tabela de progresso por item (`pendente`, `processando`, `concluído`, `erro`) com reprocessamento |
| **Busca Avançada** | `busca.html` | Pesquisa global/contextual com alternância de modo (`Textual`, `Metadados`, `Semântica`, `Híbrida`), filtros combináveis (Coleção, Caderno, Tag, Categoria, Origem, Datas) e lista de resultados com snippets destacados |
| **Configurações & Governança** | `configuracoes.html` | Abas para gestão de Workspaces/Membros/Permissões, **API Keys** (REST), **Tokens MCP** granulares, **Quotas** (barra de consumo com alerta em 80%), **Trilha de Auditoria** e **Saúde dos Microsserviços** |

---

## 6. Diretrizes Visuais do `OSKnow Clipper`

O `OSKnow Clipper` (WebExtension Manifest V3 para Chrome e Firefox) adota os mesmos tokens de cor, tipografia (`Inter` + `JetBrains Mono`) e alternador de tema Claro/Escuro (*Digital Binder*) adaptados ao formato compacto de popup/painel lateral (`~400px` de largura):
- **Cabeçalho:** Logotipo compacto, indicador de conexão (online/offline IndexedDB), alternador de tema Claro/Escuro e botão de configurações.
- **Seleção de Modo de Captura:** Abas compactas para `Página Completa`, `Artigo`, `Trecho`, `Elemento`, `Imagem` e `Tabela`.
- **Card de Preview Editável:** Campo de título, editor limpo do conteúdo capturado, anotações pessoais, seletor de `Workspace → Coleção → Caderno` (somente Cadernos com permissão de edição) e campo de tags/categorias.
- **Barra de Ações Inferior:** Botão secundário `Exportar .md` (download local imediato) e botão primário `Salvar no OSKnow` (ou `Salvar no Cache Local` quando offline).

---

## 7. Estrutura de Menus, Navegação e Referências de Desenho

### 7.1 Menus e Navegação do Backoffice HTML5
- **Menu Lateral Esquerdo (`Sidebar`, `260px`):**
  - Topo: Marca oficial (`osknow-mark.svg` / `osknow-mark-dark.svg` + `OSKnow`), Seletor de **Workspace** (`Gotryx Lab`) e campo de busca rápida em cadernos e notas (`Ctrl+K`).
  - Seção **`CADERNOS`** (+ ação `+ Novo Caderno`): cards com ícones coloridos por caderno (`Teal`, `Terracota`, `Slate`), destacando o caderno ativo (`#E8F3F1` no Claro; borda `#14B8A6` no Escuro).
  - Seção **`TAGS`** / **`NOTAS`**: acesso rápido a tags (`#arquitetura`, `#busca`, `#local-first`) e lista de notas do caderno selecionado.
  - Rodapé da Sidebar: Avatar do usuário + Workspace e atalho direto para **Configurações** (`configuracoes.html`).
- **Barra Superior (`Topbar`, `56px–58px`):**
  - Breadcrumb contextual (`Workspace / Cadernos / Nome do Caderno`), busca global `Ctrl+K`, indicador de estado (`Salvo na nuvem`), atalhos de **Importar Lote** (`importar.html`) / **Busca Híbrida** (`busca.html`), **Alternador de Tema (`Claro | Escuro`)** e menu de usuário.
- **Inspetor Direito (`300px–320px`, recolhível):**
  - Seções **`INFORMAÇÕES` / `Documento`** (com pill de versão `vN`, criado em, atualizado, autor, contagem de palavras), **`ANEXOS`** (`+` e download do arquivo original) e **`NOTAS RELACIONADAS`**.

### 7.2 Referências Visuais, Mockups e Ícones Oficiais
- **Protótipo no Penpot (`Page 1`):** 11 boards desenhados com os ícones vetoriais oficiais:
  - *Tema Claro (7 boards):* `01. Login & SSO Google (Claro)`, `02. Cadernos & Colecoes (Claro)`, `03. Leitor de Documento (Claro - Fiel ao Mockup)`, `04. Importacao em Lote (Claro)`, `05. Busca Hibrida (Claro)`, `06. Configuracoes, API Keys & Tokens MCP (Claro)`, `07. OSKnow Clipper Popup (Claro)`.
  - *Tema Escuro (4 boards):* `01b. Login & SSO Google (Escuro)`, `03b. Leitor de Documento (Escuro - Fiel ao Mockup)`, `06b. Configuracoes, API Keys & Tokens MCP (Escuro)`, `07b. OSKnow Clipper Popup (Escuro)`.
- **Mockups de Referência:** `docs/images/mockup/mockup_3_digital_binder_1797527316921.jpg` (Tema Claro) e `docs/images/mockup/mockup_3_digital_binder_dark_1797527489233.jpg` (Tema Escuro).
- **Logos, Marcas e Ícones (`docs/images/`):**
  - Logos completos: `docs/images/osknow-logo-light.svg` (`.png`) e `docs/images/osknow-logo-dark.svg` (`.png`).
  - Marcas/símbolos: `docs/images/osknow-mark.svg` (`.png`) e `docs/images/osknow-mark-dark.svg` (`.png`).
  - Favicons e ícones de extensão (`OSKnow Clipper`): `docs/images/icons/favicon.svg`, `favicon.ico`, `apple-touch-icon.png` e `icon-16.png` a `icon-512.png`.
