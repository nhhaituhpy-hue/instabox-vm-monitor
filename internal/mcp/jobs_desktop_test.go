package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/crypto"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/instabox"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/mcp"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/monitor"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/store"
)

func newJobTestServer(t *testing.T) (*mcp.Server, *store.Store, *jobMockState) {
	t.Helper()
	dir := t.TempDir()
	key, _ := crypto.LoadOrCreateMasterKey(dir, "")
	st, err := store.Open(filepath.Join(dir, "jobs.db"), key)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	state := &jobMockState{execCmds: make([]string, 0), files: map[string][]byte{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_1/exec":
			var in struct {
				Cmd string `json:"cmd"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			state.execCmds = append(state.execCmds, in.Cmd)
			out := state.execReply(in.Cmd)
			_ = json.NewEncoder(w).Encode(out)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/machines/m_1/files":
			path := r.URL.Query().Get("path")
			body, _ := io.ReadAll(r.Body)
			state.files[path] = body
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"path":"` + path + `","size":10,"sha256":"abc","mode":"0755","created":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m_1/files/content":
			_, _ = w.Write(state.fileContent)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_1/desktop":
			_, _ = w.Write([]byte(`{"installed":true,"running":true,"kind":"x11","controller":"agent"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_1/desktop/stream":
			_, _ = w.Write([]byte(`{"url":"https://instabox.sh/desktop/m_1#token=tok","expiresAt":"2026-12-02T00:00:00Z"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/machines/m_1/desktop/stream":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	u, _ := url.Parse(srv.URL)
	hc := srv.Client()
	hc.Transport = &reroute{u: u, t: srv.Client().Transport}
	client, err := instabox.NewClient("https://api.instabox.sh", hc)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	acc, err := st.CreateAccount(context.Background(), store.AccountInput{Alias: "Box 1", APIKey: "ibk_test_key_jobs", OrgTier: "free"})
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if err := st.SyncAccountMachines(context.Background(), acc.ID, []store.MachineRecord{
		{AccountID: acc.ID, MachineID: "m_1", Name: "jobs-box", State: "running", DesiredState: "running"},
	}); err != nil {
		t.Fatalf("sync machines: %v", err)
	}

	poller := monitor.NewPoller(st, client, 30*time.Second, 7)
	t.Cleanup(poller.Stop)
	return mcp.NewHandler(st, poller), st, state
}

type jobMockState struct {
	execCmds    []string
	files       map[string][]byte
	fileContent []byte
	execReply   func(cmd string) map[string]any
}

func toolResultText(t *testing.T, body string) string {
	t.Helper()
	var env struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode rpc envelope: %v\n%s", err, body)
	}
	if len(env.Result.Content) == 0 {
		t.Fatalf("empty content: %s", body)
	}
	return env.Result.Content[0].Text
}

func TestExecStartJobLifecycleAndDesktopValidation(t *testing.T) {
	handler, st, state := newJobTestServer(t)

	// Launch replies carry the mocked PID; probes alternate states via a scripted sequence.
	probeRound := 0
	state.execReply = func(cmd string) map[string]any {
		switch {
		case cmd == `printf %s "$HOME"`:
			return map[string]any{"stdout": "/home/user", "stderr": "", "exitCode": 0}
		case strings.HasPrefix(cmd, `disp=""`):
			return map[string]any{"stdout": "display=:0\nxdotool=yes\nscrot=yes\nimport=no\nsudo=yes\n", "stderr": "", "exitCode": 0}
		case strings.HasPrefix(cmd, "export DISPLAY="):
			return map[string]any{"stdout": "X:0 Y:0 SCREEN:0\n", "stderr": "", "exitCode": 0}
		case strings.HasPrefix(cmd, "setsid nohup bash"):
			return map[string]any{"stdout": "PID=4321\n", "stderr": "", "exitCode": 0}
		case strings.Contains(cmd, "kill -TERM") || strings.Contains(cmd, "kill -KILL"):
			return map[string]any{"stdout": "killed=1\n", "stderr": "", "exitCode": 0}
		case strings.HasPrefix(cmd, "DIR="):
			probeRound++
			if probeRound == 1 {
				return map[string]any{"stdout": "done=0\nalive=1\nstarted=1765000000\nlogsize=12\n", "stderr": "", "exitCode": 0}
			}
			return map[string]any{"stdout": "done=1\nexit=0\nended=1765000100\ntimeout=0\nstarted=1765000000\nlogsize=42\n", "stderr": "", "exitCode": 0}
		case strings.Contains(cmd, "tail -c"):
			return map[string]any{"stdout": "hello-output\n", "stderr": "", "exitCode": 0}
		default:
			return map[string]any{"stdout": "", "stderr": "", "exitCode": 0}
		}
	}
	state.fileContent = []byte("\x89PNG\r\n\x1a\nfakepngbytes")

	sid := ""
	rec := rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	sid = rec.Header().Get("MCP-Session-Id")

	// tools/list must advertise the new tools
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	body := rec.Body.String()
	for _, want := range []string{"exec_start", "job_status", "job_log", "job_kill", "job_list", "desktop_input", "desktop_screenshot", "desktop_link"} {
		if !strings.Contains(body, `"`+want+`"`) {
			t.Fatalf("tools/list missing %s", want)
		}
	}

	// exec_start
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"exec_start","arguments":{"machineId":"m_1","command":"go build ./...","cwd":"/data/src","envs":{"FOO":"bar"},"maxSeconds":900}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("exec_start HTTP %d: %s", rec.Code, rec.Body.String())
	}
	text := toolResultText(t, rec.Body.String())
	var started struct {
		Job store.JobRecord `json:"job"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatalf("decode job: %v (%s)", err, text)
	}
	if started.Job.ID == "" || started.Job.Status != "running" || started.Job.PID != 4321 {
		t.Fatalf("unexpected job record: %+v", started.Job)
	}
	if len(state.execCmds) == 0 || !strings.Contains(state.execCmds[len(state.execCmds)-1], "nohup") {
		t.Fatalf("launcher not detached: %+v", state.execCmds)
	}
	// run.sh carries the verbatim command + cwd
	runSh := string(state.files["/home/user/.ibmon/jobs/"+started.Job.ID+"/run.sh"])
	if !strings.Contains(runSh, "go build ./...") || !strings.Contains(runSh, "cd '/data/src'") {
		t.Fatalf("run.sh wrong: %q", runSh)
	}
	// env.sh must be base64-wrapped
	envSh := string(state.files["/home/user/.ibmon/jobs/"+started.Job.ID+"/env.sh"])
	if !strings.Contains(envSh, "base64 -d") || !strings.Contains(envSh, "export FOO=") {
		t.Fatalf("env.sh wrong: %q", envSh)
	}

	// job_status (probe round 1: still running)
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"job_status","arguments":{"machineId":"m_1","jobId":"`+started.Job.ID+`"}}}`)
	text = toolResultText(t, rec.Body.String())
	var st1 struct {
		Job   store.JobRecord `json:"job"`
		Alive bool            `json:"alive"`
	}
	if err := json.Unmarshal([]byte(text), &st1); err != nil {
		t.Fatalf("decode status: %v (%s)", err, text)
	}
	if !st1.Alive || st1.Job.Status != "running" {
		t.Fatalf("expected running job, got %+v", st1)
	}

	// job_status again (probe round 2: finished exit 0) -> reconciled in DB
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"job_status","arguments":{"machineId":"m_1","jobId":"`+started.Job.ID+`"}}}`)
	text = toolResultText(t, rec.Body.String())
	var st2 struct {
		Job store.JobRecord `json:"job"`
	}
	if err := json.Unmarshal([]byte(text), &st2); err != nil {
		t.Fatalf("decode status2: %v (%s)", err, text)
	}
	if st2.Job.Status != "exited" || st2.Job.ExitCode != 0 || st2.Job.EndedAt == 0 {
		t.Fatalf("expected exited job, got %+v", st2.Job)
	}

	// job_log
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"job_log","arguments":{"machineId":"m_1","jobId":"`+started.Job.ID+`"}}}`)
	if !strings.Contains(toolResultText(t, rec.Body.String()), "hello-output") {
		t.Fatalf("job_log missing output: %s", rec.Body.String())
	}

	// job_kill on finished job must fail
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"job_kill","arguments":{"machineId":"m_1","jobId":"`+started.Job.ID+`"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("kill of finished job should error: %s", rec.Body.String())
	}

	// exec_start without command must fail
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"exec_start","arguments":{"machineId":"m_1"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("exec_start without command should error: %s", rec.Body.String())
	}

	// desktop control (mocked upstream)
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"desktop","arguments":{"machineId":"m_1","action":"status"}}}`)
	if !strings.Contains(toolResultText(t, rec.Body.String()), `"installed": true`) {
		t.Fatalf("desktop status failed: %s", rec.Body.String())
	}

	// desktop invalid action rejected before hitting upstream
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"desktop","arguments":{"machineId":"m_1","action":"nuke"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("invalid desktop action should error: %s", rec.Body.String())
	}

	// desktop_input rejects shell-injection style keys before exec
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"desktop_input","arguments":{"machineId":"m_1","action":"key","key":"a; rm -rf /"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("malicious key spec must be rejected: %s", rec.Body.String())
	}

	// desktop_input type without text must fail
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"desktop_input","arguments":{"machineId":"m_1","action":"type"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("type without text must fail: %s", rec.Body.String())
	}

	// desktop_input unsupported action must fail
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"desktop_input","arguments":{"machineId":"m_1","action":"hack"}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("unsupported desktop_input action must fail: %s", rec.Body.String())
	}

	// desktop_input valid key passes validation and reaches the VM
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":16,"method":"tools/call","params":{"name":"desktop_input","arguments":{"machineId":"m_1","action":"key","key":"ctrl+l"}}}`)
	if strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("valid key input failed: %s", rec.Body.String())
	}
	if !strings.Contains(toolResultText(t, rec.Body.String()), `"display": ":0"`) {
		t.Fatalf("desktop_input missing display: %s", rec.Body.String())
	}

	// desktop_screenshot returns base64 PNG bytes
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":17,"method":"tools/call","params":{"name":"desktop_screenshot","arguments":{"machineId":"m_1"}}}`)
	if strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("screenshot failed: %s", rec.Body.String())
	}
	if !strings.Contains(toolResultText(t, rec.Body.String()), "iVBOR") {
		t.Fatalf("screenshot missing PNG base64: %s", rec.Body.String())
	}

	// desktop_link create + revoke
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"desktop_link","arguments":{"machineId":"m_1","ttlSeconds":600}}}`)
	if !strings.Contains(toolResultText(t, rec.Body.String()), "token=tok") {
		t.Fatalf("desktop_link failed: %s", rec.Body.String())
	}
	rec = rpcCall(t, handler, sid, `{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"desktop_link","arguments":{"machineId":"m_1","action":"revoke"}}}`)
	if !strings.Contains(toolResultText(t, rec.Body.String()), `"revoked": true`) {
		t.Fatalf("desktop_link revoke failed: %s", rec.Body.String())
	}

	// store pruning keeps records queryable
	jobs, err := st.ListJobs(context.Background(), started.Job.AccountID, "m_1", 10)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("list jobs: %v len=%d", err, len(jobs))
	}
}
