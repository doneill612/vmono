package launcher

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/harness"
)

// TagOption is the tmux session option vmono sets on every session it
// creates, holding the vmono session it belongs to as "pkg/session". Sessions
// are found by this tag rather than by name, so a session the user renamed
// is still found, and one of the user's own that happens to share the name is
// never mistaken for vmono's.
const TagOption = "@vmono_session"

// RoleOption is the tmux window option vmono sets on every window it creates,
// saying what the window was opened for: RoleHarness or RoleShell.
const RoleOption = "@vmono_role"

// The values of RoleOption.
const (
	RoleHarness = "harness"
	RoleShell   = "shell"
)

// Tmux gives each vmono session a tmux session of its own, with a window for
// its harness and one for every shell opened in it.
//
// The tmux session is named after the vmono session, "pkg/session", with the
// characters tmux forbids in names ('.' and ':') replaced by '_', and tagged
// with TagOption. Each window is tagged with RoleOption. Launching:
//
//  1. looks for a tmux session tagged with this vmono session, and if there
//     is none, creates one detached at the session root running the harness or
//     shell, then tags it. If there is one, a harness launch selects its
//     harness window, adding one only when it has none, and a shell launch
//     always adds a window;
//  2. moves the user there: inside tmux the current client is switched to
//     it, and vmono's own terminal is left alone (Elsewhere); outside tmux
//     vmono attaches to it, replacing itself with `tmux attach` when
//     Opts.Replace allows (HandedOff).
//
// With NoSwitch (the `tmux_switch = false` setting), step 2 is replaced by
// a notice: the user stays in the tmux session they are in, or at their
// shell, and is told the name of the session that was started or found.
// Inside tmux the notice is shown in the client's status line with
// `display-message`, since vmono may be running in a popup whose own output
// disappears as it closes; it is also printed to standard error, which is
// where it appears outside tmux. The result is Elsewhere, so a TUI quits.
//
// An existing harness window is reused as is, so arguments passed through
// `vmono open -- ARGS` only apply when it is created, and a launch that asked
// to continue, resume or pick a conversation goes to it and says it did not. The harness is its
// window's only process: when it exits, tmux closes the window, and the
// session with it unless shells are still open, just as a direct launch
// returns to the shell.
//
// tmux starts each window from its server's environment, not vmono's, so the
// VMONO_* variables, the harness's own env and vmono's PATH are passed with
// `new-session -e`. PATH is included so the agent finds the same tools it
// would in a direct launch, even when the tmux server was started from an
// older shell. `-e` needs tmux 3.0 or newer.
type Tmux struct {
	// NoSwitch leaves the user where they are after the tmux session is
	// created or found, and reports it with a notice instead.
	NoSwitch bool
}

// Name implements Launcher.
func (Tmux) Name() string { return config.LauncherTmux }

// tmuxRun runs a tmux command and returns its standard output. A failure's
// error carries tmux's own message. It is a variable so tests can record the
// commands instead of driving a real tmux server.
var tmuxRun = func(args ...string) (string, error) {
	cmd := exec.Command("tmux", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("tmux %s: %s", args[0], msg)
		}
		return "", fmt.Errorf("tmux %s: %w", args[0], err)
	}
	return string(out), nil
}

// tmuxAttach attaches the current terminal to a tmux session. With replace
// it replaces vmono with `tmux attach-session` where exec is supported, and
// otherwise runs it as a child until the client detaches. It is a variable
// so tests can observe the attach.
var tmuxAttach = func(target string, replace bool, message string) error {
	path, err := lookPath("tmux")
	if err != nil {
		return fmt.Errorf("tmux not found on PATH")
	}
	argv := []string{"tmux", "attach-session", "-t", target}
	// A message printed before attaching is covered at once, so tmux shows it.
	if message != "" {
		argv = append(argv, ";", "display-message", message)
	}
	if replace {
		if err := execReplace(path, argv); !errors.Is(err, errReplaceUnsupported) {
			return err
		}
	}
	cmd := exec.Command(path, argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// errReplaceUnsupported tells tmuxAttach to fall back to a child process.
var errReplaceUnsupported = errors.New("exec replacement unsupported")

// Launch implements Launcher. See Tmux for the steps.
func (t Tmux) Launch(l *harness.Launch, opts Opts) (Result, error) {
	tag := l.Package + "/" + l.Session
	id, err := findTmuxSession(tag)
	if err != nil {
		return HandedOff, err
	}
	message := ""
	if id == "" {
		if id, err = createTmuxSession(l, tag); err != nil {
			return HandedOff, err
		}
		l.Opened(true)
	} else {
		window, started, err := tmuxWindow(id, l)
		if err != nil {
			return HandedOff, err
		}
		l.Opened(started)
		if !started && refused(l) {
			message = "vmono: " + stillRunning
			fmt.Fprintln(os.Stderr, message)
		}
		// Selecting a window would move a user who is already in the session.
		if !t.NoSwitch {
			if _, err := tmuxRun("select-window", "-t", window); err != nil {
				return HandedOff, err
			}
		}
	}
	inside := os.Getenv("TMUX") != ""
	if t.NoSwitch {
		notifyTmux(l, tag, inside)
		if message != "" && inside {
			_, _ = tmuxRun("display-message", message)
		}
		return Elsewhere, nil
	}
	if inside {
		if _, err := tmuxRun("switch-client", "-t", id); err != nil {
			return HandedOff, err
		}
		if message != "" {
			_, _ = tmuxRun("display-message", message)
		}
		return Elsewhere, nil
	}
	return HandedOff, tmuxAttach(id, opts.Replace, message)
}

// Find implements Closer. The tmux session must carry the tag and have been
// started at dir, so one that belongs to a package of the same name under
// another package root is left alone.
func (Tmux) Find(tag, dir string) (*Place, error) {
	out, err := tmuxRun("list-sessions", "-F", "#{session_id}\t#{"+TagOption+"}\t#{session_path}")
	if err != nil {
		return nil, nil // no server, so nothing is running
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(strings.TrimRight(line, "\r"), "\t", 3)
		if len(f) != 3 || f[1] != tag || !samePath(f[2], dir) {
			continue
		}
		inside := false
		if os.Getenv("TMUX") != "" {
			here, err := tmuxRun("display-message", "-p", "#{session_id}")
			if err != nil {
				return nil, err
			}
			inside = strings.TrimSpace(here) == f[0]
		}
		return &Place{Name: fmt.Sprintf("tmux session %q", TmuxSessionName(tag)), Inside: inside, Close: func() error {
			if inside {
				leaveTmuxSession()
			}
			_, err := tmuxRun("kill-session", "-t", f[0])
			return err
		}}, nil
	}
	return nil, nil
}

// leaveTmuxSession switches the client vmono runs in to the tmux session it was
// in before, or else to the next one, since tmux detaches a client whose session
// is killed. With no other session there is nowhere to go.
func leaveTmuxSession() {
	if _, err := tmuxRun("switch-client", "-l"); err != nil {
		_, _ = tmuxRun("switch-client", "-n")
	}
}

// notice says what was opened, for a launcher that tells the user where it is.
func notice(l *harness.Launch) string {
	if l.Shell {
		return "a shell is open"
	}
	return l.Name + " is running"
}

// notifyTmux tells the user which tmux session the launch is in when
// they were not taken there. Inside tmux it also shows the message in the
// client's status line, best effort: a failure to show it is not a failure
// to launch. The standard error copy names how to get there from where the
// user is, which differs inside and outside tmux.
func notifyTmux(l *harness.Launch, tag string, inside bool) {
	name := TmuxSessionName(tag)
	if inside {
		msg := fmt.Sprintf("vmono: %s in tmux session %q (prefix + s to switch)", notice(l), name)
		_, _ = tmuxRun("display-message", msg)
		fmt.Fprintln(os.Stderr, msg)
		return
	}
	fmt.Fprintf(os.Stderr, "vmono: %s in tmux session %q; attach with: tmux attach -t %s\n", notice(l), name, name)
}

// findTmuxSession returns the id (such as "$3") of the tmux session tagged
// with tag, or "" when there is none. A tmux with no server running yet
// fails to list sessions; that, like any other listing failure, is treated
// as having none, and a real problem with tmux surfaces when the session is
// created.
func findTmuxSession(tag string) (string, error) {
	out, err := tmuxRun("list-sessions", "-F", "#{session_id}\t#{"+TagOption+"}")
	if err != nil {
		return "", nil
	}
	for _, line := range strings.Split(out, "\n") {
		id, got, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if ok && got == tag {
			return id, nil
		}
	}
	return "", nil
}

// createTmuxSession starts the harness or shell in a new detached tmux session
// at the session root, tags the session and its window, and returns the
// session's id. Ids are used as targets from here on, so nothing depends on how
// tmux matches names.
func createTmuxSession(l *harness.Launch, tag string) (string, error) {
	out, err := tmuxRun(startArgs(l, "new-session", "-d", "-P", "-F", "#{session_id}\t#{window_id}", "-s", TmuxSessionName(tag))...)
	if err != nil {
		return "", err
	}
	id, window, _ := strings.Cut(strings.TrimSpace(out), "\t")
	if _, err := tmuxRun("set-option", "-t", id, TagOption, tag); err != nil {
		if l.Shell {
			return "", fmt.Errorf("tmux session for %s ended as soon as it started, so the shell %s probably exited at once (%w)", tag, l.Path, err)
		}
		again := "open " + tag
		if l.Self != nil {
			again = shellLine(l.Self)
		}
		return "", fmt.Errorf("tmux session for %s ended as soon as it started, so the harness probably exited at once; "+
			"run `VMONO_LAUNCHER=direct vmono %s` to see why (%w)", tag, again, err)
	}
	tagTmuxWindow(window, l)
	return id, nil
}

// tmuxWindow returns the window of an existing tmux session to show for a
// launch: the harness's own for a harness, if it has one, and otherwise a new
// one, in which case started is true.
func tmuxWindow(id string, l *harness.Launch) (window string, started bool, err error) {
	if !l.Shell {
		out, err := tmuxRun("list-windows", "-t", id, "-F", "#{window_id}\t#{"+RoleOption+"}")
		if err != nil {
			return "", false, err
		}
		var windows []tmuxRole
		for _, line := range strings.Split(out, "\n") {
			if window, role, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t"); ok {
				windows = append(windows, tmuxRole{window, role})
			}
		}
		if window := harnessWindow(windows); window != "" {
			return window, false, nil
		}
	}
	// The trailing colon makes tmux read the id as a session, not a window.
	out, err := tmuxRun(startArgs(l, "new-window", "-d", "-P", "-F", "#{window_id}", "-t", id+":")...)
	if err != nil {
		return "", false, err
	}
	window = strings.TrimSpace(out)
	tagTmuxWindow(window, l)
	return window, true, nil
}

// startArgs completes a new-session or new-window command with the directory,
// the environment and the program of a launch.
func startArgs(l *harness.Launch, args ...string) []string {
	args = append(args, "-c", l.Dir)
	for _, kv := range launchEnv(l) {
		args = append(args, "-e", kv)
	}
	args = append(args, l.Path)
	return append(args, l.Args...)
}

// tagTmuxWindow records what a new window was opened for, best effort: a window
// that is already gone, since its program exited at once, has nothing to tag.
func tagTmuxWindow(window string, l *harness.Launch) {
	role := RoleHarness
	if l.Shell {
		role = RoleShell
	}
	_, _ = tmuxRun("set-option", "-w", "-t", window, RoleOption, role)
}

// tmuxRole is one window of a tmux session and its RoleOption.
type tmuxRole struct{ window, role string }

// harnessWindow returns the window of a tmux session that runs its harness, or
// "". A session none of whose windows has a role was made before vmono tagged
// them, when the harness was all there was, so its first window is taken. In
// any other, an untagged window is one the user opened.
func harnessWindow(windows []tmuxRole) string {
	for _, w := range windows {
		if w.role == RoleHarness {
			return w.window
		}
	}
	for _, w := range windows {
		if w.role != "" {
			return ""
		}
	}
	if len(windows) == 0 {
		return ""
	}
	return windows[0].window
}

// TmuxSessionName turns "pkg/session" into a valid tmux session name by
// replacing the characters tmux reserves in names, '.' and ':', with '_'.
func TmuxSessionName(tag string) string {
	return strings.NewReplacer(".", "_", ":", "_").Replace(tag)
}
