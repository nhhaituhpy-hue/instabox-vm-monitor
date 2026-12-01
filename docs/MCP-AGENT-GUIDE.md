# MCP Agent Guide — instabox-vm-monitor

How any AI agent should use this MCP server: authentication, the 23 tools, proven workflows, and hard-won pitfalls. Read fully before your first mutation.

## 1. What this server is

A control plane for [instabox.sh](https://instabox.sh) sandboxes across many accounts: fleet inventory, lifecycle, in-guest execution, file transfer, long-running background jobs, GUI desktop control, ports, and snapshots — plus a web dashboard with telemetry, an interactive terminal, and native desktop streaming.

- **MCP transport**: Streamable HTTP at `POST/GET/DELETE /mcp` on the monitor host.
- **Auth**: `Authorization: Bearer ibmon_...` or `X-API-Key: ibmon_...` header. Keys are created in the dashboard (Menu → API Keys & MCP) and shown once. Without a key every MCP/REST call returns 401.
- **REST mirror**: nearly every MCP tool has a REST equivalent under `/api/machines/{accountId}/{machineId}/...` for scripts that cannot speak MCP.

## 2. Tool inventory (23)

Fleet & accounts: `list_fleet`, `get_account_options`, `inspect_machine`, `get_operation`.
Lifecycle: `create_machine`, `control_machine` (wake/start/stop/suspend/resume, rename, resize, idle/max-run), `control_ci_box`, `fork_machine`, `delete_machine` (2-step confirmation).
In-guest work: `exec_command`, `read_files`, `write_file`.
Long-running jobs: `exec_start`, `job_list`, `job_status`, `job_log`, `job_kill`.
GUI desktop: `desktop`, `desktop_input`, `desktop_screenshot`, `desktop_link`.
Networking & state: `manage_ports`, `manage_snapshots`.

## 3. Verified behavior (live-tested 2026-12-01)

These were exercised end-to-end against real boxes, not just unit tests:

- Background jobs survive the 600 s `/exec` cap: completion reconciles to `exited` with correct exit code, `maxSeconds` enforces a hard in-VM timeout (`timed_out`, exit 124), `job_kill` SIGTERMs the whole process group (reconciles `killed`, exit 143).
- Desktop on a box: `status → start` yields `running: true, controller: agent`; `desktop_input` key chords physically open applications (ctrl+alt+t opened terminals); screenshots are real PNGs.
- `desktop_link` mints `https://dashboard.instabox.sh/desktop/{machineId}#token=...`; the viewer page is iframe-embeddable (`frame-ancestors *`), but the built-in dashboard streaming (noVNC) is lighter.
- Desktop streaming costs the monitor host nothing (0% CPU) because RFB flows browser ↔ instabox directly.

## 4. Workflows

### 4.1 One-shot command (blocking ≤600 s)

```
exec_command(machineId, cmd="go build ./...", cwd="/data/work", timeoutSeconds=300)
```
Returns stdout/stderr/exitCode when the command finishes. Use for anything under ~5 minutes.

### 4.2 Long job (minutes to hours)

```
exec_start(machineId, command="npm test && npm run build", envs={"CI":"1"}, maxSeconds=3600)
→ job_id, pid, logFile
job_status(machineId, jobId)   # poll; status reconciles itself
job_log(machineId, jobId)      # tail while running
job_kill(machineId, jobId)     # if needed
```
Job state lives in `$HOME/.ibmon/jobs/<jobId>/` inside the VM (`run.sh`, `output.log`, `exit` marker). Jobs keep running even if the VM goes idle; a VM **suspend mid-job** loses the process and reconciles as `lost`.

### 4.3 Computer-use (GUI)

```
desktop(machineId, action="status")       # installed? running? controller?
desktop(machineId, action="start")        # width/height optional (1280×800 default)
desktop_screenshot(machineId)             # PNG base64 — always verify before acting
desktop_input(machineId, action="type", text="...")   # base64-safe, use for exact text
desktop_input(machineId, action="key", key="ctrl+alt+t")  # chords; whitelist-validated
desktop_input(machineId, action="click", x=640, y=400)
desktop_link(machineId, ttlSeconds=3600, viewOnly=true)   # let a human watch
```
Discipline: screenshot before and after every input batch; never trust coordinates blindly — read geometry with `desktop_input(action="geometry")` first.

### 4.4 CI loop on the disposable box

`control_ci_box(action="start")` → reuse the same box across iterations (repeat rounds ~18 s vs ~110 s cold) → `control_ci_box(action="stop")` deletes it permanently. File transfer uses the upstream `instabox` CLI (`instabox cp`/`ssh`), not this API. `scripts/ci-run.sh` automates the whole loop.

## 5. Pitfalls (each cost real debugging time)

1. **Files API requires absolute paths.** `$HOME/...` as a literal is rejected with "path must be absolute". The server resolves `$HOME` for you in job paths, but if you write files yourself use `/data/home/...` or resolve first.
2. **Never quote `$HOME` in single quotes** inside shell commands you build — it will not expand. Use `"$HOME"/...` unquoted or resolve it first.
3. **`exec_command` blocks until the command exits** (max 600 s) — do not launch servers or long builds with it; use `exec_start`.
4. **Machines that are stopped cannot exec.** `wake` ≠ `start`: a `stopped` machine needs `start`; only `idle`/paused machines wake. Check state via `list_fleet`/`inspect_machine` first.
5. **Desktop lives on display `:1`**, not `:0`. The server handles this for you; do not hardcode `:0` in guest commands.
6. **`desktop_input` key specs are whitelist-validated** (`^[A-Za-z0-9_+ -]+$`, e.g. `ctrl+shift+p`); anything else is rejected before reaching the VM — this is deliberate injection protection.
7. **Typing text goes through base64 decode inside the VM** — newlines and unicode are safe; do not pre-escape or pre-encode.
8. **A view-only stream link drops all input** server-side. If input does nothing in a shared session, check `viewOnly`.
9. **Token probe desync**: reading the RFB banner with a raw probe WebSocket before noVNC connects breaks that machine's stream for a few seconds; use `desktop/stream/state` (unauthenticated state check with `X-Desktop-Token`) instead of opening test sockets.
10. **Jobs DB keeps the newest 200 per machine**; older records are pruned.
11. **Deletion is destructive and irreversible** — `delete_machine` requires two-step confirmation for a reason; CI boxes evaporate root *and* `/data`.

## 6. REST quick reference

| MCP tool | REST |
|---|---|
| `exec_command` | `POST /api/machines/{a}/{m}/exec` |
| `exec_start` | `POST /api/machines/{a}/{m}/jobs` |
| `job_list` | `GET /api/machines/{a}/{m}/jobs` |
| `job_status` | `GET /api/machines/{a}/{m}/jobs/{jobId}` |
| `job_log` | `GET /api/machines/{a}/{m}/jobs/{jobId}/log` |
| `job_kill` | `POST /api/machines/{a}/{m}/jobs/{jobId}/kill` |
| `desktop` | `POST /api/machines/{a}/{m}/desktop` |
| `desktop_input` | `POST /api/machines/{a}/{m}/desktop/input` |
| `desktop_screenshot` | `GET /api/machines/{a}/{m}/desktop/screenshot` (`?format=png` for raw bytes) |
| `desktop_link` | `POST`/`DELETE /api/machines/{a}/{m}/desktop/link` |
| `read_files`/`write_file` | `GET`/`PUT /api/machines/{a}/{m}/files` |
| `control_machine` actions | `POST /api/machines/{a}/{m}/actions/{wake,start,stop,suspend,resume}` |

Read endpoints only need the key; mutation endpoints additionally enforce CSRF for browser sessions (API-key clients are exempt).

## 7. Security model worth knowing

- API keys are stored **SHA256-hashed** — a leaked DB does not leak keys. Raw keys are shown once at creation.
- Keys currently have **no scope or expiry**: any key holder gets full fleet control. Create purpose-specific keys, name them clearly, and delete them when the task ends.
- Stream links are single-machine, TTL-bound (60–86400 s), revocable, and view-only by default — prefer them over sharing API keys with humans.
