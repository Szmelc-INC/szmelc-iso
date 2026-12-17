package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/paths"
	"github.com/sernik77/szmelc-iso/internal/runner"
	"github.com/sernik77/szmelc-iso/internal/scaffold"
	"github.com/sernik77/szmelc-iso/internal/settings"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func plain(s string) string { return ansi.ReplaceAllString(s, "") }

func repoRoot(t *testing.T) string {
	wd, _ := os.Getwd()
	return filepath.Dir(filepath.Dir(wd)) // internal/tui -> repo root
}

// newProject scaffolds a base project and returns a sized model on it.
func newProject(t *testing.T) (Model, string) {
	t.Helper()
	t.Setenv("SZMELC_NO_PKGCHECK", "1")
	t.Setenv("SZMELC_PROJECT", "")
	t.Setenv("SZMELC_ROOT", "")
	dir := filepath.Join(t.TempDir(), "proj")
	if _, err := scaffold.Create(scaffold.Options{Dir: dir, Name: "Test OS"}); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "szmelc.toml")
	env := paths.Env{Share: repoRoot(t), Config: cfg, Project: dir}
	m := New(env, &settings.Settings{})
	m = send(m, tea.WindowSizeMsg{Width: 140, Height: 44})
	return m, cfg
}

func send(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		nm, _ := m.Update(msg)
		m = nm.(Model)
	}
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+d":
		return tea.KeyMsg{Type: tea.KeyCtrlD}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "f1":
		return tea.KeyMsg{Type: tea.KeyF1}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		m = send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func gotoItem(t *testing.T, m Model, label string) Model {
	t.Helper()
	for i, it := range m.items {
		if it.label == label {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("no menu item %q", label)
	return m
}

func cfgValue(t *testing.T, cfg, k string) any {
	v, _, err := engine.Get(cfg, k)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMenuShowsSettingsWithValues(t *testing.T) {
	m, _ := newProject(t)
	v := plain(m.View())
	for _, want := range []string{"szmelc-iso", "IDENTITY", "Name", "Test OS", "Boot modes", "bios.syslinux, uefi.systemd-boot",
		"Packages", "7 packages", "Overlay files", "2 mappings", "Build ISO", "✓ clean", "/ for commands"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q\n%s", want, v)
		}
	}
	if lines := strings.Split(v, "\n"); len(lines) != 44 {
		t.Errorf("view is %d lines, want exactly the terminal height 44", len(lines))
	}
}

func TestNavigationSkipsHeadersAndClamps(t *testing.T) {
	m, _ := newProject(t)
	if m.items[m.cursor].kind == itemHeader {
		t.Fatal("cursor starts on a header")
	}
	m = send(m, key("up"), key("up"))
	if m.cursor != 1 {
		t.Fatalf("cursor %d, want 1 (first real row)", m.cursor)
	}
	for i := 0; i < 5; i++ {
		m = send(m, key("j"))
	}
	if m.items[m.cursor].kind == itemHeader {
		t.Fatal("landed on a header")
	}
	m = send(m, key("G"))
	if m.items[m.cursor].label != "Quit" {
		t.Fatalf("G -> %q", m.items[m.cursor].label)
	}
}

func TestTextEditorSetsAndRejects(t *testing.T) {
	m, cfg := newProject(t)
	m = gotoItem(t, m, "ISO label")
	m = send(m, key("enter"))
	if m.modal == nil {
		t.Fatal("enter did not open an editor")
	}
	m = send(m, key("ctrl+u"))
	m = typeText(m, "WAY_TOO_LONG_LABEL")
	if v := plain(m.View()); !strings.Contains(v, "18/11 characters") {
		t.Errorf("no live length counter:\n%s", v)
	}
	m = send(m, key("enter"))
	if m.modal == nil || !strings.Contains(plain(m.View()), "✗") {
		t.Fatal("invalid label should keep the editor open with an error")
	}
	m = send(m, key("ctrl+u"))
	m = typeText(m, "NEWLABEL")
	m = send(m, key("enter"))
	if m.modal != nil {
		t.Fatal("editor still open after a valid save")
	}
	if got := cfgValue(t, cfg, "os.label"); got != "NEWLABEL" {
		t.Fatalf("label = %v", got)
	}
	b, _ := os.ReadFile(cfg)
	if !strings.Contains(string(b), "# ISO volume label, <= 11 chars") {
		t.Error("comment lost by a TUI edit")
	}
}

func TestMultiEditorBootmodes(t *testing.T) {
	m, cfg := newProject(t)
	m = gotoItem(t, m, "Boot modes")
	m = send(m, key("enter"))
	// choices: bios.syslinux, uefi.systemd-boot, uefi.grub -> toggle grub on, bios off
	m = send(m, key("space"), key("down"), key("down"), key("space"), key("enter"))
	got := cfgValue(t, cfg, "os.bootmodes")
	want := []any{"uefi.systemd-boot", "uefi.grub"}
	if !equalAny(got, want) {
		t.Fatalf("bootmodes = %v", got)
	}
}

func equalAny(a any, b []any) bool {
	x, ok := a.([]any)
	if !ok || len(x) != len(b) {
		return false
	}
	for i := range x {
		if x[i] != b[i] {
			return false
		}
	}
	return true
}

func TestListEditorAddAndRemove(t *testing.T) {
	m, cfg := newProject(t)
	m = gotoItem(t, m, "Packages")
	m = send(m, key("enter"))
	m = typeText(m, "htop btop")
	m = send(m, key("enter"))
	l := strList(cfgValue(t, cfg, "pacman.packages"))
	if l[len(l)-2] != "htop" || l[len(l)-1] != "btop" {
		t.Fatalf("packages = %v", l)
	}
	// selection moved to the last added item; remove it
	m = send(m, key("ctrl+d"))
	l = strList(cfgValue(t, cfg, "pacman.packages"))
	if l[len(l)-1] != "htop" {
		t.Fatalf("after remove: %v", l)
	}
	m = send(m, key("esc"))
	if m.modal != nil {
		t.Fatal("esc on an empty input should close the list editor")
	}
	if !strings.Contains(plain(m.View()), "8 packages") {
		t.Error("menu summary not refreshed after edits")
	}
}

func TestFilesEditorSuggestsUnmappedOverlay(t *testing.T) {
	m, cfg := newProject(t)
	os.MkdirAll(filepath.Join(m.env.Project, "overlay", "etc"), 0o755)
	os.WriteFile(filepath.Join(m.env.Project, "overlay", "etc", "motd"), []byte("hi\n"), 0o644)
	m = gotoItem(t, m, "Overlay files")
	m = send(m, key("enter"))
	m = typeText(m, "etc/m")
	if !strings.Contains(plain(m.View()), "etc/motd") {
		t.Fatalf("unmapped overlay file not suggested:\n%s", plain(m.View()))
	}
	m = send(m, key("tab"), key("enter"))
	if got := cfgValue(t, cfg, "files"); len(got.([]any)) != 3 {
		t.Fatalf("files = %v", got)
	}
}

func TestCommandBarCompletesAndRunsShortcut(t *testing.T) {
	m, cfg := newProject(t)
	m = send(m, key("/"))
	if m.focus != focusCmd {
		t.Fatal("/ did not focus the command bar")
	}
	m = typeText(m, "bu")
	if len(m.sugg) == 0 || m.sugg[0].text != "build" {
		t.Fatalf("suggestions %+v", m.sugg)
	}
	m = send(m, key("tab"))
	if m.cmd.Value() != "/build " {
		t.Fatalf("tab gave %q", m.cmd.Value())
	}
	// replace with a config shortcut
	m.cmd.SetValue("/")
	m = typeText(m, "set os.ed")
	if len(m.sugg) == 0 || m.sugg[0].text != "os.edition" {
		t.Fatalf("key completion: %+v", m.sugg)
	}
	m = send(m, key("tab"))
	m = typeText(m, "desktop")
	m = send(m, key("enter"))
	if got := cfgValue(t, cfg, "os.edition"); got != "desktop" {
		t.Fatalf("edition = %v", got)
	}
	if m.focus != focusMenu {
		t.Error("focus should return to the menu after a command")
	}
	if len(m.history) != 1 {
		t.Errorf("history = %v", m.history)
	}
}

func TestFailedJobOpensRecoveryWithFix(t *testing.T) {
	m, _ := newProject(t)
	j := &job{id: 7, title: "Build ISO", args: []string{"build"}, start: time.Now()}
	j.tail = newTailWith("==> building", "error: target not found: htopp", "make: *** [Makefile:56: build] Error 1")
	m.job = j
	m = send(m, jobLinesMsg{7, []string{"error: target not found: htopp"}}, jobDoneMsg{7, 2})
	if m.job != nil {
		t.Fatal("job not cleared")
	}
	r, ok := m.modal.(*recoveryModal)
	if !ok {
		t.Fatalf("no recovery modal, got %T", m.modal)
	}
	v := plain(m.View())
	for _, want := range []string{"Package not found: htopp", "Fix: edit pacman.packages", "Retry", "Read: docs troubleshooting"} {
		if !strings.Contains(v, want) {
			t.Errorf("recovery view lacks %q\n%s", want, v)
		}
	}
	_ = r
	m = send(m, key("1")) // the fix
	if _, ok := m.modal.(*listEditor); !ok {
		t.Fatalf("fix did not open the package editor, got %T", m.modal)
	}
	if !strings.Contains(m.logText(), "error: target not found") {
		t.Error("job output not in the log")
	}
}

func TestHelpDocsAndInfoOverlays(t *testing.T) {
	m, _ := newProject(t)
	m = send(m, key("?"))
	if v := plain(m.View()); !strings.Contains(v, "Keys & commands") || !strings.Contains(v, "/build") {
		t.Fatalf("help:\n%s", v)
	}
	m = send(m, key("esc"), key("f1"))
	if v := plain(m.View()); !strings.Contains(v, "Quickstart") || !strings.Contains(v, "Troubleshooting") {
		t.Fatalf("docs:\n%s", v)
	}
	m = send(m, key("esc"))
	m.cmd.SetValue("")
	m = send(m, key("/"))
	m = typeText(m, "docs merge")
	m = send(m, key("enter"))
	if v := plain(m.View()); !strings.Contains(v, "lexical order") {
		t.Fatalf("/docs merge did not open the topic:\n%s", v)
	}
	m = send(m, key("esc"), key("i"))
	if v := plain(m.View()); !strings.Contains(v, "Project info") || !strings.Contains(v, "none yet") {
		t.Fatalf("info:\n%s", v)
	}
}

func TestWelcomeWizardCreatesProject(t *testing.T) {
	t.Setenv("SZMELC_NO_PKGCHECK", "1")
	t.Setenv("SZMELC_PROJECT", "")
	m := New(paths.Env{Share: repoRoot(t)}, &settings.Settings{})
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if v := plain(m.View()); !strings.Contains(v, "Welcome") || !strings.Contains(v, "New project") {
		t.Fatalf("welcome:\n%s", v)
	}
	m = send(m, key("enter"))
	w, ok := m.modal.(*wizard)
	if !ok {
		t.Fatalf("enter did not open the wizard: %T", m.modal)
	}
	dir := filepath.Join(t.TempDir(), "fresh")
	w.fields[0].input.SetValue(dir)
	m = send(m, key("tab"), key("ctrl+u"))
	m = typeText(m, "Fresh OS")
	if got := w.fields[2].input.Value(); got != "FRESH_OS" {
		t.Errorf("label did not follow the name: %q", got)
	}
	m = send(m, key("tab"), key("tab"), key("right")) // template -> minimal
	m = send(m, key("ctrl+s"))
	if m.modal != nil {
		t.Fatalf("wizard still open: %s", plain(m.View()))
	}
	if m.env.Config != filepath.Join(dir, "szmelc.toml") || m.env.Project != dir {
		t.Fatalf("env not switched: %+v", m.env)
	}
	if v := plain(m.View()); !strings.Contains(v, "Fresh OS") || !strings.Contains(v, "IDENTITY") {
		t.Fatalf("project not loaded:\n%s", v)
	}
	if got := cfgValue(t, m.env.Config, "os.edition"); got != "minimal" {
		t.Errorf("template not applied: edition %v", got)
	}
}

func TestMouseClickSelectsThenActivates(t *testing.T) {
	m, _ := newProject(t)
	l := m.layout()
	// row 3 of the menu box = items[off+2]
	m = send(m, tea.MouseMsg{X: 3, Y: l.bodyTop + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.cursor != 2 {
		t.Fatalf("click selected %d", m.cursor)
	}
	m = send(m, tea.MouseMsg{X: 3, Y: l.bodyTop + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.modal == nil {
		t.Fatal("second click did not open the editor")
	}
	m = send(m, key("esc"), tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.cursor != 3 {
		t.Fatalf("wheel moved to %d", m.cursor)
	}
}

func TestFindingsAreMarkedAndJumpable(t *testing.T) {
	m, cfg := newProject(t)
	if _, err := engine.Edit(cfg, "set", "os.bootmodes", "bios.syslinux"); err != nil {
		t.Fatal(err)
	}
	m = send(m, key("r"))
	if v := plain(m.View()); !strings.Contains(v, "! 1") || !strings.Contains(v, "! Boot modes") {
		t.Fatalf("yellow finding not shown:\n%s", v)
	}
	m = send(m, key("!"))
	if m.items[m.cursor].key != "os.bootmodes" {
		t.Fatalf("! jumped to %q", m.items[m.cursor].label)
	}
	if !strings.Contains(plain(m.View()), "no UEFI bootmode") {
		t.Error("preview lacks the finding text")
	}
}

func TestDestructiveActionAsks(t *testing.T) {
	m, _ := newProject(t)
	m = gotoItem(t, m, "Clean everything")
	m = send(m, key("enter"))
	if _, ok := m.modal.(*confirmModal); !ok {
		t.Fatalf("no confirmation, got %T", m.modal)
	}
	m = send(m, key("n"))
	if m.modal != nil || m.job != nil {
		t.Fatal("'n' should cancel without running")
	}
}

func TestTinyTerminalGuard(t *testing.T) {
	m, _ := newProject(t)
	m = send(m, tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View(), "needs at least") {
		t.Fatal("no size guard")
	}
}

// Integration: a real job through this binary (skipped when not built).
func TestRealValidateJobStreams(t *testing.T) {
	bin := filepath.Join(repoRoot(t), "build", "szmelc-iso")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("build/szmelc-iso not built; run `make bin`")
	}
	m, _ := newProject(t)
	m.env.Bin = bin
	c := m.startJob("Validate", "validate")
	if c == nil {
		t.Fatal("job did not start")
	}
	j := m.job
	deadline := time.Now().Add(20 * time.Second)
	for m.job != nil && time.Now().Before(deadline) {
		m = send(m, j.wait()())
	}
	if m.job != nil {
		t.Fatal("job never finished")
	}
	if !strings.Contains(m.logText(), "config OK") || !strings.Contains(m.logText(), "finished") {
		t.Fatalf("log:\n%s", m.logText())
	}
}

func TestActionsComeFromTheMakefile(t *testing.T) {
	names, err := ListActions(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	have := strings.Join(names, " ")
	for _, want := range []string{"build", "test", "validate", "clean", "distclean", "tui"} {
		if !strings.Contains(" "+have+" ", " "+want+" ") {
			t.Errorf("missing action %s in %v", want, names)
		}
	}
}

func newTailWith(lines ...string) *runner.Tail {
	t := runner.NewTail(100)
	for _, l := range lines {
		t.Add(l)
	}
	return t
}

func TestCancelEscalatesAndQuitAfterInterrupt(t *testing.T) {
	m, _ := newProject(t)
	m.job = &job{id: 1, title: "Build ISO", start: time.Now(), tail: newTailWith()}
	m = send(m, key("q"))
	if m.quitting {
		t.Fatal("q quit while a job runs")
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	c, ok := m.modal.(*confirmModal)
	if !ok || !strings.Contains(c.body, "SIGINT") {
		t.Fatalf("first ctrl+c should offer an interrupt, got %T", m.modal)
	}
	m = send(m, key("y"))
	if !m.job.interrupted {
		t.Fatal("interrupt not recorded")
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if c, ok := m.modal.(*confirmModal); !ok || !strings.Contains(c.body, "SIGKILL") {
		t.Fatalf("second ctrl+c should offer SIGKILL, got %T", m.modal)
	}
	m = send(m, key("n"), key("q"))
	if !m.quitting {
		t.Fatal("q should quit once the job was interrupted")
	}
}

func TestModeEditReturnsToFilesList(t *testing.T) {
	m, cfg := newProject(t)
	m = gotoItem(t, m, "Overlay files")
	m = send(m, key("enter"), tea.KeyMsg{Type: tea.KeyCtrlE})
	if _, ok := m.modal.(*textEditor); !ok {
		t.Fatalf("ctrl+e opened %T", m.modal)
	}
	m = send(m, key("ctrl+u"))
	m = typeText(m, "0600")
	m = send(m, key("enter"))
	if _, ok := m.modal.(*listEditor); !ok {
		t.Fatalf("after saving the mode we should be back in the files list, got %T", m.modal)
	}
	if got := cfgValue(t, cfg, "files[0].mode"); got != "0600" {
		t.Fatalf("mode = %v", got)
	}
}
