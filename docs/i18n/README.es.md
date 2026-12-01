<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (Español)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <strong>Español</strong> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

Consola ligera en Go y Web moderna para supervisar, mantener activas 24/7 y orquestar mediante MCP remoto máquinas virtuales **instabox.sh** multicuenta.

## Características

- **Binario único y ligero en Go** (`CGO_ENABLED=0`, UI integrada con `embed.FS` y SQLite `modernc.org/sqlite`).
- **Configuración inicial de administrador**: bloqueo tras el primer registro (`scrypt`, cookie `HttpOnly`, protección CSRF y Fetch Metadata).
- **Múltiples cuentas y modal Añadir máquina en 2 pestañas**: vincula varias API Keys `ibk_...` cifradas con AES-256-GCM o crea nuevas VM directamente consultando cuotas, plantillas/snapshots, especificaciones y política de inactividad.
- **Renombrado directo, eliminación confirmada y vistas Cuadrícula/Tarjetas**: indicadores de estado en vivo (manejando correctamente `runtime.ready=false` tras reanudación), tarjetas alineadas en escritorio, edición en línea del nombre y diálogo de confirmación antes de eliminar.
- **Terminal de consola interactiva (`xterm.js` por WebSocket)**: abre una terminal PTY (`xterm-256color`) directa en el navegador para cada VM activa o en pausa inactiva, con sesiones persistentes con nombre (`main`, `dev`, `logs`, ...), ajuste automático, pantalla completa, reinicio de shell y barra de teclas rápidas móvil.
- **Antisuspensión por VM (`keepalive`)**: renovación automática del lease `ibmon-keepalive` (3600 s), reactivación tras pausa por inactividad, reinicio preventivo antes del límite de 8 h / `maxRunMinutes` y respeto por las paradas manuales.
- **4 botones SVG con descripción al pasar el cursor**: Despertar, Pausar, Iniciar y Detener inmediatamente mediante la API oficial de `instabox.sh`.
- **Reloj en vivo y gráficos estilo Beszel**: contador desde `runStartedAt`, uso mensual y gráficos interactivos de CPU, RAM, Disco (`/` y `/data`), Red y E/S de disco (sondeo cada 30 s, relleno de 24 h, retención 7 días).
- **Claves API de servicio (`ibmon_*`) y MCP remoto (`/mcp`)**: crea y revoca tokens Bearer con hash SHA-256 en **Menú → Claves API y MCP** para que Hermes Agent o tus scripts controlen las VM (23 herramientas MCP + API REST de orquestación) sin exponer las claves `ibk_*`. La eliminación mediante API/MCP exige confirmación explícita con token de un solo uso (5 min).
- **PWA y 11 idiomas**: tipografía Google Sans, tema Claro/Oscuro/Sistema, iconos y manifiesto web.

## Conexión de Hermes Agent (MCP remoto)

1. Inicia sesión en el panel web, abre **Menú → Claves API y MCP** y crea una nueva clave API (el token bruto `ibmon_...` se muestra solo una vez).
2. Añade el servidor MCP Streamable HTTP a `~/.hermes/config.yaml` (guardando el token en `~/.hermes/.env` como `MCP_INSTABOX_API_KEY`):

```yaml
mcp_servers:
  instabox:
    url: "https://your-monitor-host/mcp"
    headers:
      Authorization: "Bearer ${MCP_INSTABOX_API_KEY}"
    timeout: 620
    connect_timeout: 60
    enabled: true
```

3. Ejecuta `/reload-mcp` (o `hermes mcp test instabox`). Las 23 herramientas MCP: `list_fleet`, `get_account_options`, `create_machine` (con `deleteAfterSeconds`/`archiveSeconds`), `control_machine` (ciclo de vida + renombrado + redimensión + inactividad/ejecución máx.), `control_ci_box` (start/status/stop del box CI desechable — ver más abajo), `fork_machine`, `delete_machine` *(con confirmación en 2 pasos)*, `exec_command`, `read_files`, `write_file`, `manage_ports`, `inspect_machine`, `manage_snapshots`, `get_operation` — más los trabajos de larga duración (`exec_start`, `job_list`, `job_status`, `job_log`, `job_kill`) y el control del escritorio gráfico (`desktop`, `desktop_input`, `desktop_screenshot`, `desktop_link`). Consulta [docs/MCP-AGENT-GUIDE.md](../MCP-AGENT-GUIDE.md) para la guía completa de uso para agentes.

### Trabajos de larga duración (trabajo del agente más allá del límite de 600 s de ejecución)

- `exec_start` lanza un trabajo en segundo plano desacoplado dentro de la VM (`setsid` + `nohup`): la salida fluye hacia un archivo de registro en el disco de la VM, por lo que compilaciones, suites de pruebas o scripts de entrenamiento pueden ejecutarse durante horas — mucho más allá del límite bloqueante de 600 segundos de `exec_command`. Un tiempo máximo opcional `maxSeconds` se aplica dentro de la VM.
- `job_list` / `job_status` / `job_log` rastrean cada trabajo: un sondeo en vivo reconcilia `running` → `exited` / `failed` / `timed_out` / `killed` / `lost` con el código de salida, el tamaño del registro y su cola (guardados en la base de datos del monitor, los 200 más recientes por máquina).
- `job_kill` termina todo el grupo de procesos de un trabajo en ejecución (`SIGTERM` → gracia → `SIGKILL`, o `SIGKILL` inmediato con `force=true`).
- Equivalentes REST: `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### Control del escritorio gráfico (computer-use del agente)

- `desktop` gestiona el escritorio gráfico de la VM (Xvfb + Xfce + Chromium + VNC): `status` → `install` (instalación única de paquetes) → `start` (con pantalla configurable de 800–2560 × 600–1600) — además de `takeover` / `handback` para transferir el control entre un observador humano y el agente.
- `desktop_input` inyecta entradas mediante `xdotool` (instalado automáticamente si falta): combinaciones de teclas (`ctrl+l`, `alt+F4`, `Return`), escritura de texto (segura en base64), movimiento/clic/doble clic/desplazamiento del ratón, posición del cursor y geometría de la pantalla. Las especificaciones de teclas se validan contra una lista blanca estricta para bloquear la inyección de shell.
- `desktop_screenshot` captura la pantalla como PNG vía `scrot` (respaldo con `import` de ImageMagick), devuelta codificada en base64 con la geometría de la pantalla; la variante REST `GET .../desktop/screenshot?format=png` transmite los bytes PNG en bruto.
- `desktop_link` genera un enlace de visualización en el navegador de corta duración (`<dashboard>/desktop/{id}#token=...`, solo lectura por defecto, TTL de 60–86400 s) para que un humano pueda observar o tomar el control, y `action=revoke` cierra todas las sesiones abiertas.
- Equivalentes REST: `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

### Streaming nativo del escritorio en el panel (sin iframe)

- Cada tarjeta de máquina lleva un botón de pantalla-escritorio junto al botón de terminal. Abrirlo inicia el escritorio si es necesario, genera un enlace de streaming de 1 hora y renderiza el framebuffer **directamente en un canvas** con el cliente RFB de [noVNC](https://github.com/novnc/noVNC) integrado — sin iframe, sin página externa y ligero en RAM (~10 MB de heap JS en la pestaña del visor, medido).
- El WebSocket habla RFB/VNC directamente con `wss://api.instabox.sh/v1/machines/{id}/vnc` usando los subprotocolos `instabox-desktop.v1` + `instabox-token.<token>`; el flujo nunca transita por este servidor, por lo que una sesión de escritorio cuesta al host del monitor **0 % de CPU extra** (verificado en vivo: el contenedor se mantiene en 0 % CPU / ~12,5 MB RSS durante una sesión activa de 8,5 fps; ancho de banda ~6 KB/s con cambios leves de pantalla, primer frame completo de unos pocos MB).
- Un interruptor **solo lectura / control** regenera el enlace con el flag `viewOnly` correspondiente; cerrar el diálogo revoca el enlace de inmediato. La CSP solo gana `connect-src wss://api.instabox.sh` — sin relajar `frame-src`.

## Inicio rápido (Docker)

```bash
docker compose up -d --build
```
