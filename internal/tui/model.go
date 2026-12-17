package tui

// The Bubble Tea model. This file renders and navigates; it computes nothing
// about the config itself — that all arrives as JSON from `szmelc-config
// outline`, and every action shells out to a `make` target. Keeping the TUI
// free of its own logic is what makes "the TUI cannot do anything the CLI
// can't" true by construction rather than by discipline.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// --- wire types -------------------------------------------------------------
// Mirrors of the JSON emitted by `szmelc-config outline`; that command is the
// source of truth. TestOutlineSchemaMatchesEngine decodes the real binary's
// output into these, so a change there fails the test rather than the TUI.

type Finding struct {
	Level string `json:"level"`
	Key   string `json:"key"`
	Msg   string `json:"msg"`
}

type OutlineItem struct {
	ID       string    `json:"id"`
	Section  string    `json:"section"`
	Label    string    `json:"label"`
	Value    string    `json:"value"`
	Detail   string    `json:"detail"`
	File     string    `json:"file"`
	Line     int       `json:"line"`
	RefFile  string    `json:"refFile"`
	Level    string    `json:"level"`
	Findings []Finding `json:"findings"`
}

type Outline struct {
	Config  string        `json:"config"`
	Sources []string      `json:"sources"`
	Items   []OutlineItem `json:"items"`
	Orphans []Finding     `json:"orphans"`
	Reds    int           `json:"reds"`
	Yellows int           `json:"yellows"`
}

// --- styles -----------------------------------------------------------------

var (
	stTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("13"))
	stSection  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("8"))
	stLabel    = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	stValue    = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	stRed      = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	stYellow   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	stSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("13"))
	stFooter   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	stBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	stErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	stOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
)

// --- model ------------------------------------------------------------------

type focusPane int

const (
	paneList focusPane = iota
	paneDetail
)

type model struct {
	root    string // toolkit checkout, where make runs
	cfgPath string // active CONFIG
	engine  string // path to the szmelc-iso binary
	project string // project dir (overlay/, pkgbuilds/)

	out    Outline
	cursor int

	detail  viewport.Model
	verbose bool
	focus   focusPane

	actions  []Action
	menuOpen bool
	menuIdx  int

	input         textinput.Model
	inputOpen     bool
	pendingAction *Action

	width, height int
	status        string
	statusErr     bool
	ready         bool
}

func newModel(root, cfgPath, engine string, out Outline, actions []Action) model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.CharLimit = 512

	m := model{
		root: root, cfgPath: cfgPath, engine: engine,
		out: out, actions: actions,
		detail: viewport.New(40, 10),
		input:  ti,
	}
	m.syncDetail()
	return m
}

func (m model) Init() tea.Cmd { return nil }

// --- messages ---------------------------------------------------------------

type reloadedMsg struct {
	out Outline
	err error
}

type ranMsg struct {
	name string
	err  error
}

func (m model) reloadCmd() tea.Cmd {
	engine, cfg, root := m.engine, m.cfgPath, m.root
	if m.project != "" {
		root = m.project
	}
	return func() tea.Msg {
		out, err := loadOutline(engine, cfg, root)
		return reloadedMsg{out, err}
	}
}

// loadOutline runs `szmelc-config outline` and decodes it.
//
// root is passed through as SZMELC_ROOT because the engine resolves overlay/
// and pkgbuilds/ against it. Without this it falls back to walking up from the
// config, so a config kept outside the checkout would report [[files]] and
// local_packages as missing — reds the CLI never shows.
func loadOutline(engine, cfg, root string) (Outline, error) {
	var o Outline
	cmd := exec.Command(engine, "engine", "outline", cfg)
	cmd.Env = append(os.Environ(), "SZMELC_ROOT="+root)
	cmd.Stderr = os.Stderr
	b, err := cmd.Output()
	if err != nil {
		return o, fmt.Errorf("szmelc-iso engine outline: %w", err)
	}
	return o, json.Unmarshal(b, &o)
}

// --- update -----------------------------------------------------------------

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nm, cmd := m.update(msg)
	return nm, cmd
}

func (m model) update(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		m.layout()
		return m, nil

	case reloadedMsg:
		if msg.err != nil {
			m.status, m.statusErr = msg.err.Error(), true
			return m, nil
		}
		m.out = msg.out
		if m.cursor >= len(m.out.Items) {
			m.cursor = max(0, len(m.out.Items)-1)
		}
		m.syncDetail()
		m.status, m.statusErr = "config reloaded", false
		return m, nil

	case ranMsg:
		if msg.err != nil {
			m.status, m.statusErr = fmt.Sprintf("make %s: %v", msg.name, msg.err), true
		} else {
			m.status, m.statusErr = fmt.Sprintf("make %s finished", msg.name), false
		}
		return m, m.reloadCmd()

	case tea.MouseMsg:
		return m.onMouse(msg)

	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m model) onKey(msg tea.KeyMsg) (model, tea.Cmd) {
	// The text prompt swallows keys while collecting a required variable.
	if m.inputOpen {
		switch msg.String() {
		case "esc":
			m.inputOpen, m.pendingAction = false, nil
			m.input.Blur()
			return m, nil
		case "enter":
			a := m.pendingAction
			val := strings.TrimSpace(m.input.Value())
			m.inputOpen, m.pendingAction = false, nil
			m.input.Blur()
			if a == nil || val == "" {
				m.status, m.statusErr = "cancelled — no value given", true
				return m, nil
			}
			// Only the first required variable is prompted for. No current
			// target documents two; if one ever does, say so rather than
			// running it half-configured.
			if len(a.Vars) > 1 {
				m.status, m.statusErr = fmt.Sprintf(
					"make %s needs %v — run it from the shell", a.Name, a.Vars), true
				return m, nil
			}
			return m, m.runAction(*a, map[string]string{a.Vars[0]: val})
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	if m.menuOpen {
		switch msg.String() {
		case "esc", "`", "q":
			m.menuOpen = false
			return m, nil
		case "up", "k":
			m.menuIdx = wrap(m.menuIdx-1, len(m.actions))
			return m, nil
		case "down", "j":
			m.menuIdx = wrap(m.menuIdx+1, len(m.actions))
			return m, nil
		case "enter":
			if len(m.actions) == 0 {
				return m, nil
			}
			a := m.actions[m.menuIdx]
			m.menuOpen = false
			if len(a.Vars) > 0 {
				m.pendingAction = &a
				m.input.SetValue("")
				m.input.Placeholder = a.Vars[0] + "=…"
				m.input.Focus()
				m.inputOpen = true
				return m, textinput.Blink
			}
			return m, m.runAction(a, nil)
		}
		return m, nil
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "`":
		m.menuOpen = true
		return m, nil

	case "up", "k":
		m.moveCursor(-1)
		return m, nil
	case "down", "j":
		m.moveCursor(1)
		return m, nil
	case "pgup":
		m.moveCursor(-10)
		return m, nil
	case "pgdown":
		m.moveCursor(10)
		return m, nil
	case "home", "g":
		m.cursor = 0
		m.syncDetail()
		return m, nil
	case "end", "G":
		m.cursor = max(0, len(m.out.Items)-1)
		m.syncDetail()
		return m, nil

	case "tab":
		if m.focus == paneList {
			m.focus = paneDetail
		} else {
			m.focus = paneList
		}
		return m, nil

	case "enter", "d", " ":
		m.verbose = !m.verbose
		m.syncDetail()
		return m, nil

	case "r":
		m.status, m.statusErr = "reloading…", false
		return m, m.reloadCmd()

	case "e":
		return m, m.editCmd(false)
	case "E":
		return m, m.editCmd(true)
	}

	if m.focus == paneDetail {
		var cmd tea.Cmd
		m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) onMouse(msg tea.MouseMsg) (model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if msg.X > m.listWidth() {
			m.detail.LineUp(3)
			return m, nil
		}
		m.moveCursor(-1)
	case tea.MouseButtonWheelDown:
		if msg.X > m.listWidth() {
			m.detail.LineDown(3)
			return m, nil
		}
		m.moveCursor(1)
	case tea.MouseButtonLeft:
		if m.menuOpen || m.inputOpen || msg.X > m.listWidth() {
			return m, nil
		}
		// Row 0 of the body is the first rendered line under the header.
		if i, ok := m.itemAtRow(msg.Y - bodyTop); ok {
			m.cursor = i
			m.syncDetail()
		}
	}
	return m, nil
}

// --- actions ----------------------------------------------------------------

// runAction suspends the TUI and runs the make target so the user sees the
// real, unfiltered output (a build is minutes long — a scrollback pane would
// only hide it).
func (m model) runAction(a Action, vars map[string]string) tea.Cmd {
	args := []string{"-C", m.root, a.Name, "CONFIG=" + m.cfgPath, "SZMELC_BIN=" + m.engine}
	if m.project != "" {
		args = append(args, "PROJECT="+m.project)
	}
	for k, v := range vars {
		args = append(args, k+"="+v)
	}
	c := exec.Command("make", args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return ranMsg{name: a.Name, err: err}
	})
}

// editCmd opens the highlighted item's real config file at its exact line.
// ref=true opens the file the row points at instead (a hook script, or the
// overlay source of a [[files]] mapping).
func (m model) editCmd(ref bool) tea.Cmd {
	it, ok := m.current()
	if !ok {
		return nil
	}
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "nano"
	}
	path, line := it.File, it.Line
	if ref {
		if it.RefFile == "" {
			return func() tea.Msg {
				return ranMsg{name: "edit", err: fmt.Errorf("%s has no referenced file", it.ID)}
			}
		}
		path, line = it.RefFile, 1
	}
	if path == "" {
		return func() tea.Msg {
			return ranMsg{name: "edit", err: fmt.Errorf("%s has no source location", it.ID)}
		}
	}
	// nano, vim and emacs all take +LINE before the filename.
	c := exec.Command(editor, fmt.Sprintf("+%d", line), path)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return ranMsg{name: "edit", err: err}
	})
}

// --- helpers ----------------------------------------------------------------

const bodyTop = 2 // header line + blank line above the list

func (m model) current() (OutlineItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.out.Items) {
		return OutlineItem{}, false
	}
	return m.out.Items[m.cursor], true
}

func (m *model) moveCursor(d int) {
	if len(m.out.Items) == 0 {
		return
	}
	m.cursor = clamp(m.cursor+d, 0, len(m.out.Items)-1)
	m.syncDetail()
}

func (m *model) layout() {
	w := m.width - m.listWidth() - 4
	h := m.height - bodyTop - 2
	m.detail.Width = max(20, w)
	m.detail.Height = max(3, h)
	m.syncDetail()
}

func (m model) listWidth() int {
	if m.width == 0 {
		return 40
	}
	return clamp(m.width/2, 24, 64)
}

// syncDetail refreshes the right-hand pane for the highlighted row.
func (m *model) syncDetail() {
	it, ok := m.current()
	if !ok {
		m.detail.SetContent("(no items)")
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", stTitle.Render(it.ID))
	fmt.Fprintf(&b, "%s\n", it.Value)

	if m.verbose {
		if it.Detail != "" {
			b.WriteString("\n" + strings.Repeat("─", 20) + "\n")
			b.WriteString(it.Detail + "\n")
		}
		if it.File != "" {
			fmt.Fprintf(&b, "\nsource: %s:%d\n", it.File, it.Line)
		}
		if it.RefFile != "" {
			fmt.Fprintf(&b, "ref:    %s\n", it.RefFile)
		}
	}
	for _, f := range it.Findings {
		st := stYellow
		tag := "YELLOW"
		if f.Level == "red" {
			st, tag = stRed, "RED"
		}
		fmt.Fprintf(&b, "\n%s %s", st.Render(tag), f.Msg)
	}
	// Wrap to the pane: hook bodies and absolute paths are routinely wider
	// than the viewport, and the viewport itself does not wrap.
	m.detail.SetContent(lipgloss.NewStyle().Width(max(20, m.detail.Width)).Render(b.String()))
	m.detail.GotoTop()
}

// rrow is one rendered line of the left list: either a section heading or an
// item. Headings are not selectable; the cursor indexes items only.
type rrow struct {
	header bool
	text   string
	item   int
}

func (m model) rows() []rrow {
	var out []rrow
	section := ""
	for i, it := range m.out.Items {
		if it.Section != section {
			section = it.Section
			out = append(out, rrow{header: true, text: section, item: -1})
		}
		out = append(out, rrow{text: it.Label, item: i})
	}
	return out
}

// itemAtRow maps a body-relative screen row back to an item index (mouse click).
func (m model) itemAtRow(y int) (int, bool) {
	if y < 0 {
		return 0, false
	}
	rows := m.rows()
	top := m.windowTop(rows)
	idx := top + y
	if idx < 0 || idx >= len(rows) || rows[idx].header {
		return 0, false
	}
	return rows[idx].item, true
}

// windowTop scrolls the list just enough to keep the cursor visible.
func (m model) windowTop(rows []rrow) int {
	h := m.listHeight()
	if len(rows) <= h {
		return 0
	}
	cur := 0
	for i, r := range rows {
		if !r.header && r.item == m.cursor {
			cur = i
			break
		}
	}
	top := cur - h/2
	return clamp(top, 0, len(rows)-h)
}

func (m model) listHeight() int {
	return max(1, m.height-bodyTop-2)
}

func wrap(i, n int) int {
	if n == 0 {
		return 0
	}
	return ((i % n) + n) % n
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}
