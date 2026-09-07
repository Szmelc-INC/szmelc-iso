package main

// Headless tests. A TUI cannot be eyeballed from CI or a background job, so
// the model is driven directly — Update in, View out — which exercises exactly
// the three verbs Phase 3 is graded on: renders, navigates, opens the action
// menu. No terminal and no extra dependency involved.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func plain(s string) string { return ansiRe.ReplaceAllString(s, "") }

// listLines returns just the left-hand (list) column of each rendered line.
// Searching the whole line is a trap: the detail pane on the right echoes the
// selected item's ID, so a naive Contains matches the wrong row.
func listLines(m model) []string {
	w := m.listWidth()
	var out []string
	for _, l := range strings.Split(plain(m.View()), "\n") {
		r := []rune(l)
		if len(r) > w {
			r = r[:w]
		}
		out = append(out, string(r))
	}
	return out
}

// screenRowOf finds the screen line whose list column contains want.
func screenRowOf(m model, want string) int {
	for i, l := range listLines(m) {
		if strings.Contains(l, want) {
			return i
		}
	}
	return -1
}

func fixture() Outline {
	return Outline{
		Config:  "/tmp/szmelc.toml",
		Sources: []string{"/tmp/szmelc.toml"},
		Items: []OutlineItem{
			{ID: "os.name", Section: "os", Label: "name", Value: "SzmelcOS",
				File: "/tmp/szmelc.toml", Line: 10, Level: "ok"},
			{ID: "os.label", Section: "os", Label: "label", Value: "WAY_TOO_LONG",
				File: "/tmp/szmelc.toml", Line: 11, Level: "red",
				Findings: []Finding{{Level: "red", Key: "os.label", Msg: "os.label is 12 chars (max 11)"}}},
			{ID: "pacman.packages", Section: "pacman", Label: "packages", Value: "2 — base, linux",
				Detail: "base\nlinux", File: "/tmp/szmelc.toml", Line: 20, Level: "ok"},
			{ID: "hooks.on_build", Section: "hooks", Label: "on_build", Value: "echo hi",
				Detail: "echo hi", File: "/tmp/szmelc.toml", Line: 30, Level: "yellow",
				RefFile: "",
				Findings: []Finding{{Level: "yellow", Key: "hooks.on_build", Msg: "writes to an absolute path"}}},
		},
		Orphans: []Finding{{Level: "red", Key: "os.arch", Msg: "os.arch is required"}},
		Reds:    2, Yellows: 1,
	}
}

func newTestModel() model {
	acts := []Action{
		{Name: "build", Desc: "Build rootfs + ISO", Group: "Build"},
		{Name: "test", Desc: "Boot in QEMU", Group: "Build"},
		{Name: "squash", Desc: "mksquashfs SRC=<dir>", Group: "squashfs", Vars: []string{"SRC"}},
	}
	m := newModel("/tmp/root", "/tmp/szmelc.toml", "/tmp/engine", fixture(), acts)
	m, _ = m.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// --- renders ----------------------------------------------------------------

func TestRendersEveryItemAndSection(t *testing.T) {
	v := plain(newTestModel().View())
	for _, want := range []string{
		"SzmelcISO", "[os]", "[pacman]", "[hooks]",
		"name", "label", "packages", "on_build", "SzmelcOS",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("view is missing %q\n---\n%s", want, v)
		}
	}
}

func TestHeaderShowsValidationCounts(t *testing.T) {
	v := plain(newTestModel().View())
	if !strings.Contains(v, "2 red") || !strings.Contains(v, "1 yellow") {
		t.Errorf("header lost the validation counts:\n%s", v)
	}
}

// Findings whose key names an absent value have no row; they must still show.
func TestOrphanFindingsAreVisible(t *testing.T) {
	v := plain(newTestModel().View())
	if !strings.Contains(v, "os.arch is required") {
		t.Errorf("unplaced finding vanished from the TUI:\n%s", v)
	}
	if !strings.Contains(v, "unplaced") {
		t.Errorf("unplaced section heading missing:\n%s", v)
	}
}

func TestSelectedRowIsMarkedAndDetailFollowsCursor(t *testing.T) {
	m := newTestModel()
	if got := plain(m.View()); !strings.Contains(got, "▸ name") {
		t.Errorf("first row not marked selected:\n%s", got)
	}
	m, _ = m.update(key("j"))
	v := plain(m.View())
	if !strings.Contains(v, "▸ label") {
		t.Errorf("cursor marker did not move to 'label':\n%s", v)
	}
	if !strings.Contains(v, "os.label") {
		t.Errorf("detail pane did not follow the cursor:\n%s", v)
	}
}

// A red item must be visible as a problem in place, not only in a report.
func TestFindingTextRendersForSelectedItem(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(key("j")) // os.label, red
	v := plain(m.View())
	if !strings.Contains(v, "os.label is 12 chars") {
		t.Errorf("finding not shown for the highlighted red item:\n%s", v)
	}
	if !strings.Contains(v, "RED") {
		t.Errorf("finding level tag missing:\n%s", v)
	}
}

// --- navigates --------------------------------------------------------------

func TestNavigationVimAndArrowsAndClamping(t *testing.T) {
	m := newTestModel()
	if m.cursor != 0 {
		t.Fatalf("cursor should start at 0, got %d", m.cursor)
	}
	m, _ = m.update(key("j"))
	m, _ = m.update(key("down"))
	if m.cursor != 2 {
		t.Errorf("j then down should reach 2, got %d", m.cursor)
	}
	m, _ = m.update(key("k"))
	m, _ = m.update(key("up"))
	if m.cursor != 0 {
		t.Errorf("k then up should return to 0, got %d", m.cursor)
	}
	// clamp low
	m, _ = m.update(key("k"))
	if m.cursor != 0 {
		t.Errorf("cursor went below 0: %d", m.cursor)
	}
	// clamp high
	m, _ = m.update(key("G"))
	if want := len(m.out.Items) - 1; m.cursor != want {
		t.Errorf("G should jump to %d, got %d", want, m.cursor)
	}
	m, _ = m.update(key("j"))
	if want := len(m.out.Items) - 1; m.cursor != want {
		t.Errorf("cursor ran past the end: %d", m.cursor)
	}
	m, _ = m.update(key("g"))
	if m.cursor != 0 {
		t.Errorf("g should jump home, got %d", m.cursor)
	}
}

func TestMouseWheelAndClickNavigate(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(tea.MouseMsg{
		Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 2, Y: 3,
	})
	if m.cursor != 1 {
		t.Errorf("wheel down should advance the cursor, got %d", m.cursor)
	}
	// Find where "packages" actually is on screen and click there. Deriving
	// the row from the rendered output rather than from bodyTop is deliberate:
	// using the same constant on both sides would make any offset error in the
	// click mapping invisible to this test.
	targetY := -1
	for i, l := range listLines(m) {
		if strings.Contains(l, "packages") && !strings.Contains(l, "local_packages") {
			targetY = i
			break
		}
	}
	if targetY < 0 {
		t.Fatal("could not find the packages row on screen")
	}
	m, _ = m.update(tea.MouseMsg{
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		X: 2, Y: targetY,
	})
	if got := m.out.Items[m.cursor].ID; got != "pacman.packages" {
		t.Errorf("clicking screen row %d selected %q, want pacman.packages", targetY, got)
	}
}

// Everything above runs with the whole list on screen, so windowTop is always
// 0 and itemAtRow's `top + y` arithmetic never gets exercised. Force a scroll
// and check both that the window moved and that clicking still lands right.
func TestListScrollsAndClickStillMapsCorrectly(t *testing.T) {
	m := newTestModel()
	// 16 items across 8 sections = 24 rendered rows, into an 8-line list.
	m.out = manyItems(16)
	m, _ = m.update(tea.WindowSizeMsg{Width: 100, Height: 12})

	if top := m.windowTop(m.rows()); top != 0 {
		t.Fatalf("window should start at the top, got %d", top)
	}

	// Land mid-list, where the window is genuinely scrolled and not pinned by
	// the clamp at either end — an off-by-one there is invisible at the edges.
	m, _ = m.update(key("g"))
	for i := 0; i < 8; i++ {
		m, _ = m.update(key("j"))
	}
	rows := m.rows()
	top, h := m.windowTop(rows), m.listHeight()
	if top <= 0 || top >= len(rows)-h {
		t.Fatalf("window should be scrolled and unclamped, got top=%d (rows=%d h=%d)",
			top, len(rows), h)
	}

	list := strings.Join(listLines(m), "\n")
	if !strings.Contains(list, "item-8") {
		t.Errorf("the selected item is not on screen:\n%s", list)
	}
	if strings.Contains(list, "item-0") {
		t.Errorf("the first item should have scrolled off:\n%s", list)
	}

	// Clicking a row must select that row, not the one the offset would
	// suggest if the window were ignored or off by one.
	for _, want := range []string{"item-7", "item-8", "item-10"} {
		y := screenRowOf(m, want)
		if y < 0 {
			t.Fatalf("%s is not visible in the scrolled window:\n%s", want, list)
		}
		mm, _ := m.update(tea.MouseMsg{
			Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
			X: 2, Y: y,
		})
		if got := mm.out.Items[mm.cursor].Label; got != want {
			t.Errorf("click on screen row %d selected %q, want %q", y, got, want)
		}
	}

	// windowTop's actual contract: wherever the cursor is, it is on screen.
	// (A window shifted by a constant is cosmetic — the cursor scrolling out
	// of view is not.)
	m, _ = m.update(key("g"))
	for i := 0; i < len(m.out.Items); i++ {
		sel := screenRowOf(m, "▸ ")
		if sel < 0 {
			t.Fatalf("cursor scrolled off screen at item %d:\n%s",
				m.cursor, strings.Join(listLines(m), "\n"))
		}
		if got := screenRowOf(m, m.out.Items[m.cursor].Label); got != sel {
			t.Errorf("marker is on row %d but item %q renders on row %d",
				sel, m.out.Items[m.cursor].Label, got)
		}
		m, _ = m.update(key("j"))
	}

	// And the end of the list still behaves.
	m, _ = m.update(key("G"))
	if got := m.out.Items[m.cursor].Label; got != "item-15" {
		t.Fatalf("G did not reach the last item, got %q", got)
	}
	y := screenRowOf(m, "item-15")
	if y < 0 {
		t.Fatalf("last item not visible after G:\n%s", strings.Join(listLines(m), "\n"))
	}
	m, _ = m.update(tea.MouseMsg{
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 2, Y: y,
	})
	if got := m.out.Items[m.cursor].Label; got != "item-15" {
		t.Errorf("click at the end of a scrolled list selected %q, want item-15", got)
	}
}

// manyItems builds n rows spread over four sections, so the rendered list
// includes section headings and is taller than a short terminal.
func manyItems(n int) Outline {
	o := Outline{Config: "/tmp/szmelc.toml"}
	for i := 0; i < n; i++ {
		sec := fmt.Sprintf("s%d", i/2)
		o.Items = append(o.Items, OutlineItem{
			ID:      fmt.Sprintf("%s.item-%d", sec, i),
			Section: sec,
			Label:   fmt.Sprintf("item-%d", i),
			Value:   fmt.Sprintf("value-%d", i),
			File:    "/tmp/szmelc.toml", Line: i + 1, Level: "ok",
		})
	}
	return o
}

func TestVerboseTogglesDetail(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(key("j"))
	m, _ = m.update(key("j")) // pacman.packages, has Detail
	if v := plain(m.View()); strings.Contains(v, "source:") {
		t.Errorf("source line should be hidden until verbose is on:\n%s", v)
	}
	m, _ = m.update(key("d"))
	v := plain(m.View())
	if !strings.Contains(v, "source:") || !strings.Contains(v, "szmelc.toml:20") {
		t.Errorf("verbose detail did not reveal the source location:\n%s", v)
	}
}

// The value column must line up regardless of label length or selection —
// a long label used to push its own value one column right.
func TestValueColumnIsAligned(t *testing.T) {
	m := newTestModel()
	m.out = Outline{Items: []OutlineItem{
		{ID: "a.short", Section: "a", Label: "x", Value: "V1", Level: "ok"},
		{ID: "a.long", Section: "a", Label: strings.Repeat("y", 80), Value: "V2", Level: "ok"},
		{ID: "a.mid", Section: "a", Label: "medium-length-label", Value: "V3", Level: "ok"},
	}}
	m, _ = m.update(tea.WindowSizeMsg{Width: 100, Height: 20})

	// Count in runes, not bytes: "▸" and "…" are three bytes each, so a byte
	// index would report a drift that is not on screen.
	col := func(want string) int {
		for _, l := range listLines(m) {
			if i := strings.Index(l, want); i >= 0 {
				return len([]rune(l[:i]))
			}
		}
		return -1
	}
	for _, sel := range []int{0, 1, 2} {
		m.cursor = sel
		m.syncDetail()
		c1, c2, c3 := col("V1"), col("V2"), col("V3")
		if c1 < 0 || c2 < 0 || c3 < 0 {
			t.Fatalf("a value is missing with row %d selected: %d %d %d", sel, c1, c2, c3)
		}
		if c1 != c2 || c2 != c3 {
			t.Errorf("value column drifts with row %d selected: %d, %d, %d\n%s",
				sel, c1, c2, c3, strings.Join(listLines(m), "\n"))
		}
	}
}

func TestTabSwitchesFocus(t *testing.T) {
	m := newTestModel()
	if m.focus != paneList {
		t.Fatal("should start focused on the list")
	}
	m, _ = m.update(key("tab"))
	if m.focus != paneDetail {
		t.Error("tab did not move focus to the detail pane")
	}
	m, _ = m.update(key("tab"))
	if m.focus != paneList {
		t.Error("tab did not move focus back to the list")
	}
}

// --- action menu ------------------------------------------------------------

func TestBacktickOpensActionMenuListingMakeTargets(t *testing.T) {
	m := newTestModel()
	if m.menuOpen {
		t.Fatal("menu should start closed")
	}
	m, _ = m.update(key("`"))
	if !m.menuOpen {
		t.Fatal("` did not open the action menu")
	}
	v := plain(m.View())
	for _, want := range []string{"actions", "build", "test", "squash"} {
		if !strings.Contains(v, want) {
			t.Errorf("action menu missing %q:\n%s", want, v)
		}
	}
	m, _ = m.update(key("esc"))
	if m.menuOpen {
		t.Error("esc did not close the action menu")
	}
}

func TestActionMenuNavigatesAndWraps(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(key("`"))
	m, _ = m.update(key("j"))
	if m.menuIdx != 1 {
		t.Errorf("menu cursor should be 1, got %d", m.menuIdx)
	}
	m, _ = m.update(key("k"))
	m, _ = m.update(key("k")) // wrap backwards
	if want := len(m.actions) - 1; m.menuIdx != want {
		t.Errorf("menu cursor should wrap to %d, got %d", want, m.menuIdx)
	}
}

// A target documented as VAR=<...> must collect that value before running.
func TestActionRequiringVarPromptsFirst(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(key("`"))
	m.menuIdx = 2 // squash, Vars: [SRC]
	m, _ = m.update(key("enter"))
	if !m.inputOpen {
		t.Fatal("a target with a required variable should open the prompt")
	}
	v := plain(m.View())
	if !strings.Contains(v, "make squash") || !strings.Contains(v, "SRC") {
		t.Errorf("prompt does not name the target and variable:\n%s", v)
	}
	m, _ = m.update(key("esc"))
	if m.inputOpen {
		t.Error("esc did not cancel the prompt")
	}
}

func TestActionWithoutVarsRunsDirectly(t *testing.T) {
	m := newTestModel()
	m, _ = m.update(key("`"))
	m.menuIdx = 0 // build, no vars
	m, cmd := m.update(key("enter"))
	if m.inputOpen {
		t.Error("a target with no required variables must not prompt")
	}
	if m.menuOpen {
		t.Error("menu should close once an action is chosen")
	}
	if cmd == nil {
		t.Error("choosing an action should return a command to run it")
	}
}

// --- editor -----------------------------------------------------------------

func TestEditWithoutSourceLocationReportsInsteadOfLaunching(t *testing.T) {
	m := newTestModel()
	m.out.Items[0].File = "" // e.g. the synthetic row for an empty package list
	cmd := m.editCmd(false)
	if cmd == nil {
		t.Fatal("expected a command reporting the missing location")
	}
	msg, ok := cmd().(ranMsg)
	if !ok || msg.err == nil {
		t.Fatalf("expected an error message, got %#v", msg)
	}
	if !strings.Contains(msg.err.Error(), "no source location") {
		t.Errorf("unexpected error: %v", msg.err)
	}
}

func TestEditRefWithoutRefFileReports(t *testing.T) {
	m := newTestModel()
	cmd := m.editCmd(true) // fixture item 0 has no RefFile
	msg, ok := cmd().(ranMsg)
	if !ok || msg.err == nil {
		t.Fatalf("expected an error message, got %#v", msg)
	}
	if !strings.Contains(msg.err.Error(), "no referenced file") {
		t.Errorf("unexpected error: %v", msg.err)
	}
}

// --- integration with the real engine and Makefile --------------------------

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd) // tui/ -> repo root
}

// The TUI's structs are a mirror of `szmelc-config outline`'s JSON. Decode the
// real output so a change in the engine fails here rather than silently
// leaving the TUI blank.
func TestOutlineSchemaMatchesEngine(t *testing.T) {
	root := repoRoot(t)
	engine := filepath.Join(root, "bin", "szmelc-config", "szmelc-config")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("szmelc-config not built; run `make config-engine`")
	}
	cfg := filepath.Join(root, "examples", "base", "szmelc.toml")
	cmd := exec.Command(engine, "outline", cfg)
	cmd.Env = append(os.Environ(), "SZMELC_ROOT="+root)
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("outline failed: %v", err)
	}
	var o Outline
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		t.Fatalf("engine JSON does not match the TUI structs: %v", err)
	}
	if len(o.Items) == 0 {
		t.Fatal("engine returned no rows for the anchor config")
	}
	for _, it := range o.Items {
		if it.ID == "" || it.Section == "" {
			t.Errorf("row with empty id/section: %+v", it)
		}
	}
	// Rendering real data must not panic or come back empty.
	m := newModel(root, cfg, engine, o, nil)
	m, _ = m.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if v := plain(m.View()); !strings.Contains(v, "SzmelcOS") {
		t.Errorf("real config did not render:\n%s", v)
	}
}

// The engine resolves overlay/ and pkgbuilds/ against SZMELC_ROOT. If the TUI
// does not pass it through, a config kept outside the checkout reports its
// [[files]] and local_packages as missing — reds `make validate` never shows.
func TestOutlineUsesTheGivenRootForAnOutOfTreeConfig(t *testing.T) {
	root := repoRoot(t)
	engine := filepath.Join(root, "bin", "szmelc-config", "szmelc-config")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("szmelc-config not built; run `make config-engine`")
	}

	// A copy of the anchor config living somewhere else entirely.
	tmp := t.TempDir()
	src, err := os.ReadFile(filepath.Join(root, "examples", "base", "szmelc.toml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(tmp, "szmelc.toml")
	if err := os.WriteFile(cfg, src, 0o644); err != nil {
		t.Fatal(err)
	}
	// The hook is referenced relative to the root, which is exactly the point.
	os.Unsetenv("SZMELC_ROOT")

	out, err := loadOutline(engine, cfg, root)
	if err != nil {
		t.Fatalf("outline failed: %v", err)
	}
	if out.Reds != 0 {
		var msgs []string
		for _, it := range out.Items {
			for _, f := range it.Findings {
				msgs = append(msgs, f.Msg)
			}
		}
		for _, f := range out.Orphans {
			msgs = append(msgs, f.Msg)
		}
		t.Errorf("out-of-tree config reported %d reds; root was not honoured:\n  %s",
			out.Reds, strings.Join(msgs, "\n  "))
	}
}

// Every action must be a real make target — the list is parsed from the
// Makefile precisely so it cannot drift.
func TestActionsComeFromTheMakefile(t *testing.T) {
	root := repoRoot(t)
	acts, err := parseActions(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	if len(acts) < 10 {
		t.Fatalf("expected the full target list, got %d", len(acts))
	}
	byName := map[string]Action{}
	for _, a := range acts {
		byName[a.Name] = a
	}
	for _, want := range []string{"build", "test", "validate", "info", "clean", "squash"} {
		if _, ok := byName[want]; !ok {
			t.Errorf("action menu is missing the %q target", want)
		}
	}
	// squash is documented as SRC=<dir>; SFS is bracketed, so optional.
	sq := byName["squash"]
	if len(sq.Vars) != 1 || sq.Vars[0] != "SRC" {
		t.Errorf("squash should require exactly SRC, got %v", sq.Vars)
	}
	if len(byName["build"].Vars) != 0 {
		t.Errorf("build should require no variables, got %v", byName["build"].Vars)
	}
}
