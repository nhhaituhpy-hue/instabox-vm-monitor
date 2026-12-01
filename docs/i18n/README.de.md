<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (Deutsch)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <strong>Deutsch</strong> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

Leichtgewichtiges Go-Dashboard für Multi-Account-**instabox.sh**-VMs mit 24/7-Keep-Awake-Verwaltung und Remote-MCP-Orchestrierung.

## Funktionen

- **Einzelne schlanke Go-Binary** (`CGO_ENABLED=0`, eingebettetes Web-UI über `embed.FS`, Pure-Go-SQLite `modernc.org/sqlite`).
- **Admin-Ersteinrichtung**: Einmalige Registrierung beim ersten Start (`scrypt`, `HttpOnly`-Cookies, CSRF- & Fetch-Metadata-Schutz).
- **Multi-Account-Verwaltung & 2-Tab-VM-Erstellung**: Verknüpfen Sie Konten via AES-256-GCM-verschlüsseltem API-Key (`ibk_...`) oder erstellen Sie neue VMs direkt anhand von Live-Kontingenten, Templates/Snapshots und Ressourcenprofilen.
- **Inline-Umbenennung, bestätigtes Löschen & Raster-/Kartenansicht**: Farbige Statuspunkte (korrekte Behandlung von `runtime.ready=false` nach Snapshot-Resume), bündige Desktop-Kartenansicht, direkte Namensbearbeitung und Löschdialog mit Bestätigung.
- **Interaktives Konsolen-Terminal (`xterm.js` über WebSocket)**: Öffnet direkt im Browser ein PTY-Terminal (`xterm-256color`) für jede laufende oder pausierte VM – mit persistenten benannten Sitzungen (`main`, `dev`, `logs`, ...), Auto-Fit, Vollbild, Shell-Neustart und mobiler Schnellzugriffsleiste.
- **Pro-VM-Keep-Awake & Auto-Zyklus (`keepalive`)**: Erneuert automatisch `ibmon-keepalive`-Leases (3600 s), weckt Idle-VMs nach Cooldown, führt präventive Neustarts vor dem 8h-/`maxRunMinutes`-Limit durch und respektiert manuelle Stopps.
- **4 SVG-Aktionsbuttons mit Hover-Tooltip**: Aufwecken, Pausieren, Starten und sofortiges Stoppen über die offizielle `instabox.sh`-API.
- **Echtzeit-Laufzeituhr & Beszel-ähnliche Diagramme**: Live-Timer ab `runStartedAt`, Monatsverbrauch sowie CPU-, RAM-, Festplatten- (`/` & `/data`), Netzwerk- und Disk-I/O-Graphen (30s-Intervall, 24h-Backfill, 7 Tage Aufbewahrung).
- **Service-API-Keys (`ibmon_*`) & Remote-MCP (`/mcp`)**: Erstellen und widerrufen Sie SHA-256-gehashte Bearer-Tokens unter **Menü → API-Keys & MCP**, damit Hermes Agent oder Skripte alle VMs über 23 MCP-Tools und REST-Orchestrierung steuern können, ohne `ibk_*`-Schlüssel preiszugeben. Das Löschen von VMs per API/MCP erfordert zwingend ein 5 Minuten gültiges Einmal-Bestätigungstoken.
- **PWA & 11 Sprachen**: Google-Sans-Typografie, Hell/Dunkel/System-Design, Logo/Icons/Manifest.

### Lang laufende Jobs (Agent-Arbeit jenseits des 600-s-Exec-Limits)

- `exec_start` startet einen abgetrennten Hintergrundjob in der VM (`setsid` + `nohup`): Die Ausgabe fließt in eine Logdatei auf der VM-Festplatte, sodass Builds, Testsuiten oder Trainingsskripte stundenlang laufen können — weit über das 600-sekündige Blockierungslimit von `exec_command` hinaus. Ein optionales hartes Timeout `maxSeconds` wird innerhalb der VM erzwungen.
- `job_list` / `job_status` / `job_log` verfolgen jeden Job: Die Live-Prüfung gleicht `running` → `exited` / `failed` / `timed_out` / `killed` / `lost` mit Exit-Code, Loggröße und Log-Ende ab (in der Monitor-Datenbank gespeichert, die neuesten 200 pro Maschine).
- `job_kill` beendet die gesamte Prozessgruppe eines laufenden Jobs (`SIGTERM` → Gnadenfrist → `SIGKILL`, oder sofortiges `SIGKILL` mit `force=true`).
- REST-Gegenstücke: `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### GUI-Desktop-Steuerung (Agent-Computer-Use)

- `desktop` verwaltet den grafischen Desktop der VM (Xvfb + Xfce + Chromium + VNC): `status` → `install` (einmalige Paketinstallation) → `start` (mit konfigurierbarem Bildschirm 800–2560 × 600–1600) — plus `takeover` / `handback`, um die Kontrolle zwischen einem menschlichen Betrachter und dem Agenten zu wechseln.
- `desktop_input` injiziert Eingaben über `xdotool` (bei Bedarf automatisch installiert): Tastenkombinationen (`ctrl+l`, `alt+F4`, `Return`), Texteingabe (base64-sicher), Mausbewegung/Klick/Doppelklick/Scrollen, Cursorposition und Anzeigegeometrie. Tastenspezifikationen werden gegen eine strikte Whitelist validiert, um Shell-Injection zu blockieren.
- `desktop_screenshot` erfasst den Bildschirm als PNG via `scrot` (Fallback ImageMagick `import`), base64-kodiert zurückgegeben mit Anzeigegeometrie; die REST-Variante `GET .../desktop/screenshot?format=png` streamt rohe PNG-Bytes.
- `desktop_link` erstellt einen kurzlebigen Browser-Viewer-Link (`<dashboard>/desktop/{id}#token=...`, standardmäßig nur Ansicht, TTL 60–86400 s), damit ein Mensch zuschauen oder übernehmen kann, und `action=revoke` beendet alle offenen Sitzungen.
- REST-Gegenstücke: `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

### Natives Desktop-Streaming im Dashboard (ohne iframe)

- Jede Maschinenkarte trägt neben dem Terminal-Button einen Desktop-Bildschirm-Button. Beim Öffnen wird der Desktop bei Bedarf gestartet, ein 1-stündiger Stream-Link erstellt und der Framebuffer **direkt in ein Canvas** gerendert — mit dem mitgelieferten [noVNC](https://github.com/novnc/noVNC)-RFB-Client, ohne iframe, ohne externe Seite und RAM-schonend (~10 MB JS-Heap im Viewer-Tab, gemessen).
- Der WebSocket spricht RFB/VNC direkt mit `wss://api.instabox.sh/v1/machines/{id}/vnc` über die Subprotokolle `instabox-desktop.v1` + `instabox-token.<token>`; der Stream läuft nie über diesen Server, sodass eine Desktop-Sitzung den Monitor-Host **0% zusätzliche CPU** kostet (live verifiziert: Container bleibt bei 0% CPU / ~12,5 MB RSS während einer aktiven 8,5-fps-Sitzung; Bandbreite ~6 KB/s bei geringer Bildschirmaktivität, erstes Vollbild einige MB).
- Ein **Nur-Ansicht- / Steuerungs**-Umschalter erstellt den Link mit der passenden `viewOnly`-Flag neu; beim Schließen des Dialogs wird der Link sofort widerrufen. Die CSP erhält nur `connect-src wss://api.instabox.sh` — keine `frame-src`-Lockerung.

## Schnellstart (Docker)

```bash
docker compose up -d --build
```
