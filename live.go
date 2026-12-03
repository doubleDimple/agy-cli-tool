package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const liveDirEnv = "AGY_HUD_LIVE_DIR"

func runTerminalSession(command string, args []string) error {
	tmux, screen, err := terminalBackends(runtime.GOOS, command, os.Getenv("AGY_HUD_LIVE_BACKEND"))
	if err != nil {
		return err
	}
	agy, err := exec.LookPath("agy")
	if err != nil {
		return fmt.Errorf("agy-hud %s requires agy on PATH", command)
	}
	if tmux == "" && screen == "" {
		// The installed agy status callback draws the orbit in the native UI.
		cmd := exec.Command(agy, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	return runLive(agy, tmux, screen, args)
}

func terminalBackends(platform, command, requested string) (tmux, screen string, err error) {
	if platform == "windows" {
		if command == "pet" {
			return "", "", nil
		}
		return "", "", errors.New("agy-hud live requires tmux or GNU Screen on Unix. Use agy-hud pet in a Windows terminal")
	}
	tmux, err = selectedLiveTmux(requested)
	if err != nil {
		if command == "pet" && requested == "tmux" {
			return "", "", nil
		}
		return "", "", err
	}
	if tmux != "" {
		return tmux, "", nil
	}
	screen, err = exec.LookPath("screen")
	if err != nil {
		if command == "pet" {
			return "", "", nil
		}
		return "", "", errors.New("agy-hud live requires tmux 3.2 or newer or GNU Screen on PATH. Use agy-hud pet for the native status line")
	}
	return "", screen, nil
}

// The multiplexer reserves the pet's rows. agy retains its terminal and input.
func runLive(agy, tmux, screen string, args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// Screen's Unix socket must fit into sockaddr_un even on systems with a
	// long TMPDIR. A private socket directory also isolates this session.
	dir, err := os.MkdirTemp("/tmp", "agy-orbit-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	args, err = liveArgs(args, self, dir)
	if err != nil {
		return err
	}
	// Screen 4's OSC/DCS handlers cannot pass full Unicode titles. The
	// foreground launcher forwards only freshly sanitized titles to its tty.
	titleSocket := &net.UnixAddr{Name: filepath.Join(dir, "title.sock"), Net: "unixgram"}
	titles, err := net.ListenUnixgram("unixgram", titleSocket)
	if err != nil {
		return err
	}
	defer titles.Close()
	go relayLiveTitles(titles, os.Stdout)
	if tmux != "" {
		return runTmuxLive(tmux, agy, dir, args)
	}
	socketDir := filepath.Join(dir, "socket")
	if err := os.Mkdir(socketDir, 0700); err != nil {
		return err
	}
	// A symlink with a generated path avoids interpolating user-provided paths
	// into screenrc, whose syntax and quoting differ from the shell.
	feed := filepath.Join(dir, "hud")
	if err := os.Symlink(self, feed); err != nil {
		return err
	}
	rc := filepath.Join(dir, "screenrc")
	cfg := "startup_message off\nautodetach off\nsorendition = dd\n" +
		"escape ^^^^\naltscreen on\n" +
		"backtick 1 0 0 " + feed + " live-feed\n" +
		"hardstatus alwayslastline '%{= dd}%=%1` '\n"
	if err := os.WriteFile(rc, []byte(cfg), 0600); err != nil {
		return err
	}
	cmd := exec.Command(screen, append([]string{"-U", "-m", "-c", rc, "-S", "orbit", agy}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), liveDirEnv+"="+dir, "AGY_HUD_LIVE_BACKEND=screen", "SCREENDIR="+socketDir)
	// Quit this private server if the attaching Screen client exits early.
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		quit := exec.CommandContext(ctx, screen, "-S", "orbit", "-X", "quit")
		quit.Env = cmd.Env
		_ = quit.Run()
	}()
	return waitLiveProcess(cmd)
}

func selectedLiveTmux(requested string) (string, error) {
	switch requested {
	case "screen":
		return "", nil
	case "", "auto", "tmux":
		tmux := findLiveTmux()
		if requested == "tmux" && tmux == "" {
			return "", errors.New("AGY_HUD_LIVE_BACKEND=tmux requires tmux 3.2 or newer on PATH")
		}
		return tmux, nil
	default:
		return "", fmt.Errorf("unknown AGY_HUD_LIVE_BACKEND %q (use auto, screen or tmux)", requested)
	}
}

func waitLiveProcess(cmd *exec.Cmd) error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-signals:
		_ = cmd.Process.Signal(syscall.SIGHUP)
		select {
		case <-done:
		case <-time.After(time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		return nil
	}
}

func liveArgs(args []string, exe, dir string) ([]string, error) {
	options, err := hudArgs(args, exe, "live-capture")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "session-settings.json")
	if err := writeAtomic(path, []byte(options[1]), 0600); err != nil {
		return nil, err
	}
	options[1] = path
	return options, nil
}

// Return the normalized override as the first flag/value pair. A caller can
// materialize its JSON in a private file before executing the child.
func hudArgs(args []string, exe, statusMode string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	saved, _, err := readSettingsObject(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"))
	if err != nil {
		return nil, err
	}
	overrides := map[string]json.RawMessage{}
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		parts := strings.SplitN(arg, "=", 2)
		flag, value := parts[0], ""
		inline := len(parts) == 2
		if inline {
			value = parts[1]
		}
		if flag != "--settings" && flag != "-settings" {
			rest = append(rest, arg)
			continue
		}
		if !inline {
			i++
			if i >= len(args) {
				return nil, errors.New("--settings requires JSON or a file")
			}
			value = args[i]
		}
		data := []byte(value)
		if !strings.HasPrefix(strings.TrimSpace(value), "{") {
			var err error
			data, err = os.ReadFile(value)
			if err != nil {
				return nil, fmt.Errorf("read --settings: %w", err)
			}
		}
		if err := json.Unmarshal(data, &overrides); err != nil || overrides == nil {
			return nil, errors.New("--settings must contain a JSON object")
		}
	}
	for key, mode := range map[string]string{"statusLine": statusMode, "title": "title"} {
		fields := hudFields(saved[key])
		for field, value := range hudFields(overrides[key]) {
			fields[field] = value
		}
		fields["type"] = json.RawMessage(`"command"`)
		fields["command"], _ = json.Marshal(shellPath(exe) + " " + mode)
		fields["enabled"] = json.RawMessage("true")
		if key == "statusLine" {
			fields["stack_with_default"] = json.RawMessage("true")
		}
		overrides[key], _ = json.Marshal(fields)
	}
	data, err := json.Marshal(overrides)
	if err != nil {
		return nil, err
	}
	return append([]string{"--settings", string(data)}, rest...), nil
}

func liveStateFile() (string, error) {
	dir := os.Getenv(liveDirEnv)
	if dir == "" {
		return "", errors.New("this command runs inside agy-hud live")
	}
	return filepath.Join(dir, "activity"), nil
}

// Older GNU Screen versions interpret backtick strings a byte at a time.
// Keep the full Unicode HUD in agy's own window, and send just a small,
// portable ASCII indicator to the reserved last row.
type liveActivity struct {
	State     string `json:"state"`
	Planning  bool   `json:"planning,omitempty"`
	Confirm   bool   `json:"confirm,omitempty"`
	DoneUntil int64  `json:"done_until,omitempty"`
	Summary   string `json:"summary,omitempty"`
}

func captureLive(in io.Reader, out io.Writer, lang string) error {
	path, err := liveStateFile()
	if err != nil {
		return err
	}
	now := time.Now()
	s, err := readSnapshot(in, now, lang)
	if err != nil {
		return err
	}
	s.Lang = lang
	s.ASCII = os.Getenv("AGY_HUD_ASCII") == "1"
	// Write the activity before the optional Git lookup for prompt feedback.
	_ = trackPet(&s, now)
	s.State = petActivity(s)
	activity := liveActivity{State: s.State, Planning: s.Planning, Confirm: s.Confirm, DoneUntil: s.DoneUntil}
	switch s.State {
	case "thinking", "working", "planning", "tool_use", "idle", "reviewing", "initializing", "authenticating", "error":
	default:
		activity.State = "unknown"
	}
	if activity.DoneUntil > now.Unix() {
		if s.TurnInput != nil || s.TurnOutput != nil {
			activity.Summary = tokenDisplay("en", s.TurnInput, s.TurnOutput)
		}
		for _, field := range strings.Fields(s.QuotaValue) {
			if strings.HasSuffix(field, "%") && strings.Trim(field, "0123456789.%") == "" {
				activity.Summary = strings.TrimSpace(activity.Summary + "  Q " + field)
				break
			}
		}
	}
	data, err := json.Marshal(activity)
	if err != nil {
		return err
	}
	if err := writeAtomic(path, data, 0600); err != nil {
		return err
	}
	if os.Getenv("AGY_HUD_LIVE_BACKEND") == "tmux" {
		completeGitState(&s)
		if err := writeTmuxSnapshot(filepath.Dir(path), s); err != nil {
			return err
		}
	}
	s.Host = sshHost()
	socket := filepath.Join(filepath.Dir(path), "title.sock")
	if conn, err := net.DialTimeout("unixgram", socket, 50*time.Millisecond); err == nil {
		_ = conn.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
		_, _ = io.WriteString(conn, renderTitle(s))
		_ = conn.Close()
	}
	// The independent row owns the orbit and the timed usage summary.
	// Keep a single localized project/activity label in the agy prompt.
	width := hudContentWidth(s.Width)
	label := petLabel(s, petPhase(s.State, s.Planning, s.Confirm, false), false)
	label = shortenLabel(label, width)
	project := cleanLabel(s.Project)
	if room := width - columns(label) - 3; room > 0 && project != "" {
		label = shortenLabel(project, room) + " · " + label
	}
	_, err = fmt.Fprintln(out, strings.Repeat(" ", width-columns(label))+label)
	return err
}

func relayLiveTitles(socket *net.UnixConn, out io.Writer) {
	var buffer [4096]byte
	var previous string
	for {
		n, _, err := socket.ReadFromUnix(buffer[:])
		if err != nil {
			return
		}
		title := cleanLabel(string(buffer[:n]))
		if title != "" && title != previous {
			if _, err := io.WriteString(out, "\x1b]2;"+title+"\a"); err != nil {
				return
			}
			previous = title
		}
	}
}

// Screen refreshes hardstatus on each complete output line. Poll only the
// private activity snapshot, independent of the frequency of agy's callbacks.
func feedLive(out io.Writer, lang string) error {
	path, err := liveStateFile()
	if err != nil {
		return err
	}
	var previous string
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		activity := liveActivity{State: "initializing"}
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &activity)
		} else if os.IsNotExist(err) {
			if _, err := os.Stat(filepath.Dir(path)); os.IsNotExist(err) {
				return nil
			}
		}
		icon := activity.footer(time.Now())
		if icon != previous {
			if _, err := fmt.Fprintln(out, icon); err != nil {
				return err
			}
			previous = icon
		}
		<-ticker.C
	}
}

func (activity liveActivity) footer(now time.Time) string {
	finished := activity.DoneUntil > now.Unix()
	icon := petGlyph(activity.State, activity.Planning, activity.Confirm, finished, now.UnixNano()/int64(250*time.Millisecond))
	if activity.Confirm {
		icon += " [!]"
	}
	if finished && activity.Summary != "" {
		icon += "  " + activity.Summary
	}
	return icon
}
