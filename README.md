# OpenHarness

**O agente de código no seu PC. Um `.exe`. Os modelos que você já paga.**

<p align="center">
  <img src="frontend/dist/logo.png" width="112" alt="OpenHarness" />
</p>

OpenHarness é o [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness) em app Windows: sidecar Node local, UI oficial, sessões e chaves no seu disco. Sem nuvem no meio. O loop fala direto com o provedor (Cursor no transporte nativo Connect, não Cloud Agent). Base upstream: `dsh-v0.2.3-alpha.3`.

[Download](https://github.com/JohnPitter/openharness/releases/latest) · [Releases](https://github.com/JohnPitter/openharness/releases) · [Notas para agentes](AGENTS.md)

## Começar

1. Abra a [release mais recente](https://github.com/JohnPitter/openharness/releases/latest) e baixe `openharness.exe`.
2. Instale o [Node.js](https://nodejs.org/en/download) **24.22.3 ou mais novo da linha 24 (LTS), ou 26.13.1+**, x64. O OpenHarness não traz Node próprio: roda o harness no Node do seu PC.
3. Execute. Se faltar algo obrigatório, a primeira tela lista o que instalar (com a versão achada e a exigida) e o botão **Verificar novamente** confere de novo sem fechar o app. Na primeira abertura de cada versão o runtime vai para `%LOCALAPPDATA%\openharness\runtime`.
4. Em **Settings → Modelos**, ligue um card (Kimi, Claude Code, Codex, GLM, OpenCode, Cursor ou DeepSeek) e crie uma sessão.

Windows 10/11 x64. [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) já vem no Windows recente. [Git](https://git-scm.com/downloads/win) é opcional (resumo de alterações do workspace e plugins vindos de repositório Git).

O app consulta as GitHub Releases públicas. Quando há uma tag mais nova, a titlebar mostra **vX.Y.Z disponível → Atualizar**. O exe é trocado e o app reabre.

## O que faz

| | |
| --- | --- |
| **No seu PC** | Sidecar local. Sessões e chaves em `%LOCALAPPDATA%\openharness\dsh-home`. |
| **Os planos que você já tem** | Kimi for Code, Claude Code, Codex, GLM Coding Plan, OpenCode Zen, Cursor, DeepSeek. Sign in no card ou cola o token. |
| **Workflow** | O planejador só pensa e delega. O trabalhador pesquisa e edita, no modelo do chip da direita; trocar o preset compacta antes do próximo prompt. |
| **Marcos** | O modelo que fecha o trabalho grava um marco; o trilho à esquerda empilha ticks do topo e rola quando a lista passa da coluna. Clique abre o preview; clique fora volta ao padrão. |
| **Editar mensagem** | A última mensagem do usuário é revisada na mesma sessão, sem fork. |
| **Linha de status** | Hover na linha do composer abre um popover com contexto, cota do plano e estatísticas da sessão; a cota principal aparece ao lado do percentual. |
| **Arquivar espaço de trabalho** | No menu do workspace: arquiva todas as sessões dele; "Arquivados" desarquiva e devolve só as sessões que o arquivamento moveu. |
| **Limites e Status** | Settings → Limites: cotas dos planos. Settings → Status: histórico local por dia, tokens e modelos mais usados. |
| **Busca na web** | DuckDuckGo por padrão, sem chave extra. A busca nativa DeepSeek fica desligada (ela cobra saldo DeepSeek mesmo se o chat for outro). |
| **Remote** | Opt-in na sidebar. Túnel HTTPS + QR; o celular usa o harness completo enquanto o PC está ligado. |
| **J-Space** | Protocolo de construção nos modos Standard e Code, e no trabalhador Workflow. O planejador Workflow não carrega a skill. |

## Provedores

Um card por família na lista padrão (Settings → Modelos):

| UI | Rota | Chave | Uso |
| --- | --- | --- | --- |
| Kimi for Code | `kimi-for-coding` | `KIMI_API_KEY` | API Kimi for Coding |
| DeepSeek | `deepseek-official` | `DEEPSEEK_API_KEY` | API DeepSeek |
| Claude Code | `claude-code` | `CLAUDE_CODE_OAUTH_TOKEN` | Plano Pro/Max (Sign in ou `claude setup-token`) |
| Codex | `openai-codex` | `CODEX_ACCESS_TOKEN` | Plano ChatGPT Codex (JWT) |
| GLM Coding Plan | `zai` | `ZAI_API_KEY` | Coding Plan Z.AI |
| Cursor | `cursor` | `CURSOR_ACCESS_TOKEN` | Plano Cursor (Sign in ou JWT; transporte Connect nativo) |
| OpenCode | `opencode` | `OPENCODE_API_KEY` | [Zen](https://opencode.ai/docs/zen) (`https://opencode.ai/zen/v1`) |

Console Anthropic e OpenAI Platform entram em **Adicionar provedor**. A chave OpenCode sai de [opencode.ai/auth](https://opencode.ai/auth).

## Como encaixa

- O **shell** (Wails v2) é a janela: titlebar, auto-update, Remote.
- O **sidecar** é o harness: árvore de plugins extraída no disco (o loader Cordis precisa de arquivos reais, não de um FS virtual), rodando no Node.js instalado no PC.
- A **UI** é a web oficial do harness, em iframe full-bleed.

Não é um gateway multi-canal nem um bot de WhatsApp. É o loop de coding agent, no desktop, com o modelo que você escolher.

## Remote

Opt-in. O exe publica um HTTPS público a partir de `127.0.0.1` (túnel Cloudflare). Quem tiver o link vivo tem o mesmo poder que o desktop: todas as sessões, ferramentas, o workspace. Use só em rede em que você confia. A primeira vez baixa `cloudflared` para `%LOCALAPPDATA%\openharness\cloudflared`.

## Desenvolvimento

```powershell
wails generate module
Copy-Item -Recurse -Force frontend\wailsjs frontend\dist\wailsjs
wails build -ldflags "-X openharness/internal/update.Version=0.3.1"
go test ./...
```

O zip `dsh-runtime` **não** entra no git (`internal/sidecar/assets/`). Sem ele o `wails build` local não embute o sidecar. Para gerá-lo (build do harness com a marca, `pnpm deploy`, smoke do `dsh web` e zip determinístico):

```powershell
node scripts/stage-runtime.mjs
```

Use `--skip-build` quando o `deepseek-harness` já estiver buildado. Rode com um Node na faixa do harness (`^24.22.3 || >=26.13.1`; o smoke sobe o runtime com ele) e a máquina precisa alcançar `cdn.sheetjs.com` (dependência `xlsx` do upstream).

Rebuild da face web (marca OpenHarness):

```powershell
cd deepseek-harness
$env:DSH_CLIENT_BUILD_PROFILE = 'official'
$env:DSH_CLIENT_TITLE = 'OpenHarness'
pnpm run build:lib:client
pnpm --filter @deepseek-ai/dsh-web-frontend run build
```

Pipeline do runtime, OAuth e cotas: [`AGENTS.md`](AGENTS.md).

Variáveis de ambiente para testar sem tocar na instalação real:

| Variável | Efeito |
| --- | --- |
| `OPENHARNESS_DATA_DIR` | Troca `%LOCALAPPDATA%\openharness` inteiro (runtime, dsh-home, WebView2, cloudflared e a trava de instância única) por outra pasta. Dá para rodar uma segunda cópia lado a lado. |
| `OPENHARNESS_NODE_DIRS` | Lista de pastas (separadas por `;`) onde procurar o `node.exe`, no lugar de PATH, registro e pastas de instalador. Uma pasta vazia simula "Node não instalado" e mostra a tela de pré-requisitos. |

| Workflow | Quando | O que faz |
| --- | --- | --- |
| [CI](.github/workflows/ci.yml) | push/PR | `go test` / `go vet` |
| [Release](.github/workflows/release.yml) | versão nova na `main` ou tag `v*.*.*` | builda o `openharness.exe` no Windows (runtime embutido + Wails; sem `node.exe`) e publica na GitHub Release |

Para lançar, suba `Version` em `internal/update/update.go` e faça merge na `main`: o workflow cria a tag `v<versão>`, builda e anexa o `openharness.exe`. Empurrar a tag manualmente (`git tag vX.Y.Z && git push origin vX.Y.Z`) também funciona.

O auto-update procura o asset exatamente chamado `openharness.exe`.

```
main.go                 # janela Wails
internal/sidecar/       # extrai o zip, sobe dsh web no Node do sistema
internal/prereq/        # tela de pré-requisitos (Node obrigatório, Git opcional)
internal/nodejs/        # acha o node.exe (PATH, registro, instaladores) e confere a versão
internal/update/        # check/apply via GitHub Releases
internal/remote/        # túnel + QR
frontend/dist/          # titlebar + iframe
deepseek-harness/       # fonte do harness (overlay OpenHarness)
```

O SQLite de sessão do rc.8 (v2) **não** lê o storage antigo. Se a UI não subir sessões de um exe rc.5, apague ou renomeie `%LOCALAPPDATA%\openharness\dsh-home`.

## Licença

O shell OpenHarness segue o mesmo espírito do harness original. O código em `deepseek-harness/` permanece sob a licença do projeto DeepSeek Harness.
