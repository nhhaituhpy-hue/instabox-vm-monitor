<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (中文)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <strong>中文</strong> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

面向多账户 **instabox.sh** 云端沙箱的轻量级 Go 监控、7×24 防休眠保活与远程 MCP 编排控制面板，采用单二进制部署与内嵌现代 Web 界面。

## 核心特性

- **轻量 Go 单二进制架构**：纯 Go (`CGO_ENABLED=0`)，通过 `embed.FS` 内嵌前端资源并使用纯 Go SQLite (`modernc.org/sqlite`) 存储。
- **首次运行创建管理员**：首次访问设置唯一的管理员账号（`scrypt` 哈希、`HttpOnly` 会话 Cookie、CSRF 与 Fetch Metadata 防护）。
- **多账户管理与双标签“添加虚拟机”**：支持绑定多个 `instabox.sh` 账户 API Key（`ibk_...`，服务端 AES-256-GCM 加密存储），也可直接在已有配额的账户上选择模板/快照、规格、自动休眠和最长运行时长创建新虚拟机。
- **内联重命名、安全删除与对齐的网格/卡片视图**：直观的状态色点（正确处理唤醒或无桌面虚拟机在 `runtime.ready=false` 时的运行态）、支持卡片内重命名、带二次确认弹窗的删除，以及宽屏对齐的卡片布局。
- **内置交互式控制台终端（基于 `xterm.js` 与 WebSocket）**：直接在浏览器中为运行中或休眠唤醒的虚拟机打开实时 PTY（`xterm-256color`）终端窗口，支持持久命名会话（`main`、`dev`、`logs` 等）、自适应缩放、全屏、重启 Shell 与移动端快捷按键栏，并由 Go 后端安全代理转发。
- **单机防休眠与自动循环重启（Keep-awake）**：可为每台虚拟机单独开启保活，自动续期 `ibmon-keepalive` 租约（3600 秒）、在冷却结束后唤醒空闲暂停的虚拟机，并在触及 8 小时 / `maxRunMinutes` 上限前自动重启，同时尊重手动停止操作。
- **4 个纯 SVG 图标操作按钮**：悬停/聚焦显示提示，支持唤醒（`wake`/`resume`）、暂停（`suspend`）、启动（`start`）与一键立即停止（`stop`）。
- **实时运行时钟与类 Beszel 资源图表**：基于 `runStartedAt` 的逐秒计时器、本月累计时长，以及 CPU、内存、磁盘（`/` 与 `/data`）、网络和磁盘 I/O 交互式图表（30 秒轮询、24 小时回溯、默认保留 7 天）。
- **服务 API 密钥（`ibmon_*`）与远程 MCP（`/mcp`）**：在**菜单 → API 密钥与 MCP** 中生成与吊销经过 SHA-256 哈希的 Bearer 令牌（仅创建时显示一次），使 Hermes Agent 或脚本可通过 23 个 MCP 工具与 REST 编排接口全权管理所有已保存虚拟机，且绝不暴露上游 `ibk_*` 密钥；通过 API 密钥或 MCP 删除虚拟机时强制要求一次性的 5 分钟作用域确认令牌二次确认。
- **Modern Web & PWA**：采用 Google Sans 字体、深色/浅色/系统主题切换、SVG/PNG 图标与 `manifest.webmanifest`，内置 11 种界面语言。

## 连接 Hermes Agent（远程 MCP）

1. 登录 Web 控制台，在**菜单 → API 密钥与 MCP** 中创建密钥（`ibmon_...` 仅展示一次）。
2. 将 Token 存入 `~/.hermes/.env`（`MCP_INSTABOX_API_KEY`），并在 `~/.hermes/config.yaml` 添加：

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

3. 运行 `/reload-mcp`（或 `hermes mcp test instabox`）。全部 23 个 MCP 工具：`list_fleet`、`get_account_options`、`create_machine`（支持 `deleteAfterSeconds`/`archiveSeconds`）、`control_machine`（生命周期 + 重命名 + 调整规格 + 空闲/最长运行时长）、`control_ci_box`（启动/查看/停止一次性 CI 机器——见下文）、`fork_machine`、`delete_machine` *（强制两步确认）*、`exec_command`、`read_files`、`write_file`、`manage_ports`、`inspect_machine`、`manage_snapshots`、`get_operation`——以及长时间运行的任务（`exec_start`、`job_list`、`job_status`、`job_log`、`job_kill`）和 GUI 桌面控制（`desktop`、`desktop_input`、`desktop_screenshot`、`desktop_link`）。完整的代理使用指南请参阅 [docs/MCP-AGENT-GUIDE.md](../MCP-AGENT-GUIDE.md)。

### 长时间运行的任务（突破 `exec_command` 600 秒上限的代理作业）

- `exec_start` 在虚拟机内启动分离的后台任务（`setsid` + `nohup`）：输出流式写入虚拟机磁盘上的日志文件，构建、测试套件或训练脚本可以运行数小时——远超 `exec_command` 600 秒的阻塞上限。可选的 `maxSeconds` 硬超时会在虚拟机内部强制执行。
- `job_list` / `job_status` / `job_log` 追踪每个任务：实时探针会将状态从 `running` 校正为 `exited` / `failed` / `timed_out` / `killed` / `lost`，并附带退出码、日志大小与日志尾部（保存在监控数据库中，每台机器保留最新 200 条）。
- `job_kill` 终止运行中任务的整个进程组（`SIGTERM` → 宽限期 → `SIGKILL`，或以 `force=true` 立即 `SIGKILL`）。
- REST 镜像接口：`POST/GET /api/machines/{accountId}/{machineId}/jobs`、`GET .../jobs/{jobId}`、`GET .../jobs/{jobId}/log`、`POST .../jobs/{jobId}/kill`。

### GUI 桌面控制（代理 computer-use）

- `desktop` 管理虚拟机的图形桌面（Xvfb + Xfce + Chromium + VNC）：`status` → `install`（一次性安装软件包）→ `start`（屏幕尺寸可在 800–2560 × 600–1600 之间配置）——另有 `takeover` / `handback` 用于在人类查看者与代理之间切换控制权。
- `desktop_input` 通过 `xdotool`（缺失时自动安装）注入输入：组合键（`ctrl+l`、`alt+F4`、`Return`）、文本输入（base64 安全）、鼠标移动/单击/双击/滚动、光标位置与显示几何信息。按键规格会按严格白名单校验，以阻止 shell 注入。
- `desktop_screenshot` 通过 `scrot` 将屏幕截取为 PNG（回退方案为 ImageMagick `import`），以 base64 编码返回并附带显示几何信息；REST 变体 `GET .../desktop/screenshot?format=png` 直接流式返回原始 PNG 字节。
- `desktop_link` 生成短时效的浏览器查看链接（`<dashboard>/desktop/{id}#token=...`，默认仅查看，TTL 60–86400 秒），便于人类观看或接管操作，`action=revoke` 可结束所有已打开的会话。
- REST 镜像接口：`POST .../desktop`、`POST .../desktop/input`、`GET .../desktop/screenshot`、`POST/DELETE .../desktop/link`。

### 控制台内原生桌面串流（无 iframe）

- 每台机器卡片在终端按钮旁都有一个桌面屏幕按钮。打开它会在需要时启动桌面、签发 1 小时的串流链接，并使用随项目打包的 [noVNC](https://github.com/novnc/noVNC) RFB 客户端将帧缓冲**直接渲染进画布**——无需 iframe、无需外部页面，且内存占用低（实测查看器标签页约 10 MB JS 堆）。
- WebSocket 使用 `instabox-desktop.v1` + `instabox-token.<token>` 子协议直接向 `wss://api.instabox.sh/v1/machines/{id}/vnc` 传输 RFB/VNC 数据；串流不经过本服务器，因此一次桌面会话对监控主机带来 **0% 额外 CPU**（实测验证：在活跃的 8.5 fps 会话期间容器保持 0% CPU / 约 12.5 MB RSS；屏幕轻微变动时带宽约 6 KB/s，首个完整帧为数 MB）。
- **仅查看 / 控制**切换会按对应的 `viewOnly` 标志重新签发链接；关闭对话框会立即吊销该链接。CSP 仅新增 `connect-src wss://api.instabox.sh`——不放宽 `frame-src`。

## Docker 快速启动

```bash
docker compose up -d --build
```
