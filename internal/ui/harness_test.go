package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestMain turns auto-refresh off: its tick would make every drain wait out
// runWithTimeout. Its own tests turn it on.
func TestMain(m *testing.M) {
	autoRefresh = false
	os.Exit(m.Run())
}

// testRepo creates a repo on "main" with one commit and returns its path.
func testRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q", "--initial-branch=main")
	run("config", "user.name", "T")
	run("config", "user.email", "t@example.com")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-q", "-m", "first")
	run("branch", "feature")
	return dir
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// drain executes cmd and feeds every resulting message back into the app,
// recursively, the way the Bubble Tea runtime would. Only the app's own
// messages are fed back; self-rescheduling ticks and blinks are dropped.
func drain(t *testing.T, a *App, cmd tea.Cmd) {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 200 {
			t.Fatal("message loop did not settle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		mm := runWithTimeout(c)
		switch m := mm.(type) {
		case nil:
		case tea.BatchMsg:
			queue = append(queue, m...)
		case branchesMsg, statusMsg, logMsg, stashMsg, reflogMsg, worktreesMsg, compareMsg, detailMsg, renderedMsg, resizeSettledMsg, opDoneMsg, amendMsg, integrateMsg, cleanupMsg, pickMsg, rebaseScanMsg, rebaseMessageMsg, stagedMsg, forcePreviewMsg:
			_, next := a.Update(m)
			queue = append(queue, next)
		default:
			// spinner ticks and cursor blinks reschedule themselves forever
		}
	}
}

func press(t *testing.T, a *App, keys ...string) {
	t.Helper()
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "ctrl+s":
			msg = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
		default:
			r := []rune(k)
			msg = tea.KeyPressMsg{Code: r[0], Text: k}
		}
		_, cmd := a.Update(msg)
		drain(t, a, cmd)
	}
}

// startApp builds an App on a fresh repo, sized 100x30 and fully loaded.
func startApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := testRepo(t)
	a := New(dir)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(t, a, a.Init())
	return a, dir
}

// runWithTimeout runs a cmd, giving up on ones that only wake up later
// (cursor blink, spinner ticks) so tests stay fast.
func runWithTimeout(c tea.Cmd) tea.Msg {
	ch := make(chan tea.Msg, 1)
	go func() { ch <- c() }()
	select {
	case m := <-ch:
		return m
	case <-time.After(600 * time.Millisecond):
		return nil
	}
}

func screen(a *App) string { return ansi.Strip(a.View().Content) }

func mustContain(t *testing.T, a *App, subs ...string) {
	t.Helper()
	s := screen(a)
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("screen missing %q:\n%s", sub, s)
		}
	}
}

func mustMatch(t *testing.T, a *App, pattern string) {
	t.Helper()
	if s := screen(a); !regexp.MustCompile(pattern).MatchString(s) {
		t.Errorf("screen does not match %q:\n%s", pattern, s)
	}
}

type ctxT = context.Context

func writeFile(dir, name, content string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeHook(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}
