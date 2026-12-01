package mcp

// GUI control of VM desktops. instabox.sh provides the desktop itself
// (Xvfb + Xfce + Chromium + a loopback VNC server) via POST .../desktop and
// exposes a browser viewer link via POST .../desktop/stream. Input injection
// and screenshots go through the well-known in-guest tools xdotool and scrot
// (installed on demand), driven over /exec — the same channel the platform's
// own computer-use integration documents. This avoids implementing a raw
// RFB/VNC client while still letting AI agents see and drive the screen.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/nhhaituhpy-hue/instabox-vm-monitor/internal/instabox"
)

const (
	screenshotPath   = "/tmp/ibmon-screen.png"
	maxScreenshotLen = 4 << 20
	maxTypeText      = 4096
	maxScrollAmount  = 100
)

var keySpecRe = regexp.MustCompile(`^[A-Za-z0-9_+ -]+$`)

// desktopProbe returns DISPLAY plus tool availability as key=value lines.
const desktopProbeScript = `disp=""
for n in 0 1 99; do
  if [ -S "/tmp/.X11-unix/X$n" ]; then disp=":$n"; break; fi
done
echo "display=$disp"
echo "xdotool=$(command -v xdotool >/dev/null 2>&1 && echo yes || echo no)"
echo "scrot=$(command -v scrot >/dev/null 2>&1 && echo yes || echo no)"
echo "import=$(command -v import >/dev/null 2>&1 && echo yes || echo no)"
echo "sudo=$(sudo -n true 2>/dev/null && echo yes || echo no)"
`

type desktopProbe struct {
	Display string
	Xdotool bool
	Scrot   bool
	Import  bool
	Sudo    bool
}

func parseDesktopProbe(stdout string) desktopProbe {
	var p desktopProbe
	for _, line := range strings.Split(stdout, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "display":
			p.Display = v
		case "xdotool":
			p.Xdotool = v == "yes"
		case "scrot":
			p.Scrot = v == "yes"
		case "import":
			p.Import = v == "yes"
		case "sudo":
			p.Sudo = v == "yes"
		}
	}
	return p
}

func (s *Server) probeDesktop(ctx context.Context, accountID, machineID string) (*desktopProbe, error) {
	res, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: desktopProbeScript, TimeoutSeconds: 30})
	if err != nil {
		return nil, err
	}
	p := parseDesktopProbe(res.Stdout)
	return &p, nil
}

// ensureDesktopTools installs xdotool/scrot when missing (sudo non-interactive).
func (s *Server) ensureDesktopTools(ctx context.Context, accountID, machineID string, needScrot bool) (*desktopProbe, error) {
	p, err := s.probeDesktop(ctx, accountID, machineID)
	if err != nil {
		return nil, err
	}
	if p.Display == "" {
		return p, errors.New("no X display socket found (/tmp/.X11-unix) — start the desktop first (desktop action=start)")
	}
	missing := make([]string, 0, 2)
	if !p.Xdotool {
		missing = append(missing, "xdotool")
	}
	if needScrot && !p.Scrot && !p.Import {
		missing = append(missing, "scrot")
	}
	if len(missing) == 0 {
		return p, nil
	}
	if !p.Sudo {
		return p, fmt.Errorf("missing tools %v and sudo is not available for non-interactive install", missing)
	}
	installCmd := fmt.Sprintf("sudo -n apt-get update -qq >/dev/null 2>&1; sudo -n DEBIAN_FRONTEND=noninteractive apt-get install -y -qq %s >/dev/null 2>&1 && echo installed=1 || echo installed=0", strings.Join(missing, " "))
	res, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: installCmd, TimeoutSeconds: 180})
	if err != nil {
		return nil, err
	}
	if !strings.Contains(res.Stdout, "installed=1") {
		return p, fmt.Errorf("failed to install %s: %s", strings.Join(missing, " "), strings.TrimSpace(res.Stderr))
	}
	return s.probeDesktop(ctx, accountID, machineID)
}

type DesktopInputResult struct {
	Display  string `json:"display"`
	Stdout   string `json:"stdout,omitempty"`
	Geometry string `json:"geometry,omitempty"`
}

// DesktopInject runs one input action on the desktop via xdotool.
func (s *Server) DesktopInject(ctx context.Context, accountID, machineID, action string, x, y, button, scroll int, keySpec, text string) (*DesktopInputResult, error) {
	p, err := s.ensureDesktopTools(ctx, accountID, machineID, false)
	if err != nil {
		return nil, err
	}
	disp := p.Display
	var cmd strings.Builder
	fmt.Fprintf(&cmd, "export DISPLAY=%s\n", shellQuote(disp))

	switch strings.ToLower(strings.TrimSpace(action)) {
	case "key":
		ks := strings.TrimSpace(keySpec)
		if ks == "" || !keySpecRe.MatchString(ks) || len(ks) > 120 {
			return nil, fmt.Errorf("invalid key spec %q (allowed: letters/digits/_/+/- joined with + or space, e.g. ctrl+l, Return, alt+F4)", keySpec)
		}
		cmd.WriteString("xdotool key -- " + shellQuote(ks))
	case "keydown":
		ks := strings.TrimSpace(keySpec)
		if ks == "" || !keySpecRe.MatchString(ks) || len(ks) > 120 {
			return nil, fmt.Errorf("invalid key spec %q", keySpec)
		}
		cmd.WriteString("xdotool keydown -- " + shellQuote(ks))
	case "keyup":
		ks := strings.TrimSpace(keySpec)
		if ks == "" || !keySpecRe.MatchString(ks) || len(ks) > 120 {
			return nil, fmt.Errorf("invalid key spec %q", keySpec)
		}
		cmd.WriteString("xdotool keyup -- " + shellQuote(ks))
	case "type":
		if text == "" {
			return nil, errors.New("text is required for action=type")
		}
		if len(text) > maxTypeText {
			return nil, fmt.Errorf("text exceeds %d bytes", maxTypeText)
		}
		cmd.WriteString("txt=$(echo " + b64(text) + " | base64 -d); xdotool type --delay 25 -- \"$txt\"")
	case "move":
		if x < 0 || y < 0 || x > 8192 || y > 8192 {
			return nil, errors.New("x/y out of range")
		}
		fmt.Fprintf(&cmd, "xdotool mousemove %d %d", x, y)
	case "click":
		if button < 1 || button > 5 {
			button = 1
		}
		if x > 0 && y > 0 && x <= 8192 && y <= 8192 {
			fmt.Fprintf(&cmd, "xdotool mousemove %d %d\n", x, y)
		}
		fmt.Fprintf(&cmd, "xdotool click %d", button)
	case "doubleclick":
		if x > 0 && y > 0 && x <= 8192 && y <= 8192 {
			fmt.Fprintf(&cmd, "xdotool mousemove %d %d\n", x, y)
		}
		cmd.WriteString("xdotool click --repeat 2 --delay 120 1")
	case "scroll":
		// button 4 = up, 5 = down
		amt := scroll
		if amt == 0 {
			amt = 3
		}
		if amt < -maxScrollAmount || amt > maxScrollAmount {
			return nil, fmt.Errorf("scroll amount must be within ±%d", maxScrollAmount)
		}
		btn := 4
		if amt < 0 {
			btn = 5
			amt = -amt
		}
		if x > 0 && y > 0 && x <= 8192 && y <= 8192 {
			fmt.Fprintf(&cmd, "xdotool mousemove %d %d\n", x, y)
		}
		fmt.Fprintf(&cmd, "xdotool click --repeat %d --delay 40 %d", amt, btn)
	case "mousepos":
		cmd.WriteString("xdotool getmouselocation --shell")
	case "geometry":
		cmd.WriteString("xdotool getdisplaygeometry")
	default:
		return nil, fmt.Errorf("unsupported action %q; allowed: key, keydown, keyup, type, move, click, doubleclick, scroll, mousepos, geometry", action)
	}

	res, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: cmd.String(), TimeoutSeconds: 60})
	if err != nil {
		return nil, err
	}
	out := &DesktopInputResult{Display: disp, Stdout: strings.TrimSpace(res.Stdout)}
	if res.ExitCode != 0 {
		return out, fmt.Errorf("xdotool failed (exit=%d): %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	if action == "geometry" {
		out.Geometry = strings.TrimSpace(res.Stdout)
	}
	return out, nil
}

type DesktopScreenshot struct {
	Display    string `json:"display"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Bytes      int    `json:"bytes"`
	Truncated  bool   `json:"truncated,omitempty"`
	PNGBase64  string `json:"pngBase64"`
	ViewerHint string `json:"viewerHint,omitempty"`
}

// DesktopScreenshotCapture captures the screen as PNG (scrot, fallback imagemagick import).
func (s *Server) DesktopScreenshotCapture(ctx context.Context, accountID, machineID string) (*DesktopScreenshot, error) {
	p, err := s.ensureDesktopTools(ctx, accountID, machineID, true)
	if err != nil {
		return nil, err
	}
	disp := p.Display
	var cmd strings.Builder
	fmt.Fprintf(&cmd, "export DISPLAY=%s\n", shellQuote(disp))
	fmt.Fprintf(&cmd, "rm -f %s\n", screenshotPath)
	if p.Scrot {
		fmt.Fprintf(&cmd, "scrot -o %s\n", screenshotPath)
	} else {
		fmt.Fprintf(&cmd, "import -window root %s\n", screenshotPath)
	}
	cmd.WriteString("xdotool getdisplaygeometry\n")
	fmt.Fprintf(&cmd, "stat -c%%s %s\n", shellQuote(screenshotPath))

	res, err := s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: cmd.String(), TimeoutSeconds: 60})
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("screenshot capture failed (exit=%d): %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	raw, err := s.readFileContent(ctx, accountID, machineID, screenshotPath)
	if err != nil {
		return nil, fmt.Errorf("read screenshot: %w", err)
	}
	truncated := false
	if len(raw) > maxScreenshotLen {
		raw = raw[:maxScreenshotLen]
		truncated = true
	}
	out := &DesktopScreenshot{
		Display:   disp,
		Bytes:     len(raw),
		Truncated: truncated,
		PNGBase64: base64.StdEncoding.EncodeToString(raw),
	}
	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	if len(lines) >= 1 {
		parts := strings.Fields(lines[0])
		if len(parts) == 2 {
			out.Width = atoi(parts[0])
			out.Height = atoi(parts[1])
		}
	}
	// cleanup best-effort
	_, _ = s.poller.ExecMachine(ctx, accountID, machineID, instabox.ExecInput{Cmd: "rm -f " + shellQuote(screenshotPath), TimeoutSeconds: 15})
	return out, nil
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// readFileContent pulls raw bytes of a machine file through the instabox API.
func (s *Server) readFileContent(ctx context.Context, accountID, machineID, path string) ([]byte, error) {
	return s.poller.ReadMachineFileContent(ctx, accountID, machineID, path, 0, 0)
}

// DesktopControl proxies instabox desktop lifecycle/status actions.
func (s *Server) DesktopControl(ctx context.Context, accountID, machineID, action string, width, height int) (*instabox.Desktop, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "", "status", "install", "start", "takeover", "handback":
	default:
		return nil, fmt.Errorf("unsupported desktop action %q; allowed: status, install, start, takeover, handback", action)
	}
	if action == "start" {
		if width == 0 {
			width = 1280
		}
		if height == 0 {
			height = 800
		}
		if width < 800 || width > 2560 || height < 600 || height > 1600 {
			return nil, errors.New("width must be 800-2560 and height 600-1600")
		}
	}
	return s.poller.MachineDesktop(ctx, accountID, machineID, instabox.DesktopInput{Action: action, Width: width, Height: height})
}

// DesktopViewerLink mints a dashboard desktop viewer link (view-only by default).
func (s *Server) DesktopViewerLink(ctx context.Context, accountID, machineID string, ttlSeconds int, viewOnly bool) (*instabox.DesktopStream, error) {
	if ttlSeconds <= 0 {
		ttlSeconds = 3600
	}
	if ttlSeconds < 60 {
		ttlSeconds = 60
	}
	if ttlSeconds > 86400 {
		ttlSeconds = 86400
	}
	return s.poller.CreateDesktopStream(ctx, accountID, machineID, instabox.DesktopStreamInput{TTLSeconds: ttlSeconds, ViewOnly: viewOnly})
}
