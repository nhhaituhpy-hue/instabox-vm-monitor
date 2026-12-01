<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (Français)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <strong>Français</strong> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

Console légère en Go et Web moderne pour superviser, maintenir éveillées et orchestrer via MCP distant vos machines virtuelles **instabox.sh** multi-comptes.

## Fonctionnalités

- **Binaire Go unique et léger** (`CGO_ENABLED=0`, `embed.FS`, SQLite pur Go `modernc.org/sqlite`).
- **Configuration admin initiale** : création unique de l’administrateur au premier lancement (`scrypt`, cookie `HttpOnly`, protection CSRF et Fetch Metadata).
- **Multi-comptes & Ajout de machine en 2 onglets** : associez plusieurs comptes (`ibk_...`, chiffrés en AES-256-GCM) ou créez de nouvelles VM directement selon la capacité et les quotas disponibles (modèle/snapshot, vCPU/RAM, mise en veille, durée maximale).
- **Renommage en ligne, suppression confirmée & vues Grille/Cartes** : pastilles d’état en temps réel (gérant correctement `runtime.ready=false` après reprise de snapshot), cartes alignées sur écran large, renommage direct et confirmation obligatoire avant suppression.
- **Console Terminal interactive (`xterm.js` via WebSocket)** : ouvrez un terminal PTY (`xterm-256color`) directement dans le navigateur pour chaque VM active ou en veille, avec sessions persistantes nommées (`main`, `dev`, `logs`…), redimensionnement automatique, plein écran, redémarrage du shell et barre de raccourcis mobile via proxy Go sécurisé.
- **Maintien éveillé par VM (`keepalive`)** : renouvellement automatique du bail `ibmon-keepalive` (3600 s), réveil après veille automatique, redémarrage préventif avant la limite 8 h / `maxRunMinutes` et respect strict des arrêts manuels.
- **4 boutons SVG avec infobulle au survol** : Réveiller, Mettre en pause, Démarrer et Arrêter immédiatement via l’API officielle `instabox.sh`.
- **Chronomètre en direct & graphiques façon Beszel** : compteur `runStartedAt`, cumul mensuel et graphiques CPU, RAM, Disque (`/` et `/data`), Réseau et E/S Disque (collecte 30 s, rattrapage 24 h, rétention 7 jours).
- **Clés API de service (`ibmon_*`) & MCP distant (`/mcp`)** : générez et révoquez des jetons Bearer hachés SHA-256 depuis **Menu → Clés API & MCP** pour permettre à Hermes Agent ou vos scripts de piloter toutes vos VM (23 outils MCP et endpoints REST d’orchestration) sans jamais exposer les clés `ibk_*` d’origine. La suppression d’une VM via API/MCP exige un jeton de confirmation à usage unique (5 min) après accord de l’utilisateur.
- **PWA & 11 langues** : typographie Google Sans, thème Clair/Sombre/Système, manifeste et icônes SVG/PNG.

### Tâches longues (travaux d’agent au-delà de la limite de 600 s d’exécution)

- `exec_start` lance une tâche d’arrière-plan détachée dans la VM (`setsid` + `nohup`) : la sortie est dirigée vers un fichier journal sur le disque de la VM, ce qui permet à des compilations, suites de tests ou scripts d’entraînement de tourner pendant des heures — bien au-delà de la limite bloquante de 600 secondes d’`exec_command`. Un délai maximal optionnel `maxSeconds` est appliqué à l’intérieur de la VM.
- `job_list` / `job_status` / `job_log` suivent chaque tâche : une sonde en direct réconcilie l’état `running` → `exited` / `failed` / `timed_out` / `killed` / `lost` avec le code de sortie, la taille du journal et sa fin (conservés dans la base du monitor, les 200 plus récents par machine).
- `job_kill` termine tout le groupe de processus d’une tâche en cours (`SIGTERM` → grâce → `SIGKILL`, ou `SIGKILL` immédiat avec `force=true`).
- Équivalents REST : `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### Contrôle du bureau graphique (computer-use pour l’agent)

- `desktop` gère le bureau graphique de la VM (Xvfb + Xfce + Chromium + VNC) : `status` → `install` (installation unique des paquets) → `start` (avec écran configurable de 800–2560 × 600–1600) — plus `takeover` / `handback` pour transférer le contrôle entre un observateur humain et l’agent.
- `desktop_input` injecte des entrées via `xdotool` (installé automatiquement si absent) : combinaisons de touches (`ctrl+l`, `alt+F4`, `Return`), saisie de texte (sûre en base64), déplacement/clic/double-clic/défilement de la souris, position du curseur et géométrie de l’écran. Les spécifications de touches sont validées contre une liste blanche stricte pour bloquer l’injection de shell.
- `desktop_screenshot` capture l’écran en PNG via `scrot` (repli sur `import` d’ImageMagick), renvoyé encodé en base64 avec la géométrie de l’écran ; la variante REST `GET .../desktop/screenshot?format=png` diffuse les octets PNG bruts.
- `desktop_link` crée un lien de visualisation dans le navigateur à durée limitée (`<dashboard>/desktop/{id}#token=...`, en lecture seule par défaut, TTL de 60 à 86400 s) pour qu’un humain puisse observer ou prendre le contrôle, et `action=revoke` met fin à toutes les sessions ouvertes.
- Équivalents REST : `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

## Démarrage rapide (Docker)

```bash
docker compose up -d --build
```
