package mcp

// Long-running background job support. instabox.sh /exec blocks until the
// command exits (max 600s), so jobs are started as detached process groups
// (setsid + nohup) inside the VM: output streams into a log file on the VM
// disk, and completion is signalled by an exit marker file written by the
// launcher. The monitor only needs cheap read-only probes (stat/kill -0)
// afterwards, and jobs keep running even while the VM idles.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/crypto"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/instabox"
	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/store"
)

const (
	jobLogTailChars = 4000
	maxJobCommand   = 64 << 10
)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func b64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

// launcherScript is the detached runner. $1 = run.sh path, $2 = log path,
// $3 = exit-marker path, $4 = max seconds (0 = unlimited).
const launcherScript = `#!/bin/bash
set -u
RUN="$1"; LOG="$2"; EXITF="$3"; MAXS="${4:-0}"
DIR="$(dirname "$RUN")"
cd "$DIR" || exit 1
echo "start=$(date +%s)" > "$DIR/meta"
if [ -f "$DIR/env.sh" ]; then . "$DIR/env.sh"; fi
run_inner() {
  if [ "$MAXS" -gt 0 ] 2>/dev/null; then
    timeout --signal=TERM "$MAXS" bash "$RUN"
  else
    bash "$RUN"
  fi
}
run_inner >> "$LOG" 2>&1
ec=$?
{
  echo "exit=$ec"
  echo "ended=$(date +%s)"
  if [ "$MAXS" -gt 0 ] 2>/dev/null && [ "$ec" -eq 124 ]; then
    echo "timeout=1"
  else
    echo "timeout=0"
  fi
} > "$EXITF"
`

// statusProbe prints key=value lines about the job without waking anything.
const statusProbe = `DIR=%s
if [ -f "$DIR/exit" ]; then
  exitc="$(grep '^exit=' "$DIR/exit" | head -1 | cut -d= -f2)"
  ended="$(grep '^ended=' "$DIR/exit" | head -1 | cut -d= -f2)"
  to="$(grep '^timeout=' "$DIR/exit" | head -1 | cut -d= -f2)"
  echo "done=1"
  echo "exit=${exitc:-0}"
  echo "ended=${ended:-0}"
  echo "timeout=${to:-0}"
else
  echo "done=0"
  if kill -0 %d 2>/dev/null; then echo "alive=1"; else echo "alive=0"; fi
fi
if [ -f "$DIR/meta" ]; then echo "started=$(grep '^start=' "$DIR/meta" | head -1 | cut -d= -f2)"; fi
if [ -f "$DIR/output.log" ]; then
  echo "logsize=$(stat -c%%s "$DIR/output.log" 2>/dev/null || echo 0)"
  echo "logmtime=$(stat -c%%Y "$DIR/output.log" 2>/dev/null || echo 0)"
else
  echo "logsize=0"
fi
`

type jobProbe struct {
	Done     bool
	Exit     int64
	Ended    int64
	Timeout  bool
	Alive    bool
	Started  int64
	LogSize  int64
	LogMtime int64
}

func parseProbe(stdout string) jobProbe {
	var p jobProbe
	for _, line := range strings.Split(stdout, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "done":
			p.Done = strings.TrimSpace(v) == "1"
		case "exit":
			p.Exit, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		case "ended":
			p.Ended, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		case "timeout":
			p.Timeout = strings.TrimSpace(v) == "1"
		case "alive":
			p.Alive = strings.TrimSpace(v) == "1"
		case "started":
			p.Started, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		case "logsize":
			p.LogSize, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		case "logmtime":
			p.LogMtime, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
	}
	return p
}

// jobDir returns a shell expression (not a literal) for the job directory so
// that $HOME expands when the probe/kill/log commands run in the guest shell.
// Do NOT pass the result through shellQuote — that would neutralize $HOME.
func jobDir(jobID string) string {
	return `"$HOME"/.ibmon/jobs/` + jobID
}

type StartJobInput struct {
	Cwd        string
	Envs       map[string]string
	Command    string
	MaxSeconds int64
}

// StartJob registers and launches a detached background job inside the VM.
func (s *Server) StartJob(ctx context.Context, accountID, machineID string, in StartJobInput) (*store.JobRecord, error) {
	cmd := strings.TrimSpace(in.Command)
	if cmd == "" {
		return nil, errors.New("command is required")
	}
	if len(cmd) > maxJobCommand {
		return nil, fmt.Errorf("command exceeds %d bytes", maxJobCommand)
	}
	if in.MaxSeconds < 0 {
		in.MaxSeconds = 0
	}
	// The files API requires absolute paths, so resolve $HOME in the guest
	// before writing job files (jobDir must not embed the literal "$HOME").
	homeRes, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: "printf %s \"$HOME\"", TimeoutSeconds: 15})
	if err != nil {
		return nil, fmt.Errorf("resolve guest home: %w", err)
	}
	home := strings.TrimSpace(homeRes.Stdout)
	if home == "" || !strings.HasPrefix(home, "/") {
		return nil, fmt.Errorf("resolve guest home: unexpected %q", home)
	}
	jobID := "job_" + strings.ReplaceAll(crypto.NewUUID(), "-", "")[:20]
	dir := home + "/.ibmon/jobs/" + jobID

	// run.sh holds the user command verbatim.
	runScript := "cd " + cwdExpr(in.Cwd) + " || { echo " + shellQuote("ibmon: cwd not found: "+strings.TrimSpace(in.Cwd)) + " >&2; exit 1; }\n" + cmd + "\n"
	if _, err := s.poller.WriteMachineFile(ctx, accountID, machineID, dir+"/run.sh", "0755", true, []byte(runScript)); err != nil {
		return nil, fmt.Errorf("write run script: %w", err)
	}
	if _, err := s.poller.WriteMachineFile(ctx, accountID, machineID, dir+"/launcher.sh", "0755", true, []byte(launcherScript)); err != nil {
		return nil, fmt.Errorf("write launcher: %w", err)
	}
	if len(in.Envs) > 0 {
		var b strings.Builder
		keys := make([]string, 0, len(in.Envs))
		for k := range in.Envs {
			keys = append(keys, k)
		}
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				if keys[j] < keys[i] {
					keys[i], keys[j] = keys[j], keys[i]
				}
			}
		}
		for _, k := range keys {
			if !validEnvName(k) {
				return nil, fmt.Errorf("invalid env name %q", k)
			}
			b.WriteString("export ")
			b.WriteString(k)
			b.WriteString("=$(echo ")
			b.WriteString(b64(in.Envs[k]))
			b.WriteString(" | base64 -d)\n")
		}
		if _, err := s.poller.WriteMachineFile(ctx, accountID, machineID, dir+"/env.sh", "0600", true, []byte(b.String())); err != nil {
			return nil, fmt.Errorf("write env script: %w", err)
		}
	}

	launch := fmt.Sprintf(
		"setsid nohup bash %s %s %s %s %d >/dev/null 2>&1 & pid=$!; sleep 1; echo \"PID=$pid\"",
		shellQuote(dir+"/launcher.sh"),
		shellQuote(dir+"/run.sh"),
		shellQuote(dir+"/output.log"),
		shellQuote(dir+"/exit"),
		in.MaxSeconds,
	)
	res, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: launch, TimeoutSeconds: 30})
	if err != nil {
		return nil, err
	}
	pid := parsePID(res.Stdout)
	if pid <= 0 || res.ExitCode != 0 {
		return nil, fmt.Errorf("job launch failed (exit=%d): %s", res.ExitCode, strings.TrimSpace(res.Stdout+res.Stderr))
	}

	rec := &store.JobRecord{
		ID:         jobID,
		AccountID:  accountID,
		MachineID:  machineID,
		Command:    cmd,
		Cwd:        in.Cwd,
		Status:     "running",
		PID:        pid,
		ExitCode:   -1,
		MaxSeconds: in.MaxSeconds,
		LogFile:    dir + "/output.log",
		StartedAt:  time.Now().Unix(),
	}
	if err := s.store.CreateJob(ctx, rec); err != nil {
		return nil, err
	}
	_, _ = s.store.PruneJobs(ctx, accountID, machineID, 200)
	return rec, nil
}

func parsePID(stdout string) int64 {
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "PID=") {
			pid, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "PID=")), 10, 64)
			return pid
		}
	}
	return 0
}

func cwdExpr(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return `"$HOME"`
	}
	return shellQuote(cwd)
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		ok := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

type JobStatus struct {
	Record   store.JobRecord `json:"job"`
	Alive    bool            `json:"alive"`
	LogSize  int64           `json:"logSizeBytes"`
	LogMtime int64           `json:"logModifiedAt,omitempty"`
	LogTail  string          `json:"logTail,omitempty"`
	Note     string          `json:"note,omitempty"`
}

// RefreshJob probes the VM for the real state of a job and reconciles the DB.
func (s *Server) RefreshJob(ctx context.Context, rec *store.JobRecord) (*JobStatus, error) {
	probeCmd := fmt.Sprintf(statusProbe, jobDir(rec.ID), rec.PID)
	res, err := s.poller.ExecMachine(ctx, rec.AccountID, rec.MachineID, instabox.ExecInput{Cmd: probeCmd, TimeoutSeconds: 30})
	if err != nil {
		if rec.Status == "running" {
			return &JobStatus{Record: *rec, Note: "probe failed (machine may be stopped or unreachable): " + err.Error()}, nil
		}
		return &JobStatus{Record: *rec, Note: "probe failed: " + err.Error()}, nil
	}
	probe := parseProbe(res.Stdout)
	if probe.Started > 0 && rec.StartedAt != probe.Started {
		rec.StartedAt = probe.Started
	}
	st := &JobStatus{Record: *rec, Alive: probe.Alive, LogSize: probe.LogSize, LogMtime: probe.LogMtime}

	if probe.Done {
		rec.ExitCode = probe.Exit
		rec.TimedOut = probe.Timeout
		rec.EndedAt = probe.Ended
		rec.Status = "exited"
		if probe.Timeout {
			rec.Status = "timed_out"
		} else if probe.Exit == 143 || probe.Exit == 137 || probe.Exit == 130 {
			rec.Status = "killed"
		} else if probe.Exit != 0 {
			rec.Status = "failed"
		}
		rec.UpdatedAt = time.Now().Unix()
		_ = s.store.UpdateJobStatus(ctx, rec.ID, rec.Status, rec.ExitCode, rec.TimedOut, "")
		st.Record = *rec
	} else if rec.Status == "running" && !probe.Alive {
		rec.Status = "lost"
		rec.LastError = "no exit marker and process not alive (machine may have restarted or the VM was suspended mid-job)"
		rec.UpdatedAt = time.Now().Unix()
		_ = s.store.UpdateJobStatus(ctx, rec.ID, rec.Status, rec.ExitCode, rec.TimedOut, rec.LastError)
		st.Record = *rec
		st.Note = rec.LastError
	}

	if probe.LogSize > 0 {
		tail, _ := s.JobLog(ctx, rec, jobLogTailChars)
		st.LogTail = tail
	}
	return st, nil
}

// JobLog returns the last maxBytes bytes of the job log (UTF-8).
func (s *Server) JobLog(ctx context.Context, rec *store.JobRecord, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		maxBytes = jobLogTailChars
	}
	if maxBytes > 1<<20 {
		maxBytes = 1 << 20
	}
	readCmd := fmt.Sprintf(
		`f=%s; sz=$(stat -c%%s "$f" 2>/dev/null || echo 0); off=$(( sz > %d ? sz - %d : 0 )); tail -c +$((off+1)) "$f" 2>/dev/null | head -c %d`,
		jobDir(rec.ID)+"/output.log", maxBytes, maxBytes, maxBytes,
	)
	res, err := s.poller.ExecMachine(ctx, rec.AccountID, rec.MachineID, instabox.ExecInput{Cmd: readCmd, TimeoutSeconds: 30})
	if err != nil {
		return "", err
	}
	return res.Stdout, nil
}

// KillJob terminates the job's process group inside the VM.
func (s *Server) KillJob(ctx context.Context, rec *store.JobRecord, force bool) error {
	if rec.Status != "running" {
		return fmt.Errorf("job %s is already %s", rec.ID, rec.Status)
	}
	sig := "TERM"
	grace := 6
	if force {
		sig = "KILL"
		grace = 1
	}
	killCmd := fmt.Sprintf(`pid=%d
kill -%s -"$pid" 2>/dev/null || kill -%s "$pid" 2>/dev/null || true
sleep %d
if kill -0 "$pid" 2>/dev/null; then
  kill -KILL -"$pid" 2>/dev/null || kill -KILL "$pid" 2>/dev/null || true
fi
DIR=%s
if [ ! -f "$DIR/exit" ]; then echo "exit=143" > "$DIR/exit"; echo "ended=$(date +%%s)" >> "$DIR/exit"; echo "timeout=0" >> "$DIR/exit"; fi
echo "killed=1"`, rec.PID, sig, sig, grace, jobDir(rec.ID))
	_, err := s.poller.ExecMachine(ctx, rec.AccountID, rec.MachineID, instabox.ExecInput{Cmd: killCmd, TimeoutSeconds: 30})
	if err != nil {
		return err
	}
	_ = s.store.UpdateJobStatus(ctx, rec.ID, "killed", 143, false, "killed by user")
	return nil
}

// JobEnriched enriches a record with a live probe when it is still running.
func (s *Server) JobEnriched(ctx context.Context, rec *store.JobRecord) map[string]any {
	out := map[string]any{"job": rec}
	if rec.Status == "running" {
		if st, err := s.RefreshJob(ctx, rec); err == nil {
			out["alive"] = st.Alive
			out["logSizeBytes"] = st.LogSize
			if st.Note != "" {
				out["note"] = st.Note
			}
		}
	}
	return out
}
