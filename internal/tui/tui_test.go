package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
	"github.com/Szmelc-INC/szmelc-iso/internal/settings"
)

func TestMain(m *testing.M) {
	os.Setenv("SZMELC_NO_PKGCHECK", "1")
	os.Exit(m.Run())
}

const sample = `# keep me
[os]
name = "Sample"
arch = "x86_64"
[build]
distro = "alpine"
[software]
packages = ["htop"]
[[layers]]
name = "fed"
distro = "fedora"
mode = "strata"
`

func project(t *testing.T, body string) Model {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "szmelc.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	engine.Forget()
	m := New(paths.Env{Config: d + "/szmelc.toml", Project: d}, &settings.Settings{})
	return step(m, tea.WindowSizeMsg{Width: 120, Height: 36})
}

func step(m Model, msgs ...tea.Msg) Model {
	for _, x := range msgs {
		n, _ := m.Update(x)
		m = n.(Model)
	}
	return m
}

func key(s string) tea.KeyMsg {
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown, "tab": tea.KeyTab,
		"left": tea.KeyLeft, "right": tea.KeyRight, "delete": tea.KeyDelete, "space": tea.KeySpace, "ctrl+u": tea.KeyCtrlU}
	if k, ok := special[s]; ok {
		if s == "space" {
			return tea.KeyMsg{Type: k, Runes: []rune(" ")}
		}
		return tea.KeyMsg{Type: k}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func press(m Model, ks ...string) Model {
	for _, k := range ks {
		m = step(m, key(k))
	}
	return m
}

func typeIn(m Model, s string) Model {
	for _, r := range s {
		m = step(m, key(string(r)))
	}
	return m
}

func text(m Model) string { return ansi.Strip(m.View()) }

func file(t *testing.T, m Model) string {
	t.Helper()
	b, err := os.ReadFile(m.env.Config)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func at(t *testing.T, m Model, k string) Model {
	t.Helper()
	m.gotoKey(k)
	if r, ok := m.row(); !ok || r.key != k {
		t.Fatalf("no row for %s (at %q)", k, r.key)
	}
	return m
}

// Every page must fill the screen exactly at every size: no wrapped or
// missing lines, whatever is on top.
func TestEveryScreenFitsExactly(t *testing.T) {
	for _, sz := range [][2]int{{64, 16}, {80, 24}, {91, 30}, {92, 30}, {120, 36}, {220, 60}} {
		for p := page(0); p < nPages; p++ {
			for _, open := range []string{"", ":", "?", "c"} {
				m := step(project(t, sample), tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				m.goPage(p)
				if open != "" {
					m = press(m, open)
				}
				ls := strings.Split(m.View(), "\n")
				if len(ls) != sz[1] {
					t.Errorf("%v page %d %q: %d lines", sz, p, open, len(ls))
				}
				for i, l := range ls {
					if w := ansi.StringWidth(l); w != sz[0] {
						t.Errorf("%v page %d %q line %d: %d cells: %q", sz, p, open, i, w, ansi.Strip(l))
						break
					}
				}
			}
		}
	}
	if s := text(step(project(t, sample), tea.WindowSizeMsg{Width: 40, Height: 10})); !strings.Contains(s, "at least") {
		t.Error("tiny terminals need a message")
	}
}

func TestTextEditKeepsCommentsAndUndoes(t *testing.T) {
	m := at(t, project(t, sample), "os.name")
	before := file(t, m)
	m = typeIn(press(m, "enter", "ctrl+u"), "Neu")
	m = press(m, "enter")
	if s := file(t, m); !strings.Contains(s, `name = "Neu"`) || !strings.HasPrefix(s, "# keep me") {
		t.Fatalf("%s", s)
	}
	m = press(m, "u")
	if file(t, m) != before {
		t.Error("undo did not restore the file")
	}
}

func TestInvalidValueIsRefusedInPlace(t *testing.T) {
	m := at(t, project(t, sample), "os.label")
	before := file(t, m)
	m = press(typeIn(press(m, "enter"), "FAR_TOO_LONG_LABEL"), "enter")
	if m.top() == nil || !strings.Contains(text(m), "at most 11") {
		t.Error("the editor must stay open and say why")
	}
	if file(t, m) != before {
		t.Error("an invalid value was written")
	}
}

func TestSelectDistro(t *testing.T) {
	m := press(at(t, project(t, sample), "build.distro"), "enter")
	if !strings.Contains(text(m), "openSUSE") {
		t.Error("the catalog is not offered")
	}
	m = press(m, "d", "enter") // first entry starting with d
	if !strings.Contains(file(t, m), `distro = "debian"`) {
		t.Error(file(t, m))
	}
}

func TestOutputsCheckboxes(t *testing.T) {
	m := press(at(t, project(t, sample), "build.outputs"), "enter", "down", "space", "enter")
	if !strings.Contains(file(t, m), `outputs = ["iso", "disk"]`) {
		t.Error(file(t, m))
	}
}

func TestPackageList(t *testing.T) {
	m := press(at(t, project(t, sample), "software.packages"), "enter")
	m = press(typeIn(m, "vim"), "enter")
	if !strings.Contains(file(t, m), `["htop", "vim"]`) {
		t.Fatal(file(t, m))
	}
	m = press(m, "down", "delete", "esc")
	if !strings.Contains(file(t, m), `["vim"]`) {
		t.Error(file(t, m))
	}
}

func TestLayerFormAddsAndEdits(t *testing.T) {
	m := project(t, sample)
	m = press(m, "5", "a")
	m = press(typeIn(press(m, "down"), "alp"), "enter")
	if s := file(t, m); !strings.Contains(s, `name = "alp"`) {
		t.Fatal(s)
	}
	m = press(at(t, m, "layers[0]"), "enter", "down", "down", "down")
	m = press(typeIn(m, "44"), "enter")
	if !strings.Contains(file(t, m), `release = "44"`) {
		t.Error(file(t, m))
	}
}

// A form that fails half-way must leave the file as it was.
func TestFormIsAtomic(t *testing.T) {
	m := project(t, strings.Replace(sample, "packages = [\"htop\"]", "packages = [\"htop\"]\nrepos = [ { name = \"a\", server = \"https://a\", key = \"k\" } ]", 1))
	before := file(t, m)
	m.gotoKey("software.repos[0]")
	m = press(m, "enter", "ctrl+u")
	m = press(typeIn(m, "bad-name!"), "enter")
	if m.top() == nil || file(t, m) != before {
		t.Errorf("open %v\n%s", m.top() != nil, file(t, m))
	}
}

func TestPaletteFindsActionsAndSettings(t *testing.T) {
	m := typeIn(press(project(t, sample), ":"), "autolog")
	if !strings.Contains(text(m), "live.autologin") {
		t.Fatal(text(m))
	}
	m = press(m, "enter")
	if m.top() == nil || m.top().title() != "Autologin" {
		t.Error("the palette did not open the editor")
	}
	m = press(typeIn(press(project(t, sample), ":"), "docs hooks"), "enter")
	if m.page != pgDocs {
		t.Error("docs command")
	}
}

func TestProblemsAreShownAndJumpable(t *testing.T) {
	m := project(t, strings.Replace(sample, "x86_64", "sparc", 1))
	if s := text(m); !strings.Contains(s, "to fix") || !strings.Contains(s, "Problems") {
		t.Fatal(s)
	}
	m = press(m, "n")
	if r, _ := m.row(); r.key != "os.arch" {
		t.Errorf("at %q", r.key)
	}
	m = press(m, "b")
	if m.job != nil {
		t.Error("a broken config must not start a build")
	}
}

func TestFilterAndMouse(t *testing.T) {
	m := press(project(t, sample), "2")
	m = typeIn(press(m, "/"), "mirr")
	if len(m.rows()) != 1 {
		t.Error("filter")
	}
	m = step(press(m, "esc"), tea.MouseMsg{X: 1, Y: tabsY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.page != pgOverview {
		t.Error("tab click")
	}
	m = press(m, "2")
	m = step(m, tea.MouseMsg{X: 5, Y: bodyY + 1 + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.cur[pgSystem] != 3 {
		t.Errorf("row click landed on %d", m.cur[pgSystem])
	}
}

func TestWizardCreatesAProject(t *testing.T) {
	engine.Forget()
	d := filepath.Join(t.TempDir(), "neu")
	m := step(New(paths.Env{}, &settings.Settings{}), tea.WindowSizeMsg{Width: 100, Height: 30})
	if !strings.Contains(text(m), "New project") {
		t.Fatal("no welcome")
	}
	m = typeIn(press(m, "c"), "My Fed")
	m = press(m, "down")
	for i := 0; i < 20 && m.top().(*form).get("distro") != "fedora"; i++ {
		m = press(m, "right")
	}
	m = press(m, "up", "up")
	m = press(typeIn(m, d), "enter")
	if m.top() != nil || m.conf.Build.Distro != "fedora" || m.conf.OS.Name != "My Fed" {
		t.Fatalf("%+v\n%s", m.conf.OS, text(m))
	}
	if m.plan == nil {
		t.Errorf("a fresh project must be buildable: %v %v", m.planErr, m.findings)
	}
}

func TestFailedJobOffersRecovery(t *testing.T) {
	m := project(t, sample)
	j := &job{kind: jobBuild, title: "build", cancel: func() {}, started: time.Now()}
	m.job = j
	j.Write([]byte("downloading 1%\rdownloading 100%\nE: Unable to locate package nope\n"))
	j.finish(os.ErrInvalid)
	m = step(m, tickMsg{})
	s := text(m)
	if !strings.Contains(s, "Package not found: nope") || !strings.Contains(s, "Go to software.packages") {
		t.Fatal(s)
	}
	m = press(m, "enter")
	if r, _ := m.row(); r.key != "software.packages" {
		t.Errorf("at %q", r.key)
	}
	if m.log[0] != "downloading 100%" {
		t.Errorf("progress bar: %q", m.log[0])
	}
}

func TestQuitAsksWhileBusy(t *testing.T) {
	m := project(t, sample)
	stopped := false
	m.job = &job{title: "build", cancel: func() { stopped = true }}
	m = press(m, "q")
	if m.quitting || m.top() == nil {
		t.Fatal("quit without asking")
	}
	m = press(m, "y")
	if !m.quitting || !stopped {
		t.Error("yes must stop the job and quit")
	}
}
