# OpenHarness — shell desktop do DeepSeek Harness

App desktop (Wails v2) que empacota o **DeepSeek Harness** original (TypeScript,
`deepseek-harness/`) num único `.exe` Windows: o harness roda como sidecar local
(árvore de runtime buildada, rodando no **Node.js instalado no sistema** — o exe
não embute mais `node.exe`) e a UI web oficial
(`apps/web`) é exibida num iframe dentro do shell.

**Base upstream:** `dsh-v0.2.3-alpha.3` (github.com/deepseek-ai/deepseek-harness).
O fork foi rebaseado do `dsh-v0.1.1-rc.2` por merge 3-way: os recursos do
OpenHarness vivem por cima da arquitetura 0.2 (ApiProxy → `packages/api/*`
controllers, `client/runtime` → `client/connection`/`store`/`ui-session`,
`ui-conversation` dividido com `ui-chat`, `agent-presets` →
`agent-preset` + `agent-preset-registry`, sem `invariant.ts`). Depois subiu de
`rc.1` para `rc.5` e de `rc.5` para `0.2.3-alpha.3` do mesmo jeito (commit sintético com o `deepseek-harness/`
puro de cada tag; `pnpm-lock.yaml` e `snapshots/web/**/*.jsonl` vêm do
upstream e o lock é regenerado pelo install). Para o próximo upgrade, repita o
merge 3-way com base = tag upstream atual do fork.

O que o `rc.5` mudou e o fork teve de acompanhar:

- Códigos de `LlmError` viraram um conjunto fechado (`LLM_FAILURE_CODES` em
  `packages/llm/llm/src/error.ts`); os códigos próprios do fork
  (`COMPACTION_TIMEOUT`, `INVALID_USAGE`, `PROTOCOL`, `PROVIDER_ERROR`,
  `UNSUPPORTED`) estão registrados lá.
- O `AgentRegistry` não tem mais dono/`roots()`: a linhagem de subagente vive
  no `dsh-subagent`. Pergunta delegada (auto-resposta) e a cerca de
  apagar/encaminhar sessão usam `origin: 'subagent'`.
- `dsh-web` sem provedor fixo escolhe busca DeepSeek por rota do modelo; o
  fork mantém `searchProvider: duckduckgo` fixo na composição.
- Novos no upstream e desligados aqui: `ui-account-notifications` (cartões da
  conta DeepSeek) e o quadro da baleia na home (`conversation.hero.frame`,
  não registrado pelo `ui-brand-official`). O Standard carrega também a skill
  `dsh-doc` do upstream (`dsh-agent-preset/skills`) ao lado do J-Space.
- Presets: `tool-document` (ex-`tool-office`; Standard, PTC, Workflow) e
  `interrupt: false` no `tool-subagent-control`; o planejador Workflow também
  não vê `wait_agent` nem `document_*`.

O que o `0.2.3-alpha.3` mudou e o fork teve de acompanhar:

- Código movido: validação de envelope de sessão em `core/session/src/validation.ts`
  e erros em `fork-error.ts` (o `session/revision` e o `SessionRevisionError`
  do fork vivem lá); metadados da lista em `session-query/src/list-metadata.ts`;
  engine do store em `client/store/src/client/index.ts` (persistência
  `transient` + merge do fork); tipos de preset em `agent-preset-registry/src/types.ts`.
- `ui-slots` / `ui-primitives` / `ui-dockkit` só por `/client` (o
  `verify-client-packages` recusa a raiz).
- Compactação automática usa o nó `compaction-progress` do upstream; a barra de
  progresso do fork aparece no estado `running` (`startedAt`). A compactação por
  troca de modelo foi para `agent/pre-step` e continua respeitando `compactionAuto`.
- Configurações → Geral virou grupos (`settings.general.group.*`); as linhas do
  fork (som, compactação) ficam no grupo sem título `settings.general.item`.
- `ModelSelect`: painéis viraram objetos (`{ kind }`); o J-space é `{ kind: 'jspace' }`.
  O slot `conversation.input.meterCenter` entra em `inputBarChildren`.
- Orientação de ferramenta (`text` + `retirement`): o fork mantém o texto
  condicional à ferramenta visível; o aviso de delegação do Workflow
  (`foregroundWait: never`) está no `guidance` do `tool-subagent`.
- Novo no upstream e desligado aqui: `remote-connection` (login por QR / link
  com token / pareamento) — o shell tem o próprio Remote. Também desligados
  (`disabled: true` em `bundle/web-app/cordis.patch.yml`): os seis cartões de
  ação/recomendação (`action-cards`, `client-ui-action-cards`,
  `creation-recommendations`, `client-ui-creation-recommendations`,
  `plugin-recommendations`, `client-ui-plugin-recommendations`) — anunciam ao
  modelo os conectores `@deepseek-ai` (Feishu, WeCom, DingTalk, Tencent, Notion,
  Linear), instalam do npm num clique, têm marca do upstream e o clique grava
  `action-cards/decision`, que o 0.2.2 não lê — e `mcp-account` (texto "DSH").
  Para ligar, tire o `disabled: true` das linhas (os seis juntos). Ligados (sem
  contato com a DeepSeek nem marca visível): `deepseek-auth` (serviço, sem UI;
  só resolve requests da rota DeepSeek), `cli-account` e `ui-connector-account`
  (inertes até um plugin registrar uma conta), `ui-session-panel`.
- O índice `/` do dsh web agora passa pela cerca Host/Origin, que recusa
  `Sec-Fetch-Site: cross-site`. O iframe do shell (`wails.localhost` →
  `127.0.0.1`) e um link do Remote aberto de outro site são navegações
  cross-site: o `harnessproxy` reescreve esse marcador só em navegação
  GET/HEAD (`normaliseFetchSite`); fetch, POST e WebSocket cross-site continuam
  recusados. `node scripts/live-proxy-check.mjs` roda os `TestLive*` contra o
  `dsh-runtime/` staged.
- Removido no upstream: `ui-settings-plugin-inventory` (Plugins → contagem por
  grupo e "Ver no preset" do fork saíram junto). Também saíram a ferramenta
  `working_directory` e o parâmetro `cwd` do `subagent` (eram do próprio
  upstream desde o rc.1; `ed30d274f1` tirou porque só operações do Host movem o
  workspace — o diretório do modelo movia a fronteira de escrita junto; repor
  brigaria com o modelo `workspace-root` e cada troca gravaria
  `workspace-root/change`), e o `className` do `conversation.hero.brand.mark`; o
  corpo do checkpoint de compactação abre no Sidebar (o corpo do marco usa
  `.milestoneBody` em `ui-chat/MessageItem.module.css`).
- Pontos de toque novos do fork: op `cut` no codec do
  `session-persistence-sqlite` (o `session/revision`); o SQLite mantém a recusa
  de `delete` (o produto compõe JSONL; o contrato pula com `deletes: false`);
  `ui-model-selection/tsconfig.client.json` só inclui `src/client` +
  `jspace-settings.ts` (o `src/index.ts` host vazava tipos de `SessionStore`);
  `llm-kimi` valida a chave localmente (`normalizeApiKey` veio para
  `dsh-credentials`; `assertUsableApiKey` saiu do `dsh-llm`); a compactação
  dimensiona o trecho do summarizer pela janela da rota que respondeu quando
  ela difere da rota registrada (`summarySpanBudget` em `compaction-basic`).
- Testes do upstream que dependem do que o fork desliga (conta DeepSeek em
  Settings, `danger-full-access` com aprovação `never`) foram ajustados ao
  comportamento do fork; o `danger-full-access` daqui aprova sozinho (`always`).
- Sessões: o formato continua v4 e o a3 não reescreve nada só por listar/ler
  (testado numa cópia do dsh-home: hashes iguais). Voltar para um exe 0.2.2
  é **só de ida para sessões que delegaram**: o a3 grava `subagent/catalog`
  com `version: 3` (campo `name` novo) a cada subagente iniciado (Standard ou
  Workflow) e o 0.2.2 só aceita 0–2 — a sessão-pai fica "stored log is
  corrupt: subagent/catalog requires a supported versioned catalog fact"; os
  filhos abrem. Testado no Windows com turnos reais (provedor mock) e o runtime
  0.2.2 numa cópia do home. Em uso comum o a3 **não** grava
  `workspace-root/change`, `action-cards/decision` nem `team/mode` (contagem 0);
  se gravar (mover diretório/worktree pelo Host), o 0.2.2 recusa a sessão
  também. Lista, settings, OAuth e sessões sem subagente abrem no 0.2.2.
- Sessões antigas em formato v0 com `milestone/write` não abrem (a migração
  v0 recusa tipo histórico desconhecido) — já acontece no 0.2.2 instalado; o a3
  não muda isso.

## Arquitetura

```
main.go                 entrypoint Wails (janela frameless)
internal/
  sidecar/              Manager: extrai o zip embutido para <dados>\runtime
                        (stamp `v3:` por conteúdo: CRC dos arquivos do zip —
                        rezip sem mudar arquivos reusa o cache; o node.exe
                        legado da 0.3.x na pasta runtime é apagado na
                        extração), sobe `<node do sistema> lib/bin.js web
                        --no-open --host 127.0.0.1 --port 0`, captura a URL do stdout
                        ("dsh web: http://...?token=..."; o stdout é drenado
                        a vida toda e o stderr guarda só 64 KiB), DSH_HOME isolado em
                        <dados>\dsh-home. PATH do sidecar: node_modules\.bin,
                        pasta do Node, PATH herdado, PATH do registro que faltar.
                        Env do sidecar: `OPENHARNESS_NODE` (node.exe absoluto,
                        usado pelos shims) e `NoDefaultCurrentDirectoryInExePath=1`
                        (o cmd.exe não procura executável no cwd = workspace).
                        `killSidecarNodes` só mata imagens sob
                        <dados>\runtime\ e runtime-<stamp>\, nunca a base inteira
                        Boot: fase + tempo em `Status()`; aviso de lentidão
                        após 45 s com o fim do stderr; limite máximo de 10 min
                        com o processo vivo; morte antes da URL = erro com
                        código de saída + fim do stderr. `sidecar.pid` (pid +
                        instante de criação) deixa o próximo boot matar um
                        sidecar órfão (o node não vive mais sob <dados>)
  sidecar/assets/       dsh-runtime.zip (embed via go:embed; NÃO commitar —
                        ver .gitignore; gerado pelo pipeline abaixo)
  nodejs/               acha o node.exe: PATH do processo → PATH de máquina/
                        usuário do registro (app aberto pelo Explorer herda PATH
                        velho) → pastas padrão (Program Files\nodejs,
                        nvm-windows, Volta, fnm, Scoop); sonda cada um com
                        `node -p` (versão, arch, execPath) e fica com o
                        primeiro dentro de `EngineRange` (= `engines.node` do
                        harness, `^24.22.3 || >=26.13.1`; um teste compara) e x64
  prereq/               checagem antes do sidecar: Node.js obrigatório; Git
                        opcional (workspace-changes devolve null sem git). Não
                        listados por não serem obrigatórios: o shell cai no
                        Windows PowerShell do sistema, ripgrep e
                        typescript-language-server vêm no runtime, WebView2 é
                        tratado pelo Wails
  syspath/, datadir/    PATH do registro com %VAR% expandido; pasta de dados
                        (`OPENHARNESS_DATA_DIR` ou %LOCALAPPDATA%\openharness)
  app/                  bindings Wails: HarnessState (url | error | prereq |
                        fase + tempo + limite + fim do stderr),
                        RecheckPrerequisites, RestartHarness,
                        EnableRemote / DisableRemote (túnel + QR)
  harnessproxy/         reverse proxy autenticado para o dsh web: resgata o
                        `?token=` uma vez e anexa o cookie `dsh-auth-*`
                        (SameSite=Strict) em cada request HTTP/WebSocket.
                        `StartLocal` serve o iframe do shell em
                        127.0.0.1:<porta>/<segredo>/ (página Wails e harness
                        são sites diferentes, então o WebView2 não guarda o
                        cookie no iframe); o segredo do caminho + o Host fixo
                        são o portão
  remote/               proxy em 127.0.0.1 + túnel HTTPS público com cookie
                        de token (usa harnessproxy); o celular abre o harness
                        como no desktop
frontend/dist/          shell estático (sem build step): titlebar própria
                        (logo, --wails-draggable, min/max/close via runtime
                        Wails) + tela de pré-requisitos (status, versão achada
                        x exigida, Baixar, Verificar novamente) + tela de boot
                        (fase, tempo, progresso da extração, aviso de lentidão)
                        + iframe full-bleed para a URL do harness
build/appicon.png       mascote 3D transparente (cabeça no anel azul + nós verdes, sem placa); windows/icon.ico idem
```

## Pipeline do runtime embutido

O loader Cordis resolve plugins por nome a partir de `$DSH_HOME/profiles`, então
o runtime precisa de arquivos REAIS em disco (por isso extração, não SEA/pkg).

Automatizado em `scripts/stage-runtime.mjs` (build com a marca → `pnpm deploy`
→ materialização via `scripts/build-exe-for-python-sdk-staging.ts` do upstream →
pacotes workspace faltantes + `dsh-web-frontend/dist` → smoke do `dsh web` →
zip determinístico por `tools/zipruntime`; nenhum `node.exe` é empacotado). Ele
também fecha as dependências workspace (inclusive peers) que o deploy omite,
gera shims relocáveis de `typescript-language-server` em `node_modules/.bin`
(fonte em `scripts/shims/`; sem eles nenhum preset com LSP cria sessão) e
falha se algum pacote `@deepseek-ai/*` staged não resolver suas dependências.
Os passos manuais abaixo descrevem o que ele faz.

```powershell
cd deepseek-harness
pnpm install && pnpm run build          # builda libs + apps/web/dist (pnpm 11.28.5 via corepack)
# xlsx vem de https://cdn.sheetjs.com (dependência do upstream); a máquina de
# build precisa alcançar esse host. O addon nativo `system.node` só existe em
# Linux/macOS — no Windows o lease do JSONL não usa addon.
# staging sem symlinks (mesma rota do scripts/build-exe-for-python-sdk.ts):
pnpm --filter @deepseek-ai/dsh deploy --legacy --prod `
  --config.node-linker=hoisted --config.auto-install-peers=false `
  --config.link-workspace-packages=true ..\dsh-runtime
# + restore de hoists, materialização de links e cópia de TODOS os pacotes
#   workspace @deepseek-ai/* faltantes (vendor/* é raiz de pacote, 1 nível).
#   O deploy --prod NÃO inclui transitivos do Cordis: cosmokit, schemastery,
#   cordis-plugin-group, cordis-plugin-logger-console — sem eles o sidecar
#   cai com ERR_MODULE_NOT_FOUND no primeiro import de cordis.
# O staging NÃO é hardlink: copie de novo cada packages/*/*/lib para
# dsh-runtime/node_modules/@deepseek-ai/<pkg>/lib. Recopie apps/web/dist
# para dsh-web-frontend/dist. Confira RemoteChip (ou outra string nova) no
# client.js de dsh-client-ui-model-selection no staging antes de zipar.
# Confira JSON.parse em dsh-runtime/package.json antes de zipar: o
# deploy --prod pode remover devDependencies e deixar vírgula residual
# (Node recusa com ERR_INVALID_PACKAGE_CONFIG).
# zipar dsh-runtime -> internal/sidecar/assets/dsh-runtime.zip
# (sem node.exe: o exe usa o Node do sistema)
```

## Rebrand (deepseek → openharness)

Marca da UI trocada na fonte do monorepo (não há patch em runtime — edite lá e
rebuilde). A marca entra via slots em `packages/client/ui-brand-official`
(sidebar e `conversation.hero.brand.mark`; só registra se
`DSH_CLIENT_BUILD_PROFILE === 'official'`). O título do produto vem de
`DSH_CLIENT_TITLE` (inlinado no bundle client; o padrão do `apps/web/vite.config.ts`
já é OpenHarness). A conta DeepSeek do upstream (login/saldo/onboarding em
`ui-settings-account` e a rota `llm-deepseek-account`) fica `disabled: true` na
composição: o primeiro uso cai no onboarding multi-provider de Settings → Models.

Build da face client/web:

```powershell
$env:DSH_CLIENT_BUILD_PROFILE = 'official'
$env:DSH_CLIENT_TITLE = 'OpenHarness'
# opcional: $env:DSH_CLIENT_COMMIT_HASH = (git -C deepseek-harness rev-parse --short HEAD)
pnpm run build:lib:client
pnpm --filter @deepseek-ai/dsh-web-frontend run build
```

Arquivos da marca:

- `apps/web/index.html` (title), `apps/web/public/mascot.png` (raster 3D sem
  placa), `apps/web/public/favicon.svg` + `favicon-dark.svg` (wrappers),
  `apps/web/public/manifest.webmanifest`; ícones PWA (`icon-*.png`,
  `apple-touch-icon.png`) gerados por `apps/web/scripts/render-app-icons.ts`
- `packages/client/ui-primitives/src/BrandWordmark.tsx` e `FishLogo.tsx`
  (`<image href="mascot.png">` relativo ao `<base href="./">`; `includeMark=false`
  deixa o box vazio para o nome slotted)
- `packages/client/ui-brand-official/src/client/` (`OfficialBrandMark` /
  `OfficialBrandName` nos slots sidebar/hero)
- `packages/client/ui-conversation/src/client/locales.ts` (`hero.headline`, 8 locales)
- `packages/client/ui-settings-models/src/onboarding-copy.ts` (aviso de boas-vindas)

Locales: o upstream 0.2 já embarca zh/en/ja/es/fr/de/ru/pt. Chaves novas do
fork existem em zh/en (obrigatórios) e nos demais objetos cujo `satisfies` não é
`Partial` (pt/es traduzidos; ja/fr/de/ru com o texto em inglês).

## Provider Kimi for Code

`packages/llm/llm-kimi` é um clone adaptado de `llm-deepseek` (wire OpenAI
chat-completions): rota `kimi-for-coding`, base `https://api.kimi.com/coding/v1`
(env `KIMI_BASE_URL`), chave `KIMI_API_KEY`, modelos `kimi-for-coding` (K2.7)
e `k3` / `k3-256k` (K3). Diferenças do DeepSeek: K2.x usa `thinking: {type}`
(off/high; K2.7 Code não desliga thinking); K3 usa `reasoning_effort`
`low`/`high`/`max` (sempre pensa, sem Off). Sem headers `x-deepseek-harness-*`,
`x-trace-id` como request id, e `prompt_cache_key = sessionId` (afinidade de
cache do Kimi). Com chave configurada, o picker consulta o `GET /models` ao
vivo com abort de 2,5s e mescla sobre o catálogo (capacidades reais enriquecem até
ids não catalogados); sem chave, timeout ou falha, cai no catálogo estático (e na
última listagem ao vivo que tenha funcionado). Editor de
settings igual ao DeepSeek (`layoutOf` em `ui-settings-models/ProviderEditor.tsx`
mapeia `llm-kimi` → família `kimi`). Registrado em `packages/bundle/base/cordis.patch.yml` +
`package.json` + referência em `tsconfig.host.json`. A chave se configura em
Settings → Models (seção `llm-kimi`) ou via `KIMI_API_KEY`.

## Providers Claude Code, Codex e GLM

Rotas do catálogo `llm-pi-ai` (não plugins próprios): o adapter já fala
Anthropic Messages, OpenAI Responses, Codex Responses e o dialect `thinkingFormat: zai`.
A lista padrão em Settings → Models é **um card por família** (plano de coding).
Console Anthropic (`anthropic`) e OpenAI Platform (`openai`) ficam no catálogo
e entram por **Adicionar provedor** — mesmos modelos, cobrança pay-per-token.
Composição em `packages/bundle/base/cordis.patch.yml` (`llm-pi-ai.config.providers`).
`catalog:` herda a tabela de modelos de outro vendor (Claude Code herda `anthropic`).

**pi-ai 1.7.0** (`@earendil-works/pi-ai`, patch local
`patches/@earendil-works__pi-ai@1.7.0.patch` — só a parte do thought-signature
Gemini; o streaming incremental de argumentos agora é nativo). A tabela de
modelos vem do pacote: o 1.7.0 traz `claude-fable-5-2` (Claude Code via
`anthropic`) e `gpt-6.1-terra` / `gpt-6.2-astra` / `gpt-6.2-sol` no Codex, e
**tira `gpt-5.5` e `gpt-5.3-codex-spark` do Codex**. Num bump, confira as
tabelas `openai-codex`/`anthropic` de `dist/models.generated.js` do pacote velho
e do novo, os gates de compat (`catalog.ts`) e `provider-data.generated.ts`.
Settings → Models: rota de catálogo **sem lista própria** mostra o catálogo
como linhas só-leitura; rota com **lista adotada** (gravada no settings) é
avisada de quantos modelos do catálogo faltam, com botão explícito para
acrescentá-los — o config gravado nunca é reescrito sozinho, então quem adotou
uma lista no 1.3.0 só vê os modelos novos depois de clicar.

| UI | rota pi-ai | chave | o que é |
|--------|-------------|-------|---------|
| Claude Code | `claude-code` | `CLAUDE_CODE_OAUTH_TOKEN` | Plano Pro/Max (`claude setup-token`, `sk-ant-oat…`) |
| Codex | `openai-codex` | `CODEX_ACCESS_TOKEN` | Plano ChatGPT Codex (JWT em `%USERPROFILE%\.codex\auth.json`) |
| GLM Coding Plan | `zai` | `ZAI_API_KEY` | Coding Plan em `https://api.z.ai/api/coding/paas/v4` |
| OpenCode | `opencode` | `OPENCODE_API_KEY` | Gateway Zen (`https://opencode.ai/zen/v1`, chat-completions; Free/Zen) |
| OpenCode Go | `opencode-go` | `OPENCODE_API_KEY` | Gateway Zen Go, sub-path apartado (`https://opencode.ai/zen/go/v1`) |

Claude Code: o pi-ai detecta `sk-ant-oat` e manda Bearer + identity de Claude Code.
Codex: o token precisa ser JWT com `chatgpt_account_id`; `sk-` da Platform não serve nessa rota.
OpenCode: os modelos de cada rota carregam `group: Free|Zen|Go` (campo apenas de
exibição, ignorado na resolução) — Settings → Models agrupa a lista do card sob
esses cabeçalhos. Go repete alguns ids da rota `opencode` com capacidade/preço
diferentes servidos num `baseURL` distinto, por isso é uma rota (e card) separada
em vez de entrar na mesma lista de modelos.

## Provider Cursor

`packages/llm/llm-cursor` é um plugin próprio (não entra no catálogo pi-ai). Default
`transportMode: native`: o protocolo do cursor-agent, `agent.v1.AgentService/Run`
(stream BiDi Connect/protobuf HTTP/2 em `api2.cursor.sh`; o ChatService antigo está
retirado do ar no servidor). As tools do harness viram `mcp_tools` e o resultado
retorna por `mcp_result` no mesmo run aberto. `sdk` (Cloud Agent `@cursor/sdk`)
fica como opt-in em `settings.yaml`. Chave `CURSOR_ACCESS_TOKEN` (JWT) +
`CURSOR_REFRESH_TOKEN`; Sign in no card (PKCE-shaped em `/dsh-llm-cursor/oauth`)
ou colar o token. `layoutOf` mapeia `llm-cursor` → família `cursor`.
`metering: 'requests'`. Registrado em `cordis.patch.yml` + `package.json` +
`tsconfig.host.json`.

Login OAuth (Settings → Models, no card do provider): opt-in por rota
(`oauth: true` em `llm-pi-ai.config.providers`, só `claude-code` e `openai-codex`);
rotas Platform do mesmo catálogo (`anthropic`, `openai`) ficam só com chave.
Claude Code e Codex aceitam **Sign in** (PKCE no browser, callback localhost) **e** colar token.
Codex também oferece device code se a porta 1455 estiver ocupada. Tokens ficam
em `$DSH_HOME/pi-ai-oauth.json` e o pi-ai faz refresh no request. HTTP:
`GET/POST /dsh-llm-pi-ai/oauth/{status,login,logout}`. Cursor usa o mesmo
padrão de botões no card, contra `GET/POST /dsh-llm-cursor/oauth/{status,login,logout}`.
O cliente (`ui-settings-models/src/client/oauth-client.ts`) resolve essas rotas
**relativas a `document.baseURI`** (como o socket da Connection): no shell o
iframe vive em `127.0.0.1:<porta>/<segredo>/` e um caminho absoluto `/dsh-llm-*`
cai no 404 do portão do `harnessproxy` — o card some com o Sign in. O proxy
reescreve Host/Origin em todo método (POST incluso), então a cerca aceita.
Quem abre o browser do login é o host (`start ""` no pi-ai, `openInBrowser` no
Cursor); o link do card é só fallback.

Para mudanças só de UI basta `build:lib:client` + web (com os env de marca
acima). A face host do tsdown no Windows não expande o glob
`lib/types/{index,startup}.js` — o overlay `openharness-expand-host-entries`
em `tsdown.config.ts` + stub `scripts/tsdown-root-stub.js` contorna isso.
`build:lib:host` agora é `tsx scripts/compile-referenced-projects.ts host-libraries`
(gera os artefatos Typert de `ctx.remote.*` antes do tsc; sem eles o typecheck
client acusa `ClientRemote` sem propriedades). As rotas OAuth (`/dsh-llm-*/oauth`)
registram com `auth: 'required'`: o `webServer` roda a cerca Host/Origin + cookie
do dsh web (`webserver/authorize` do `client-connection`) antes do handler, e o
handler só aceita peer `owner` (o a3 removeu `connection.requestRejection`; a
chamada antiga virava HTTP 400 e o card perdia o Sign in). Rodar `pnpm run build` completo só
quando libs host mudarem. O staging `dsh-runtime/` é uma cópia independente:
depois de rebuildar, sincronize cada `lib/` do workspace para
`dsh-runtime/node_modules/@deepseek-ai/<pkg>/lib` e recopie `apps/web/dist`
para `dsh-web-frontend/dist` antes de rezipar. Não confie em hardlink.

## Comandos

```powershell
wails generate module                              # regera frontend/wailsjs
Copy-Item -Recurse -Force frontend\wailsjs frontend\dist\wailsjs   # bindings vivem DENTRO do embed
wails build   # gera build/bin/openharness.exe (runtime zip embutido; sem node.exe)
wails dev     # desenvolvimento (requer assets já gerados)
go vet ./...  # lint
```

## Notas

- Primeira execução extrai o runtime para `%LOCALAPPDATA%\openharness\runtime`. Rebuilds do exe só extraem de novo se o conteúdo do runtime mudou (não o hash bruto do zip).
- **Node.js do sistema (pré-requisito):** o exe não embute nem extrai `node.exe`. Faixa = `engines.node` do harness (`^24.22.3 || >=26.13.1`, x64; a linha 25 fica fora). Os addons nativos win32-x64 do runtime (sharp, koffi, node-pty, tree-sitter, sherpa-onnx, frame-forwarding, require-builtin) são N-API; o `node-addon-require-builtin` também referencia símbolos C++ do V8, carregados por delay-load com sondagem da versão em runtime (`napi-v9`, `node >=20`) — sem trava de major além do `engines`. Testado com 24.22.3; 26.x não verificado. Num upgrade do upstream, `TestEngineRangeMatchesHarness` falha se o `engines` mudar: ajuste `internal/nodejs` (`EngineRange`, `spans`, `Requirement`).
- **Shim do LSP e o cwd do workspace:** o lsp-stdio sobe o `typescript-language-server.cmd` com `cwd` = workspace aberto (`packages/lsp/lsp-stdio/src/index.ts`), e o cmd.exe procura executável no diretório atual antes do PATH — um shim com `node` puro rodaria um `node.exe`/`node.bat` plantado na raiz do repo. Duas camadas: o shim (`scripts/shims/typescript-language-server.cmd`) roda `"%OPENHARNESS_NODE%"` (caminho absoluto exportado pelo sidecar; `node` puro só se a env faltar, e aí com `NoDefaultCurrentDirectoryInExePath=1` no próprio shim), e o `sidecarEnv` exporta `NoDefaultCurrentDirectoryInExePath=1` para todo filho. `internal/sidecar/lsp_shim_windows_test.go` planta um `node.bat` no workspace: o shim antigo o executa (controle), o novo não, com e sem a env.
- **Windows ARM:** o exe é x64 e os addons nativos do runtime são win32-x64. Um Node **arm64** cai em **Arquitetura errada** (não carregaria sharp/koffi/node-pty); a tela mostra a dica `nodejs.ARMHint`: instalar o **Node x64**, que roda no Windows ARM por emulação. Com os dois instalados, a busca pula o arm64 e usa o x64. Não testado em hardware ARM.
- **Instância única:** a trava é por pasta de dados (`datadir.LockKey`). Um `OPENHARNESS_DATA_DIR` que é a própria pasta padrão com outra grafia (maiúsculas, barra final, `/`, nome 8.3, junction/symlink — normalizado por `GetFinalPathNameByHandle`) usa a trava padrão; senão a segunda instância mataria o sidecar vivo da primeira (`killRecordedSidecar` no `Start`).
- **Sondas com timeout real:** `node -p` e `git --version` usam `WaitDelay` (`nodejs.PipeGrace`, 2 s): um shim (Volta, Scoop) cujo filho herda o stdout e continua vivo não segura "Verificando…" além do limite.
- **Tela de pré-requisitos:** antes do sidecar o app checa o que é obrigatório; faltando, mostra cada item (OK / Falta / Versão antiga / Arquitetura errada, versão achada x exigida, link oficial) e **Verificar novamente** refaz a busca sem reiniciar (o PATH do registro entra na busca, então instalar o Node com o app aberto funciona). Quem atualiza pelo auto-update sem Node cai nessa tela, não num erro.
- **`OPENHARNESS_DATA_DIR`** redireciona a base inteira (runtime, dsh-home, webview, cloudflared, `sidecar.pid`) e separa o lock de instância única — para testar um exe sem tocar nos dados reais, ao lado do app de uso diário. **`OPENHARNESS_NODE_DIRS`** (pastas separadas por `;`) substitui toda a busca do Node (nem PATH, nem registro, nem pastas padrão): aponte para uma pasta vazia para ver a tela de pré-requisitos e copie um `node.exe` para lá antes de **Verificar novamente**.
- **Boot lento:** o processo vivo não é morto em 120 s. A tela mostra a fase e o tempo; depois de 45 s avisa que está lento e mostra o fim do stderr; o limite máximo é 10 min (5× o antigo: folga para máquina carregada, sem esperar para sempre um sidecar travado). Morte antes da URL ou o limite viram erro com código de saída (NTSTATUS em hex) e as últimas linhas do stderr (tokens de URL mascarados).
- A chave da API se configura na própria UI do harness (settings) ou via
  `DEEPSEEK_API_KEY` / `KIMI_API_KEY` / `ANTHROPIC_API_KEY` /
  `CLAUDE_CODE_OAUTH_TOKEN` / `OPENAI_API_KEY` / `CODEX_ACCESS_TOKEN` /
  `ZAI_API_KEY` / `OPENCODE_API_KEY` / `CURSOR_ACCESS_TOKEN`.
- Auto-update consulta as GitHub Releases públicas; não precisa de token.
  O chip na titlebar checa no boot (com retries) e a cada 15 min. Uma
  instância já aberta não vê um tag novo até o próximo check.
- **Remote** (sidebar, acima do modelo em uso): opt-in. O exe publica um HTTPS
  público (túnel Cloudflare Quick Tunnel a partir de `127.0.0.1`) com um token
  no QR; o celular usa o harness completo (todas as sessões) de qualquer rede,
  enquanto o PC estiver ligado e o OpenHarness aberto. Quem tiver o link tem o
  mesmo poder que o desktop. Precisa de internet no PC; a primeira vez baixa
  `cloudflared` para `%LOCALAPPDATA%\openharness\cloudflared`.
- **Som ao concluir:** Configurações → Geral (só no exe). Catálogo de WAVs em
  `%WINDIR%\Media` (`ui-conversation.taskCompleteSound`; padrão `notify-email`).
  Botão de ouvir manda `openharness:preview-sound`; a conclusão inclui o id no
  `openharness:task-complete`.
- **Modo Workflow:** preset em `packages/bundle/web-app/presets/workflow.patch.yml`
  (`tool-subagent.foregroundWait: never`; `restrictWorkflowOrchestrator` no
  `SubagentRuntime`). O Planejador só pensa e delega (sem grep/edit/shell, sem
  skill/ralph/fork); uma ou duas tarefas vão só por `subagent` — a ferramenta
  `workflow` não é shell. O despacho não espera o trabalhador: o planejador
  segue recebendo instruções e sobe outros workers. Não carrega J-space. O
  Trabalhador recolhe informação e aplica as modificações, no modelo escolhido
  no chip da direita. Se o planejador não tem visão e o trabalhador tem, a
  imagem do usuário é aceita e encaminhada no prompt de cada worker. Em
  criação/edição de código, o planejador põe no prompt do trabalhador trechos
  dos padrões (AGENTS.md etc.), não o arquivo inteiro. Planejador cobrado por
  request sem trabalhador no chip **não herda** a rota do pai: a delegação
  falha e o composer bloqueia até haver trabalhador. Trocar o preset recompõe
  a sessão e compacta antes do próximo prompt comum.
- **Marcos:** o modelo que fecha o trabalho grava `milestone_write` (título +
  corpo). O transcript não é índice: o trilho à esquerda empilha ticks do topo
  em ritmo de 8px e rola quando a pilha passa da coluna; compactação
  preserva os títulos. Clique ou hover abre o preview daquele marco (fixo na
  viewport, sem cortar no composer); clicar fora (ou Escape) volta aos ticks,
  sem botão X. No Workflow o trabalhador escreve; o planejador não vê a tool.
  Em coluna estreita o preview cobre o texto a partir da margem esquerda;
  recolhido, o trilho mantém ocupação zero.
- **Custo por rota:** coding plans (Kimi, Claude Code, Codex, GLM, OpenCode, Cursor)
  cobram por request; DeepSeek e plataformas pay-per-token cobram por token.
  Em rota de request o harness não dispara título-LLM (o fallback de primeiras
  palavras continua). Compactação automática (campos voláteis
  `ui-conversation.compactionAuto` / `compactionThresholdPercent`, editados na aba
  Geral; o host expõe o serviço `compactionUserSettings` e cada `compaction-basic`
  montado pelos presets lê dele o que o próprio Config não fixa) ainda
  resume; overflow e `/compact` limitam o intervalo para o summarizer caber.
  A unidade vem do adapter (`metering`), não do nome do provedor.
- **Arquivar espaço de trabalho:** menu da linha do workspace (Renomear /
  Mostrar na pasta / Arquivar espaço de trabalho / Excluir). Arquivar arquiva
  todas as sessões dele e grava quais moveu (`archivedWorkspaces` no estado do
  domínio `workspace`, em `storages/workspace.json`; campo zod aditivo, padrão
  `[]`). Trabalho em execução recusa com `workspace/workspace-active`; o cliente
  confirma listando as sessões que serão paradas. Arquivados vão para a seção
  recolhida "Arquivados", cujo menu desarquiva — e restaura só as sessões que o
  arquivamento moveu (sessões arquivadas uma a uma continuam arquivadas). Criar
  sessão nova no workspace (ou reabrir a pasta) desarquiva. Código em
  `packages/workspace/workspace`, `api/workspace-controller`,
  `client/ui-workspace` (`session-actions/ArchiveWorkspace.tsx`). Domínio
  continua `version: 2`: testado, um exe 0.2.2 abre um home com workspace
  arquivado pelo a3 sem erro e o campo sobrevive ao boot do 0.2.2 (lá o
  workspace só aparece desarquivado).
- **"Mostrar na pasta"** (provider `open-in-app.workspace`) espera o
  `GET open-in-app/apps`, que o Host responde só depois de detectar os apps
  instalados (≈2,5 s na primeira vez no Windows, 0.2.2 e a3 iguais); o cliente
  pré-carrega no boot, mas o menu de contexto dá 1 s de resolução
  (`ui-context-menu.resolutionTimeoutMs`): aberto antes da detecção terminar, o
  item some e sai o toast "Não foi possível concluir a ação". Não é regressão
  (mesmo código e mesma latência no 0.2.2); no exe, com o boot assentado, o
  menu traz Renomear / Mostrar na pasta / Arquivar / Excluir sem toast.
- **Linha de status do composer:** hover ou foco em qualquer parte da linha
  (pílulas de estatística, medidor de contexto) abre um popover só com todas as
  leituras: Contexto (percentual, ~usado / janela), Cota do plano (cada janela
  com percentual, requests e reset; some se a rota não tem cota) e Estatísticas
  da sessão. É tooltip sem ponteiro ancorado na linha, então os diálogos de
  clique das pílulas e do medidor continuam; clique/Escape fecha, diálogo aberto
  o mantém fechado. Dois slots do fork levam as partes entre pacotes sem
  import: `conversation.input.meterDetail` (seções do popover —
  `ui-model-selection` põe a cota, `ui-chat` a sessão) e
  `conversation.input.meterSummary` (a janela de cota principal como valor curto
  depois do percentual, ex. "0% semanal", visível sem hover). O `QuotaRing`
  mantém o `aria-label` mas não tem mais `<title>` SVG. Coluna estreita
  (≤480px, `ConversationRoot.module.css`): o fork reduz
  `--dsh-composer-side-clearance` para **12px, não menos** — os painéis de
  clique das pílulas abrem na borda esquerda da pílula com inset de 12px da
  janela; com 8px o painel "Estatísticas da sessão" passava do inset (falhava o
  e2e `context-meter` "Chat statistics: true", já na base). Esse e2e precisa
  dos browsers do Playwright da versão instalada (`playwright install`).
- **Busca na web:** padrão é DuckDuckGo (HTML, sem chave). A busca nativa
  DeepSeek fica desativada; ela cobra saldo DeepSeek mesmo se o chat for Kimi.
- **J-Space:** skill empacotada em `packages/bundle/web-app/skills/j-space`
  (carregada por `skill-filesystem` `customSkillDirs`), nos presets
  Standard, Code e Workflow. Protocolo de construção (fast/full/loop) no
  Standard/Code e no trabalhador Workflow; o planejador Workflow não recebe o
  protocolo. Se a tarefa admite duas leituras com ações diferentes, carrega
  `problem-model`. Desligado esconde `j-space` do catálogo e da ferramenta
  `skill` (o `/j-space` do usuário continua). A skill carrega no máximo uma
  vez; módulos seguintes são Read no resource base, não outro `skill`.
- **Perguntas de subagente:** `ask_user_question` no filho não espera o composer
  do pai. Escolhe a opção `(Recommended)` (senão a primeira). Sem opções, falha
  com `DELEGATED_CALLER` em vez de travar.
- Sessões ficam em JSONL (`session-persistence-jsonl`); o upstream 0.2 migra
  formatos antigos pela cadeia `session-format-v0-to-v1` … `v3-to-v4`. Se a UI
  não subir sessões de um dsh-home muito antigo, renomeie a pasta e reabra.
- **Privacidade:** telemetria OTEL (`session-telemetry-otel`) sai `DISABLED`
  salvo `DSH_TELEMETRY_MODE`, e o anexo de log de sessão em requests DeepSeek
  oficiais (`session-log-deepseek.enabled`) começa desligado (opt-in em Geral).
- **Editar mensagem / apagar sessão:** RPCs `session.revise` (evento
  `session/revision`, op de superfície `cut`) e `session.delete`
  (`session/delete`, apaga descendentes subagente; evento `api-session/deleted`).
- **Settings → Status:** ledger local em `$DSH_HOME/usage-panel.json`
  (`usagePanel: true` no `session-controller` em `bundle/web-app/cordis.patch.yml`);
  Limites e Status usam `ctx.remote.usage.{panel,accountUsage}`.
- Tentativa de exe único via `@yao-pkg/pkg --sea` foi descartada: o loader
  Cordis cria junctions em `$DSH_HOME/profiles/node_modules` apontando para
  diretórios reais, incompatível com o FS virtual /snapshot do SEA.
