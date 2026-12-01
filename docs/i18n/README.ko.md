<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (한국어)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <strong>한국어</strong> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

멀티 계정 **instabox.sh** 클라우드 VM을 모니터링하고 24시간 절전 방지 및 원격 MCP 오케스트레이션까지 지원하는 경량 Go 웹 콘솔입니다.

## 주요 기능

- **경량 단일 Go 바이너리**: `CGO_ENABLED=0` 순수 Go + 내장 웹 자산(`embed.FS`) + SQLite(`modernc.org/sqlite`).
- **최초 관리자 계정 설정**: 첫 실행 시 관리자 계정을 한 번만 생성하도록 잠금(`scrypt`, `HttpOnly` 쿠키, CSRF 및 Fetch Metadata 방어).
- **다중 계정 관리 및 2탭 머신 추가**: 여러 `instabox.sh` API 키(`ibk_...`, AES-256-GCM 암호화 저장)를 연결하거나, 사용 가능한 할당량을 확인해 템플릿/스냅샷으로 새 VM을 즉시 생성합니다.
- **인라인 이름 변경, 확인 후 삭제 및 정렬된 카드/그리드 보기**: 상태별 색상 표시기(스냅샷 재개 후 `runtime.ready=false` 상태도 정확히 처리), 카드 내 이름 변경 및 삭제 확인 모달을 제공합니다.
- **대화형 콘솔 터미널 (`xterm.js` + WebSocket)**: 실행 중이거나 절전 상태인 각 VM에 브라우저에서 바로 PTY(`xterm-256color`) 터미널 창을 열어 영구 세션(`main`, `dev`, `logs` 등), 자동 크기 맞춤, 전체 화면, 셸 재시작, 모바일 퀵키 바를 사용할 수 있습니다.
- **VM별 절전 방지 및 자동 재시작(`keepalive`)**: `ibmon-keepalive` 임대를 3600초 주기로 갱신하고 유휴 정지 시 자동 기동하며 8시간/`maxRunMinutes` 한도 전 선제적 재시작을 수행합니다(수동 중지는 유지).
- **SVG 아이콘 전용 4개 제어 버튼**: 호버 시 툴팁 표시 — 깨우기(`wake`/`resume`), 일시중지(`suspend`), 시작(`start`), 즉시 중지(`stop`).
- **실시간 가동 시계 & Beszel 스타일 차트**: `runStartedAt` 기반 실시간 타이머, 월간 누적 시간, CPU/RAM/디스크(`/`, `/data`), 네트워크, 디스크 I/O 그래프(30초 수집, 24시간 백필, 7일 보관).
- **서비스 API 키(`ibmon_*`) 및 원격 MCP(`/mcp`)**: **메뉴 → API 키 & MCP**에서 SHA-256 해시 기반 Bearer 토큰을 발급·폐기하여 Hermes Agent 또는 스크립트가 원본 `ibk_*` 키 노출 없이 모든 VM을 제어할 수 있습니다(23개 MCP 도구 + REST API 제공, 머신 삭제는 5분 유효 1회용 확인 토큰으로 2단계 확인 필수).
- **Modern Web & PWA**: Google Sans 폰트, 라이트/다크/시스템 테마, 로고/아이콘/매니페스트 및 11개 언어 지원.

## Hermes Agent 연결 (원격 MCP)

1. 웹 대시보드에 로그인하고 **메뉴 → API 키 & MCP**를 열어 새 API 키를 생성합니다(원시 `ibmon_...` 토큰은 한 번만 표시됩니다).
2. Streamable HTTP MCP 서버를 `~/.hermes/config.yaml`에 추가합니다(토큰은 `~/.hermes/.env`에 `MCP_INSTABOX_API_KEY`로 저장):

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

3. `/reload-mcp`를 실행합니다(또는 `hermes mcp test instabox`). 총 23개 MCP 도구: `list_fleet`, `get_account_options`, `create_machine`(`deleteAfterSeconds`/`archiveSeconds` 지원), `control_machine`(라이프사이클 + 이름 변경 + 리사이즈 + 유휴/최대 실행), `control_ci_box`(일회용 CI 박스 start/status/stop — 아래 참조), `fork_machine`, `delete_machine` *(2단계 확인 게이트 적용)*, `exec_command`, `read_files`, `write_file`, `manage_ports`, `inspect_machine`, `manage_snapshots`, `get_operation` — 여기에 장기 실행 작업(`exec_start`, `job_list`, `job_status`, `job_log`, `job_kill`)과 GUI 데스크톱 제어(`desktop`, `desktop_input`, `desktop_screenshot`, `desktop_link`)가 포함됩니다. 전체 에이전트 사용 가이드는 [docs/MCP-AGENT-GUIDE.md](../MCP-AGENT-GUIDE.md)를 참조하세요.

### 장기 실행 작업(`exec_command`의 600초 제한을 넘는 에이전트 작업)

- `exec_start`는 VM 안에서 분리된 백그라운드 작업을 시작합니다(`setsid` + `nohup`). 출력은 VM 디스크의 로그 파일로 스트리밍되므로 빌드, 테스트 스위트, 학습 스크립트가 `exec_command`의 600초 블로킹 제한을 훨씬 넘어 몇 시간 동안 실행될 수 있습니다. 선택적 `maxSeconds` 하드 타임아웃은 VM 내부에서 강제됩니다.
- `job_list` / `job_status` / `job_log`로 모든 작업을 추적합니다: 라이브 프로브가 `running` 상태를 `exited` / `failed` / `timed_out` / `killed` / `lost`로 정합화하고 종료 코드, 로그 크기, 로그 테일을 제공합니다(모니터 DB에 보관, 머신당 최신 200건).
- `job_kill`은 실행 중인 작업의 전체 프로세스 그룹을 종료합니다(`SIGTERM` → 유예 → `SIGKILL`, 또는 `force=true`로 즉시 `SIGKILL`).
- REST 미러: `POST/GET /api/machines/{accountId}/{machineId}/jobs`, `GET .../jobs/{jobId}`, `GET .../jobs/{jobId}/log`, `POST .../jobs/{jobId}/kill`.

### GUI 데스크톱 제어(에이전트 computer-use)

- `desktop`은 VM의 그래픽 데스크톱(Xvfb + Xfce + Chromium + VNC)을 관리합니다: `status` → `install`(일회성 패키지 설치) → `start`(800–2560 × 600–1600 화면 크기 설정 가능) — plus `takeover` / `handback`으로 사람 뷰어와 에이전트 간 제어권을 전환할 수 있습니다.
- `desktop_input`은 `xdotool`(없으면 자동 설치)을 통해 입력을 주입합니다: 키 조합(`ctrl+l`, `alt+F4`, `Return`), 텍스트 입력(base64 안전), 마우스 이동/클릭/더블클릭/스크롤, 커서 위치, 디스플레이 geometry. 키 지정은 엄격한 화이트리스트로 검증해 셸 인젝션을 차단합니다.
- `desktop_screenshot`은 `scrot`으로 화면을 PNG로 캡처하고(폴백: ImageMagick `import`) 디스플레이 geometry와 함께 base64로 인코딩해 반환합니다. REST 변형 `GET .../desktop/screenshot?format=png`는 raw PNG 바이트를 스트리밍합니다.
- `desktop_link`는 단기 브라우저 뷰어 링크(`<dashboard>/desktop/{id}#token=...`, 기본은 보기 전용, TTL 60–86400초)를 발급해 사람이 지켜보거나 제어를 넘겨받을 수 있게 하고, `action=revoke`는 열린 모든 세션을 종료합니다.
- REST 미러: `POST .../desktop`, `POST .../desktop/input`, `GET .../desktop/screenshot`, `POST/DELETE .../desktop/link`.

### 대시보드의 네이티브 데스크톱 스트리밍(iframe 없음)

- 각 머신 카드에는 터미널 버튼 옆에 데스크톱 화면 버튼이 있습니다. 열면 필요 시 데스크톱을 시작하고, 1시간짜리 스트림 링크를 발급하며, vendored [noVNC](https://github.com/novnc/noVNC) RFB 클라이언트로 프레임버퍼를 **캔버스에 직접 렌더링**합니다 — iframe 없이, 외부 페이지 없이, RAM 부담도 가볍습니다(뷰어 탭 JS 힙 약 10 MB, 측정치).
- WebSocket은 `instabox-desktop.v1` + `instabox-token.<token>` 서브프로토콜을 사용해 `wss://api.instabox.sh/v1/machines/{id}/vnc`로 RFB/VNC를 직접 주고받습니다. 스트림이 이 서버를 거치지 않으므로 데스크톱 세션은 모니터 호스트에 **0% 추가 CPU**만 발생시킵니다(실측 검증: 8.5 fps 활성 세션 중에도 컨테이너가 0% CPU / 약 12.5 MB RSS 유지. 가벼운 화면 변화 시 대역폭 약 6 KB/s, 첫 전체 프레임은 몇 MB).
- **보기 전용 / 제어** 토글은 해당 `viewOnly` 플래그로 링크를 다시 발급하고, 다이얼로그를 닫으면 링크가 즉시 폐기됩니다. CSP에는 `connect-src wss://api.instabox.sh`만 추가됩니다 — `frame-src` 완화 없음.

## 빠른 시작 (Docker)

```bash
docker compose up -d --build
```
