<p align="center">
  <img src="../../internal/web/static/assets/logo.svg" alt="InstaBox VM Monitor Logo" width="84" height="84" />
</p>

<h1 align="center">InstaBox VM Monitor (日本語)</h1>

<p align="center">
  <a href="../../README.md">English</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh.md">中文</a> · <a href="README.fr.md">Français</a> · <strong>日本語</strong> · <a href="README.ko.md">한국어</a> · <a href="README.es.md">Español</a> · <a href="README.pt.md">Português</a> · <a href="README.de.md">Deutsch</a> · <a href="README.it.md">Italiano</a> · <a href="README.ru.md">Русский</a>
</p>

複数アカウントの **instabox.sh** クラウド VM を監視・常時稼働維持・リモート MCP 連携でオーケストレーションできる軽量 Go 製コンソールです。

## 主な機能

- **軽量な単一 Go バイナリ**：`CGO_ENABLED=0` の純粋 Go 実装、`embed.FS` と組み込み SQLite (`modernc.org/sqlite`) を採用。
- **初回管理者セットアップ**：初回アクセス時に管理者アカウントを 1 つ作成して登録をロック（`scrypt`、`HttpOnly` Cookie、CSRF・Fetch Metadata 保護）。
- **マルチアカウント管理＆2タブのマシン追加**：複数の `ibk_...` キー（AES-256-GCM 暗号化保存）の登録に加え、空きクォータを確認しながらテンプレート／スナップショットから新規 VM を直接作成可能。
- **インライン名前変更・確認付き削除・整列カードビュー**：状態に応じたカラーインジケーター（スナップショット復帰後の `runtime.ready=false` にも適切に対応）、ワンクリック名前変更、削除確認ダイアログを搭載。
- **対話型コンソールターミナル（`xterm.js` + WebSocket）**：稼働中・アイドル休止中の各 VM に対してブラウザから直接 PTY（`xterm-256color`）ターミナルを開き、永続セッション名切替（`main`/`dev`/`logs`）、自動リサイズ、全画面、シェル再起動、モバイル用クイックキーを利用可能（Go バックエンドで安全に中継）。
- **VM ごとのスリープ防止＆自動サイクル (`keepalive`)**：`ibmon-keepalive` リース（3600 秒）を自動更新し、アイドル休止からの自動復帰や 8 時間／`maxRunMinutes` 上限前の再起動を実施（手動停止は尊重）。
- **4 つの SVG アイコン操作ボタン**：ホバー時にツールチップ表示。ウェイク（`wake`/`resume`）、一時停止（`suspend`）、起動（`start`）、即時停止（`stop`）に対応。
- **リアルタイム稼働タイマー＆Beszel 風チャート**：`runStartedAt` 連動タイマー、月間稼働時間、CPU・RAM・ディスク（`/`・`/data`）・ネットワーク・ディスク I/O グラフ（30秒間隔収集・24時間補完・7日間保持）。
- **サービス API キー (`ibmon_*`) ＆リモート MCP (`/mcp`)**：**メニュー → APIキー & MCP** から SHA-256 ハッシュ化 Bearer トークンを発行・無効化し、Hermes Agent やスクリプトから保存済み VM を操作可能（元の `ibk_*` キーは非公開）。API/MCP 経由の VM 削除は 5 分間有効の単発確認トークンによる 2 段階確認を必須化。
- **Modern Web & PWA**：Google Sans フォント、ライト/ダーク/システム切替、SVG/PNG アイコン、マニフェスト、11言語 UI 対応。

## Hermes Agent の接続（リモート MCP）

1. Web ダッシュボードにサインインし、**メニュー → APIキー & MCP** を開いて新しい API キーを作成します（`ibmon_...` の生トークンは一度だけ表示されます）。
2. Streamable HTTP MCP サーバーを `~/.hermes/config.yaml` に追加します（トークンは `~/.hermes/.env` に `MCP_INSTABOX_API_KEY` として保存）：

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

3. `/reload-mcp` を実行します（または `hermes mcp test instabox`）。全 23 個の MCP ツール：`list_fleet`、`get_account_options`、`create_machine`（`deleteAfterSeconds`/`archiveSeconds` 対応）、`control_machine`（ライフサイクル + 名前変更 + リサイズ + アイドル/最大実行）、`control_ci_box`（使い捨て CI ボックスの start/status/stop — 後述）、`fork_machine`、`delete_machine` *（2 段階確認ゲート付き）*、`exec_command`、`read_files`、`write_file`、`manage_ports`、`inspect_machine`、`manage_snapshots`、`get_operation` — さらに長時間実行ジョブ（`exec_start`、`job_list`、`job_status`、`job_log`、`job_kill`）と GUI デスクトップ制御（`desktop`、`desktop_input`、`desktop_screenshot`、`desktop_link`）。エージェント向けの完全な使用ガイドは [docs/MCP-AGENT-GUIDE.md](../MCP-AGENT-GUIDE.md) を参照してください。

### 長時間実行ジョブ（`exec_command` の 600 秒上限を超えるエージェント処理）

- `exec_start` は VM 内で切り離されたバックグラウンドジョブを起動します（`setsid` + `nohup`）。出力は VM ディスク上のログファイルにストリーミングされるため、ビルド・テストスイート・学習スクリプトを `exec_command` の 600 秒ブロッキング制限をはるかに超えて数時間実行できます。オプションの `maxSeconds` ハードタイムアウトは VM 内で強制されます。
- `job_list` / `job_status` / `job_log` で全ジョブを追跡：ライブプローブが `running` を `exited` / `failed` / `timed_out` / `killed` / `lost` へと照合し、終了コード・ログサイズ・ログ末尾を返します（モニター DB に保存、マシンごとに最新 200 件）。
- `job_kill` は実行中ジョブのプロセスグループ全体を終了します（`SIGTERM` → 猶予 → `SIGKILL`、または `force=true` で即時 `SIGKILL`）。
- REST ミラー：`POST/GET /api/machines/{accountId}/{machineId}/jobs`、`GET .../jobs/{jobId}`、`GET .../jobs/{jobId}/log`、`POST .../jobs/{jobId}/kill`。

### GUI デスクトップ制御（エージェントの computer-use）

- `desktop` は VM のグラフィカルデスクトップ（Xvfb + Xfce + Chromium + VNC）を管理します：`status` → `install`（初回のみのパッケージインストール）→ `start`（800–2560 × 600–1600 の画面サイズを設定可能）。さらに `takeover` / `handback` で人間のビューアとエージェント間の操作権を切り替えられます。
- `desktop_input` は `xdotool`（未導入時は自動インストール）経由で入力を注入します：キーコンビネーション（`ctrl+l`、`alt+F4`、`Return`）、テキスト入力（base64 セーフ）、マウス移動/クリック/ダブルクリック/スクロール、カーソル位置、画面ジオメトリ。キー指定は厳格なホワイトリストで検証され、シェルインジェクションをブロックします。
- `desktop_screenshot` は `scrot` で画面を PNG としてキャプチャし（フォールバックは ImageMagick `import`）、画面ジオメトリ付きで base64 エンコードして返します。REST 版 `GET .../desktop/screenshot?format=png` は生の PNG バイトをストリーミングします。
- `desktop_link` は短命のブラウザビューアリンク（`<dashboard>/desktop/{id}#token=...`、デフォルトは閲覧専用、TTL 60–86400 秒）を発行し、人間が視聴・操作を引き継げます。`action=revoke` で開いている全セッションを終了します。
- REST ミラー：`POST .../desktop`、`POST .../desktop/input`、`GET .../desktop/screenshot`、`POST/DELETE .../desktop/link`。

### ダッシュボードでのネイティブデスクトップストリーミング（iframe 不使用）

- 各マシンカードにはターミナルボタンの隣にデスクトップ画面ボタンがあります。開くと必要に応じてデスクトップを起動し、1 時間有効なストリームリンクを発行して、vendored 版 [noVNC](https://github.com/novnc/noVNC) RFB クライアントでフレームバッファを**キャンバスへ直接描画**します — iframe なし、外部ページなし、RAM 軽量（ビューアタブの JS ヒープ約 10 MB、実測）。
- WebSocket は `instabox-desktop.v1` + `instabox-token.<token>` サブプロトコルを使って `wss://api.instabox.sh/v1/machines/{id}/vnc` へ直接 RFB/VNC を話します。ストリームはこのサーバーを経由しないため、デスクトップセッションはモニターホストに **0% の追加 CPU** しかかかりません（実測検証済み：8.5 fps のアクティブセッション中もコンテナは 0% CPU / 約 12.5 MB RSS を維持。帯域は軽い画面変化で約 6 KB/s、最初のフルフレームは数 MB）。
- **閲覧専用 / 操作**トグルは対応する `viewOnly` フラグでリンクを再発行し、ダイアログを閉じるとリンクは即座に失効します。CSP は `connect-src wss://api.instabox.sh` のみ追加 — `frame-src` の緩和はありません。

## クイックスタート (Docker)

```bash
docker compose up -d --build
```
