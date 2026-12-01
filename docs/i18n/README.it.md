<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (Italiano)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <strong>Italiano</strong> · <a href="README.ru.md">Русский</a>
</p>

Console leggera in Go e Web moderno per il monitoraggio multi-account delle VM **instabox.sh**, gestione Keep-awake 24/7 e orchestrazione via MCP remoto.

## Funzionalità

- **Binario Go leggero e autonomo** (`CGO_ENABLED=0`, `embed.FS`, SQLite in pure Go `modernc.org/sqlite`).
- **Configurazione admin al primo accesso**: creazione bloccata dopo il primo amministratore (`scrypt`, cookie `HttpOnly`, protezione CSRF e Fetch Metadata).
- **Gestione multi-account & Aggiungi Macchina a 2 schede**: collega più chiavi API `ibk_...` cifrate con AES-256-GCM o crea nuove VM scegliendo account disponibili, template/snapshot, specifiche e limiti.
- **Rinomina inline, eliminazione confermata e vista Griglia/Schede**: indicatori di stato in tempo reale (gestione accurata di `runtime.ready=false` dopo resume), schede desktop allineate, modifica diretta del nome e finestra di conferma prima dell’eliminazione.
- **Console Terminale Interattiva (`xterm.js` su WebSocket)**: apri un terminale PTY (`xterm-256color`) nel browser per ogni VM attiva o in pausa, con sessioni persistenti con nome (`main`, `dev`, `logs`, ...), ridimensionamento automatico, schermo intero, riavvio shell e barra tasti rapidi per mobile.
- **Keep-awake per singola VM (`keepalive`)**: rinnovo automatico del lease `ibmon-keepalive` (3600 s), risveglio da sospensione automatica dopo cooldown, riavvio preventivo prima del limite 8 h / `maxRunMinutes` e rispetto degli arresti manuali.
- **4 pulsanti SVG con tooltip al passaggio del mouse**: Risveglia, Sospendi, Avvia e Arresta immediatamente tramite API ufficiale `instabox.sh`.
- **Orologio in tempo reale & grafici stile Beszel**: timer basato su `runStartedAt`, ore mensili e grafici CPU, RAM, Disco (`/` e `/data`), Rete e I/O disco (polling 30 s, backfill 24 h, retention 7 giorni).
- **API Key di servizio (`ibmon_*`) & MCP Remoto (`/mcp`)**: crea e revoca token Bearer con hash SHA-256 da **Menu → API Key & MCP** per consentire ad Hermes Agent o script di gestire tutte le VM (23 tool MCP e REST API) senza esporre le chiavi `ibk_*`. L’eliminazione di una VM via API/MCP richiede un token di conferma monouso valido 5 minuti.
- **PWA & 11 lingue**: font Google Sans, tema Chiaro/Scuro/Sistema, icone e manifest web.

### Job a lunga durata (lavoro dell'agent oltre il limite di 600 s di exec)

- `exec_start` avvia un job in background distaccato dentro la VM (`setsid` + `nohup`): l'output fluisce in un file di log sul disco della VM, così build, suite di test o script di training possono girare per ore — ben oltre il limite bloccante di 600 secondi di `exec_command`. Un timeout rigido opzionale `maxSeconds` è applicato dentro la VM.
- `job_list` / `job_status` / `job_log` tracciano ogni job: la sonda live riconcilia `running` → `exited` / `failed` / `timed_out` / `killed` / `lost` con codice di uscita, dimensione del log e coda del log (conservati nel DB del monitor, gli ultimi 200 per macchina).
- `job_kill` termina l'intero gruppo di processi di un job in esecuzione (`SIGTERM` → grazia → `SIGKILL`, oppure `SIGKILL` immediato con `force=true`).
- Controparti REST: `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### Controllo del desktop GUI (computer-use dell'agent)

- `desktop` gestisce il desktop grafico della VM (Xvfb + Xfce + Chromium + VNC): `status` → `install` (installazione una tantum dei pacchetti) → `start` (con schermo configurabile 800–2560 × 600–1600) — più `takeover` / `handback` per spostare il controllo tra un osservatore umano e l'agent.
- `desktop_input` inietta input tramite `xdotool` (installato automaticamente se mancante): combinazioni di tasti (`ctrl+l`, `alt+F4`, `Return`), digitazione di testo (sicura in base64), movimento/click/doppio click/scroll del mouse, posizione del cursore e geometria del display. Le specifiche dei tasti sono validate contro una whitelist rigida per bloccare shell injection.
- `desktop_screenshot` cattura lo schermo in PNG via `scrot` (fallback ImageMagick `import`), restituito codificato in base64 con la geometria del display; la variante REST `GET .../desktop/screenshot?format=png` trasmette i byte PNG grezzi.
- `desktop_link` genera un link viewer per browser a breve durata (`<dashboard>/desktop/{id}#token=...`, solo visualizzazione di default, TTL 60–86400 s) così un umano può osservare o prendere il controllo, e `action=revoke` chiude tutte le sessioni aperte.
- Controparti REST: `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

### Streaming nativo del desktop nella dashboard (senza iframe)

- Ogni scheda macchina ha un pulsante per lo schermo del desktop accanto al pulsante del terminale. Aprendolo, il desktop viene avviato se necessario, viene generato un link di streaming di 1 ora e il framebuffer viene renderizzato **direttamente in un canvas** con il client RFB [noVNC](https://github.com/novnc/noVNC) incluso nel progetto — senza iframe, senza pagina esterna e leggero sulla RAM (~10 MB di heap JS nella scheda del viewer, misurato).
- Il WebSocket parla RFB/VNC direttamente con `wss://api.instabox.sh/v1/machines/{id}/vnc` usando i subprotocolli `instabox-desktop.v1` + `instabox-token.<token>`; lo stream non transita mai da questo server, quindi una sessione desktop costa all'host del monitor **0% di CPU extra** (verificato dal vivo: il container resta a 0% CPU / ~12,5 MB RSS durante una sessione attiva a 8,5 fps; banda ~6 KB/s con lievi cambiamenti dello schermo, frame completo iniziale di pochi MB).
- Un toggle **solo visualizzazione / controllo** rigenera il link con il flag `viewOnly` corrispondente; chiudendo la finestra di dialogo il link viene revocato immediatamente. La CSP guadagna solo `connect-src wss://api.instabox.sh` — nessuna attenuazione di `frame-src`.

## Avvio rapido (Docker)

```bash
docker compose up -d --build
```
