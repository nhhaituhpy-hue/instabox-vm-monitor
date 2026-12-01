<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (Português)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <strong>Português</strong> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

Monitor e painel leve em Go para gerenciar múltiplas contas **instabox.sh**, manter VMs ativas 24/7 e orquestrar tudo via MCP remoto.

## Recursos

- **Binário único em Go** (`CGO_ENABLED=0`, interface web embutida com `embed.FS` e SQLite `modernc.org/sqlite`).
- **Cadastro inicial de administrador**: bloqueado após criar o primeiro usuário admin (`scrypt`, cookie `HttpOnly`, proteção CSRF e Fetch Metadata).
- **Múltiplas contas e Adicionar Máquina em 2 abas**: associe várias API Keys `ibk_...` criptografadas com AES-256-GCM ou crie novas VMs escolhendo template/snapshot, especificações e limites com visualização de cota em tempo real.
- **Renomeação inline, exclusão confirmada e modos Grade/Cartões**: pontos de status coloridos (tratando corretamente `runtime.ready=false` após retomada), cartões alinhados em telas largas, edição de nome no próprio cartão e confirmação obrigatória ao excluir.
- **Console Terminal Interativo (`xterm.js` via WebSocket)**: abra um terminal PTY (`xterm-256color`) diretamente no navegador para cada VM ativa ou em pausa ociosa, com sessões persistentes nomeadas (`main`, `dev`, `logs`, ...), redimensionamento automático, tela cheia, reinício de shell e barra de atalhos mobile.
- **Modo manter ativo por VM (`keepalive`)**: renovação automática de lease `ibmon-keepalive` (3600 s), reativação após pausa por ociosidade, reinício preventivo antes do limite de 8 h / `maxRunMinutes` e respeito às paradas manuais.
- **4 botões apenas com ícones SVG + tooltip**: Acordar, Pausar, Iniciar e Parar imediatamente via API oficial `instabox.sh`.
- **Relógio em tempo real e gráficos estilo Beszel**: cronômetro `runStartedAt`, uso mensal e gráficos de CPU, RAM, Disco (`/` e `/data`), Rede e E/S de disco (coleta a cada 30 s, backfill de 24 h, retenção 7 dias).
- **Chaves API de serviço (`ibmon_*`) e MCP Remoto (`/mcp`)**: gere e revogue tokens Bearer com hash SHA-256 em **Menu → Chaves API e MCP** para que o Hermes Agent ou scripts controlem todas as VMs (23 ferramentas MCP + API REST) sem expor as chaves `ibk_*`. A exclusão via API/MCP exige token de confirmação de uso único (5 min).
- **PWA e 11 idiomas**: fonte Google Sans, tema Claro/Escuro/Sistema, ícones e manifesto web.

### Tarefas de longa duração (trabalho do agente além do limite de 600 s de execução)

- `exec_start` inicia uma tarefa em segundo plano desanexada dentro da VM (`setsid` + `nohup`): a saída é gravada em um arquivo de log no disco da VM, permitindo que builds, suítes de testes ou scripts de treinamento rodem por horas — muito além do limite bloqueante de 600 segundos de `exec_command`. Um tempo máximo opcional `maxSeconds` é aplicado dentro da VM.
- `job_list` / `job_status` / `job_log` acompanham cada tarefa: uma sonda em tempo real reconcilia `running` → `exited` / `failed` / `timed_out` / `killed` / `lost` com o código de saída, o tamanho do log e o final do log (mantidos no banco de dados do monitor, os 200 mais recentes por máquina).
- `job_kill` encerra todo o grupo de processos de uma tarefa em execução (`SIGTERM` → tolerância → `SIGKILL`, ou `SIGKILL` imediato com `force=true`).
- Equivalentes REST: `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### Controle do desktop gráfico (computer-use do agente)

- `desktop` gerencia o desktop gráfico da VM (Xvfb + Xfce + Chromium + VNC): `status` → `install` (instalação única de pacotes) → `start` (com tela configurável de 800–2560 × 600–1600) — além de `takeover` / `handback` para transferir o controle entre um observador humano e o agente.
- `desktop_input` injeta entradas via `xdotool` (instalado automaticamente quando ausente): combinações de teclas (`ctrl+l`, `alt+F4`, `Return`), digitação de texto (segura em base64), movimento/clique/duplo clique/rolagem do mouse, posição do cursor e geometria da tela. As especificações de teclas são validadas contra uma lista branca estrita para bloquear injeção de shell.
- `desktop_screenshot` captura a tela como PNG via `scrot` (fallback com `import` do ImageMagick), retornada codificada em base64 com a geometria da tela; a variante REST `GET .../desktop/screenshot?format=png` transmite os bytes PNG brutos.
- `desktop_link` gera um link de visualização no navegador com vida curta (`<dashboard>/desktop/{id}#token=...`, somente leitura por padrão, TTL de 60–86400 s) para que um humano possa assistir ou assumir o controle, e `action=revoke` encerra todas as sessões abertas.
- Equivalentes REST: `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

### Streaming nativo do desktop no painel (sem iframe)

- Cada cartão de máquina tem um botão de tela do desktop ao lado do botão do terminal. Ao abri-lo, o desktop é iniciado se necessário, um link de streaming de 1 hora é gerado e o framebuffer é renderizado **diretamente em um canvas** com o cliente RFB [noVNC](https://github.com/novnc/noVNC) incorporado ao projeto — sem iframe, sem página externa e leve em RAM (~10 MB de heap JS na aba do visualizador, medido).
- O WebSocket fala RFB/VNC diretamente com `wss://api.instabox.sh/v1/machines/{id}/vnc` usando os subprotocolos `instabox-desktop.v1` + `instabox-token.<token>`; o streaming nunca passa por este servidor, então uma sessão de desktop custa ao host do monitor **0% de CPU extra** (verificado ao vivo: o contêiner permanece a 0% de CPU / ~12,5 MB de RSS durante uma sessão ativa de 8,5 fps; largura de banda ~6 KB/s com pouca movimentação da tela, frame completo inicial de alguns MB).
- Um alternador **somente visualização / controle** regenera o link com a flag `viewOnly` correspondente; fechar a caixa de diálogo revoga o link imediatamente. A CSP ganha apenas `connect-src wss://api.instabox.sh` — sem nenhum relaxamento de `frame-src`.

## Início rápido (Docker)

```bash
docker compose up -d --build
```
