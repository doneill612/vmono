package launcher

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/harness"
	"github.com/doneill612/vmono/internal/testutil"
)

// TestMain drops the session, herdr and tmux variables of the calling shell.
// They would change which launcher auto picks and what gets typed into a pane,
// so a test that wants one sets it itself.
func TestMain(m *testing.M) {
	testutil.UnsetEnv()
	os.Exit(m.Run())
}

// fakeTmux records every tmux command and answers list-sessions with
// sessions, list-windows with windows, new-session with newID and the window
// "@1", new-window with "@9" and display-message with here.
type fakeTmux struct {
	sessions string
	windows  string
	newID    string
	here     string
	calls    [][]string
	attached string
	replace  bool
	message  string
}

// install swaps the tmux seams for the duration of a test.
func (f *fakeTmux) install(t *testing.T) {
	t.Helper()
	origRun, origAttach, origLook := tmuxRun, tmuxAttach, lookPath
	tmuxRun = func(args ...string) (string, error) {
		f.calls = append(f.calls, args)
		switch args[0] {
		case "list-sessions":
			return f.sessions, nil
		case "display-message":
			return f.here + "\n", nil
		case "list-windows":
			return f.windows, nil
		case "new-session":
			return f.newID + "\t@1\n", nil
		case "new-window":
			return "@9\n", nil
		}
		return "", nil
	}
	tmuxAttach = func(target string, replace bool, message string) error {
		f.attached, f.replace, f.message = target, replace, message
		return nil
	}
	lookPath = func(name string) (string, error) {
		if name != "tmux" {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/tmux", nil
	}
	t.Cleanup(func() { tmuxRun, tmuxAttach, lookPath = origRun, origAttach, origLook })
}

// commands returns the subcommand of every recorded call.
func (f *fakeTmux) commands() []string {
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c[0]
	}
	return out
}

// call returns the first recorded call to the subcommand, or nil.
func (f *fakeTmux) call(sub string) []string {
	for _, c := range f.calls {
		if c[0] == sub {
			return c
		}
	}
	return nil
}

func testLaunch() *harness.Launch {
	return &harness.Launch{
		Name:      "claude",
		Dir:       "/pk/pay.ments/work",
		Path:      "/bin/claude",
		Args:      []string{"--resume"},
		Package:   "pay.ments",
		Session:   "work",
		Overrides: map[string]string{"VMONO_SESSION": "work", "VMONO_PACKAGE": "pay.ments"},
	}
}

func TestResolve(t *testing.T) {
	origLook := lookPath
	t.Cleanup(func() { lookPath = origLook })
	have := func(string) (string, error) { return "/usr/bin/tmux", nil }
	missing := func(string) (string, error) { return "", exec.ErrNotFound }

	cases := []struct {
		launcher, tmuxEnv string
		look              func(string) (string, error)
		want              string
		wantErr           bool
	}{
		{"", "", have, "direct", false},
		{"direct", "/tmp/tmux-1/default,1,0", have, "direct", false},
		{"auto", "", have, "direct", false},
		{"auto", "/tmp/tmux-1/default,1,0", have, "tmux", false},
		{"auto", "/tmp/tmux-1/default,1,0", missing, "direct", false},
		{"tmux", "", have, "tmux", false},
		{"tmux", "", missing, "", true},
	}
	for _, c := range cases {
		t.Setenv("TMUX", c.tmuxEnv)
		lookPath = c.look
		got, err := Resolve(config.Config{Launcher: c.launcher})
		if c.wantErr {
			if err == nil {
				t.Errorf("%+v: expected an error", c)
			}
			continue
		}
		if err != nil || got.Name() != c.want {
			t.Errorf("launcher=%q TMUX=%q: got %v, %v; want %s", c.launcher, c.tmuxEnv, got, err, c.want)
		}
	}
}

func TestDirectRunsInPlace(t *testing.T) {
	var got *harness.Launch
	var replace bool
	run := func(l *harness.Launch, r bool) error { got, replace = l, r; return errors.New("boom") }
	l := testLaunch()
	res, err := Direct{}.Launch(l, Opts{Replace: true, RunDirect: run})
	if res != HandedOff || err == nil || err.Error() != "boom" || got != l || !replace {
		t.Errorf("direct = %v, %v, launched %v replace=%v", res, err, got, replace)
	}
}

// TestTmuxCreatesTagsAndSwitches pins the commands for a session that has no
// tmux session yet, from inside tmux: create detached at the session root
// with vmono's env, tag it, then switch the client to it by id.
func TestTmuxCreatesTagsAndSwitches(t *testing.T) {
	f := &fakeTmux{sessions: "$0\t\n$1\tother/work\n", newID: "$7"}
	f.install(t)
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("PATH", "/my/bin")

	res, err := Tmux{}.Launch(testLaunch(), Opts{Replace: true})
	if err != nil || res != Elsewhere {
		t.Fatalf("launch = %v, %v", res, err)
	}
	if want := []string{"list-sessions", "new-session", "set-option", "set-option", "switch-client"}; !slices.Equal(f.commands(), want) {
		t.Fatalf("commands = %v, want %v", f.commands(), want)
	}
	want := []string{
		"new-session", "-d", "-P", "-F", "#{session_id}\t#{window_id}", "-s", "pay_ments/work", "-c", "/pk/pay.ments/work",
		"-e", "PATH=/my/bin", "-e", "VMONO_PACKAGE=pay.ments", "-e", "VMONO_SESSION=work",
		"/bin/claude", "--resume",
	}
	if got := f.call("new-session"); !slices.Equal(got, want) {
		t.Errorf("new-session =\n  %q\nwant\n  %q", got, want)
	}
	if got := f.call("set-option"); !slices.Equal(got, []string{"set-option", "-t", "$7", TagOption, "pay.ments/work"}) {
		t.Errorf("set-option = %q", got)
	}
	if got := f.call("switch-client"); !slices.Equal(got, []string{"switch-client", "-t", "$7"}) {
		t.Errorf("switch-client = %q", got)
	}
	if f.attached != "" {
		t.Error("must not attach from inside tmux")
	}
}

// TestTmuxReusesTaggedSession pins that a vmono session that already has a
// tmux session goes straight to it, found by tag even under another name,
// and never starts a second harness.
func TestTmuxReusesTaggedSession(t *testing.T) {
	f := &fakeTmux{sessions: "$2\tpay.ments/work\n", windows: "@3\t\n"}
	f.install(t)
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")

	if res, err := (Tmux{}).Launch(testLaunch(), Opts{}); err != nil || res != Elsewhere {
		t.Fatalf("launch = %v, %v", res, err)
	}
	if want := []string{"list-sessions", "list-windows", "select-window", "switch-client"}; !slices.Equal(f.commands(), want) {
		t.Fatalf("commands = %v, want %v", f.commands(), want)
	}
	if got := f.call("switch-client"); got[2] != "$2" {
		t.Errorf("switched to %q, want $2", got[2])
	}
}

// TestTmuxAttachesFromOutside pins that outside tmux the terminal is handed
// to `tmux attach`, honoring the caller's choice to replace vmono.
func TestTmuxAttachesFromOutside(t *testing.T) {
	f := &fakeTmux{newID: "$4"}
	f.install(t)
	t.Setenv("TMUX", "")

	res, err := Tmux{}.Launch(testLaunch(), Opts{Replace: true})
	if err != nil || res != HandedOff {
		t.Fatalf("launch = %v, %v", res, err)
	}
	if f.attached != "$4" || !f.replace {
		t.Errorf("attached %q replace=%v, want $4 and replace", f.attached, f.replace)
	}
	if f.call("switch-client") != nil {
		t.Error("must not switch-client from outside tmux")
	}
}

// TestTmuxReportsAHarnessThatExitsAtOnce pins the hint given when the new
// session is already gone by the time vmono tags it.
func TestTmuxReportsAHarnessThatExitsAtOnce(t *testing.T) {
	f := &fakeTmux{newID: "$5"}
	f.install(t)
	inner := tmuxRun
	tmuxRun = func(args ...string) (string, error) {
		if args[0] == "set-option" {
			return "", errors.New("tmux set-option: can't find session: $5")
		}
		return inner(args...)
	}
	_, err := Tmux{}.Launch(testLaunch(), Opts{})
	if err == nil || !strings.Contains(err.Error(), "VMONO_LAUNCHER=direct vmono open pay.ments/work") {
		t.Errorf("err = %v", err)
	}
}

// TestTmuxNoSwitchLeavesTheUserInPlace pins that with switching off the tmux
// session is still created and tagged, but the client is neither switched
// nor attached: inside tmux the user is told through the status line, and
// either way the result lets a TUI quit.
func TestTmuxNoSwitchLeavesTheUserInPlace(t *testing.T) {
	for _, inside := range []bool{true, false} {
		f := &fakeTmux{newID: "$7"}
		f.install(t)
		env := ""
		if inside {
			env = "/tmp/tmux-1/default,1,0"
		}
		t.Setenv("TMUX", env)

		res, err := Tmux{NoSwitch: true}.Launch(testLaunch(), Opts{Replace: true})
		if err != nil || res != Elsewhere {
			t.Fatalf("inside=%v: launch = %v, %v", inside, res, err)
		}
		if f.call("switch-client") != nil || f.attached != "" {
			t.Errorf("inside=%v: must neither switch nor attach (calls %v, attached %q)", inside, f.commands(), f.attached)
		}
		if f.call("set-option") == nil {
			t.Errorf("inside=%v: the session must still be created and tagged: %v", inside, f.commands())
		}
		msg := f.call("display-message")
		if inside {
			if msg == nil || !strings.Contains(msg[1], `"pay_ments/work"`) {
				t.Errorf("inside tmux the status line should name the session: %q", msg)
			}
		} else if msg != nil {
			t.Errorf("display-message needs a client; outside tmux there is none: %q", msg)
		}
	}
}

// TestResolveCarriesTheSwitchSetting pins that tmux_switch = false reaches
// the launcher, for both an explicit tmux launcher and auto.
func TestResolveCarriesTheSwitchSetting(t *testing.T) {
	origLook := lookPath
	lookPath = func(string) (string, error) { return "/usr/bin/tmux", nil }
	t.Cleanup(func() { lookPath = origLook })
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	for _, name := range []string{config.LauncherTmux, config.LauncherAuto} {
		for _, sw := range []bool{true, false} {
			got, err := Resolve(config.Config{Launcher: name, TmuxSwitch: sw})
			tm, ok := got.(Tmux)
			if err != nil || !ok || tm.NoSwitch == sw {
				t.Errorf("launcher=%s tmux_switch=%v: got %#v, %v", name, sw, got, err)
			}
		}
	}
}

func TestTmuxSessionName(t *testing.T) {
	for in, want := range map[string]string{
		"payments/work": "payments/work",
		"v1.2/fix:it":   "v1_2/fix_it",
	} {
		if got := TmuxSessionName(in); got != want {
			t.Errorf("TmuxSessionName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTmuxRunsASelfLaunch(t *testing.T) {
	f := &fakeTmux{newID: "$7"}
	f.install(t)
	t.Setenv("TMUX", "x")
	orig := selfPath
	t.Cleanup(func() { selfPath = orig })
	selfPath = func() (string, error) { return "/bin/vmono", nil }
	l, err := SelfLaunch("claude", "/pk/pay", "pay", ".init", []string{"package", "init", "pay"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (Tmux{}).Launch(l, Opts{}); err != nil {
		t.Fatal(err)
	}
	got := f.call("new-session")
	if tail := got[len(got)-4:]; !slices.Equal(tail, []string{"/bin/vmono", "package", "init", "pay"}) {
		t.Errorf("new-session = %v", got)
	}
	for _, want := range []string{"pay/_init", "/pk/pay", "VMONO_LAUNCHER=direct", "VMONO_AUTHOR="} {
		if !slices.Contains(got, want) {
			t.Errorf("new-session lacks %q: %v", want, got)
		}
	}
	f.sessions, f.windows, f.calls = "$7\tpay/.init\n", "@1\t"+RoleHarness+"\n", nil
	if _, err := (Tmux{}).Launch(l, Opts{}); err != nil || f.call("new-session") != nil {
		t.Errorf("a second launch should go to the first: %v %v", f.calls, err)
	}
}

func TestLiveHidesTheInitWorkspace(t *testing.T) {
	root := t.TempDir()
	l := Live{agents: []liveAgent{
		{resolvePath(root + "/.init"), Running}, {resolvePath(root), Running}, {resolvePath(root + "/work"), Running},
	}}
	if got := l.Sessions(root); len(got) != 1 || got["work"] == "" {
		t.Errorf("sessions = %v", got)
	}
}

// shellTestLaunch is testLaunch asking for a shell.
func shellTestLaunch() *harness.Launch {
	l := testLaunch()
	l.Name, l.Shell, l.Path, l.Args = "shell", true, "/bin/zsh", nil
	return l
}

// TestTmuxShells pins that a shell launch creates the tmux session when there
// is none and otherwise always adds a window, tagged as a shell either way.
func TestTmuxShells(t *testing.T) {
	for _, tc := range []struct{ sessions, creates, window string }{
		{"", "new-session", "@1"},
		{"$2\tpay.ments/work\n", "new-window", "@9"},
	} {
		f := &fakeTmux{sessions: tc.sessions, newID: "$7"}
		f.install(t)
		t.Setenv("TMUX", "x")
		if _, err := (Tmux{}).Launch(shellTestLaunch(), Opts{}); err != nil {
			t.Fatal(err)
		}
		got := f.call(tc.creates)
		if got == nil || got[len(got)-1] != "/bin/zsh" || f.call("list-windows") != nil {
			t.Errorf("%s = %q, commands %v", tc.creates, got, f.commands())
		}
		want := []string{"set-option", "-w", "-t", tc.window, RoleOption, RoleShell}
		if !slices.ContainsFunc(f.calls, func(c []string) bool { return slices.Equal(c, want) }) {
			t.Errorf("window not tagged %q: %v", want, f.calls)
		}
	}
}

// TestTmuxFindsTheHarnessWindow pins which window a harness launch goes to.
func TestTmuxFindsTheHarnessWindow(t *testing.T) {
	for _, tc := range []struct{ name, windows, want string }{
		{"tagged", "@2\tshell\n@3\tharness\n", "@3"},
		{"from before roles", "@2\t\n@3\t\n", "@2"},
		{"only shells", "@2\tshell\n", "@9"},
		{"a window of the user's", "@2\tshell\n@3\t\n", "@9"},
	} {
		f := &fakeTmux{sessions: "$2\tpay.ments/work\n", windows: tc.windows}
		f.install(t)
		t.Setenv("TMUX", "x")
		if _, err := (Tmux{}).Launch(testLaunch(), Opts{}); err != nil {
			t.Fatal(err)
		}
		if got := f.call("select-window"); got == nil || got[2] != tc.want {
			t.Errorf("%s: selected %q, want %s", tc.name, got, tc.want)
		}
		if made := f.call("new-window") != nil; made != (tc.want == "@9") {
			t.Errorf("%s: new window = %v", tc.name, made)
		}
	}
}

// recorded makes a launch note every Opened call it gets.
func recorded(l *harness.Launch) (*harness.Launch, *[]bool) {
	var calls []bool
	l.OnOpen = func(started bool) { calls = append(calls, started) }
	return l, &calls
}

// TestTmuxRecordsALaunchOnce checks that a launch is recorded once, saying
// whether it started the harness or went to one that was running.
func TestTmuxRecordsALaunchOnce(t *testing.T) {
	for name, c := range map[string]struct {
		fake    fakeTmux
		started bool
	}{
		"new session":    {fakeTmux{newID: "$1"}, true},
		"harness window": {fakeTmux{sessions: "$1\tpay.ments/work\n", windows: "@1\t" + RoleHarness + "\n"}, false},
		"only a shell":   {fakeTmux{sessions: "$1\tpay.ments/work\n", windows: "@1\t" + RoleShell + "\n"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("TMUX", "x")
			c.fake.install(t)
			l, calls := recorded(testLaunch())
			if _, err := (Tmux{}).Launch(l, Opts{}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(*calls, []bool{c.started}) {
				t.Errorf("recorded %v, want [%v]", *calls, c.started)
			}
		})
	}
}

// TestTmuxSaysAConversationWasNotOpened checks that asking for a conversation
// while a harness runs goes to the harness and says so, and that a plain launch
// says nothing.
func TestTmuxSaysAConversationWasNotOpened(t *testing.T) {
	for _, start := range []harness.Start{{}, {Mode: harness.ModeResume, ID: "abc"}, {Mode: harness.ModeContinue}} {
		for _, inside := range []string{"x", ""} {
			t.Setenv("TMUX", inside)
			f := &fakeTmux{sessions: "$1\tpay.ments/work\n", windows: "@1\t" + RoleHarness + "\n"}
			f.install(t)
			l := testLaunch()
			l.Start = start
			if _, err := (Tmux{}).Launch(l, Opts{}); err != nil {
				t.Fatal(err)
			}
			if f.call("new-window") != nil || f.call("new-session") != nil {
				t.Errorf("%+v started a second harness: %v", start, f.commands())
			}
			said := f.message
			if inside != "" {
				said = ""
				if call := f.call("display-message"); call != nil {
					said = call[1]
				}
			}
			if want := start.Mode != harness.ModeNew; strings.Contains(said, "already running") != want {
				t.Errorf("%+v, TMUX=%q: said %q", start, inside, said)
			}
		}
	}
}
