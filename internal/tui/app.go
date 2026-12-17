package tui

// The szmelc-iso TUI: an installer-style menu (archinstall-like: every
// setting on the left with its current value, a preview/help pane on the
// right, editors that open over it) combined with an agent-harness-style
// command bar (`/` opens it, Tab completes, it runs real CLI command lines as
// jobs whose output streams into a log pane, and failures open a recovery
// menu with a diagnosis).
//
// Config edits go through engine.Edit — the exact function `szmelc-iso config
// set|add|rm|unset` uses — and every action runs this binary's own CLI, so the
// TUI cannot do anything the command line cannot.

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/info"
	"github.com/sernik77/szmelc-iso/internal/paths"
	"github.com/sernik77/szmelc-iso/internal/settings"
	"github.com/sernik77/szmelc-iso/internal/theme"
)

type focus int

const (
	focusMenu focus = iota
	focusLog
	focusCmd
)

// Model is the whole UI state.
type Model struct {
	env paths.Env
	set *settings.Settings
	st  theme.Styles

	w, h int

	// data (reloaded after every edit / job)
	cfg      map[string]any
	out      *engine.Outline
	findings []engine.Finding
	inf      info.Info
	loadErr  error

	items  []menuItem
	cursor int
	off    int // menu scroll offset

	focus   focus
	showLog bool
	log     []logLine
	logOff  int // lines scrolled up from the bottom (0 = follow)

	job     *job
	jobSeq  int
	spin    int
	ticking bool

	cmd      textinput.Model
	sugg     []suggestion
	suggIdx  int
	history  []string
	histIdx  int
	modal    modal
	status   string
	statusOK bool
	statusAt time.Time

	quitting bool
}

type logLine struct {
	text string
	kind byte // 0 plain, 'c' command echo, 'e' error, 'o' ok, 'w' warn, 'i' info
}

// New builds the model. env.Config may be empty (welcome screen).
func New(env paths.Env, set *settings.Settings) Model {
	if set == nil {
		set = &settings.Settings{}
	}
	st := theme.New(theme.FromSettings(set.Theme))
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = "type / for commands — e.g. /build, /set os.label X, /docs"
	ti.CharLimit = 4096
	ti.PromptStyle = st.Prompt
	ti.PlaceholderStyle = st.Muted
	ti.CompletionStyle = st.Muted
	m := Model{env: env, set: set, st: st, cmd: ti, w: 100, h: 30, histIdx: -1}
	m.reload()
	return m
}

// Init starts nothing: data is loaded synchronously in New/reload.
func (m Model) Init() tea.Cmd { return nil }

// reload re-reads config, outline, findings and info.
func (m *Model) reload() {
	m.loadErr = nil
	m.cfg, m.out, m.findings = nil, nil, nil
	if m.env.Config == "" {
		m.items = welcomeItems()
		m.clampCursor()
		return
	}
	cfg, _, err := engine.Resolve(m.env.Config)
	if err != nil {
		m.loadErr = err
	} else {
		m.cfg = cfg
	}
	if o, err := engine.LoadOutline(m.env.Config); err == nil {
		m.out = o
	}
	if fs, err := engine.Validate(m.env.Config); err == nil {
		m.findings = fs
	} else if m.loadErr == nil {
		m.loadErr = err
	}
	m.inf = info.Gather(m.env, false)
	m.items = mainItems()
	m.clampCursor()
}

func (m *Model) clampCursor() {
	if m.cursor >= len(m.items) {
		m.cursor = len(m.items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if len(m.items) > 0 && m.items[m.cursor].kind == itemHeader {
		m.moveCursor(1)
	}
}

func (m *Model) moveCursor(d int) {
	if len(m.items) == 0 {
		return
	}
	i := m.cursor
	for n := 0; n < len(m.items); n++ {
		i += d
		if i < 0 || i >= len(m.items) {
			return // clamp at the ends
		}
		if m.items[i].kind != itemHeader {
			m.cursor = i
			return
		}
	}
}

func (m *Model) setStatus(ok bool, f string, a ...any) {
	m.status, m.statusOK, m.statusAt = fmt.Sprintf(f, a...), ok, time.Now()
}

func (m *Model) logf(kind byte, f string, a ...any) {
	m.appendLog(logLine{fmt.Sprintf(f, a...), kind})
}

func (m *Model) appendLog(l logLine) {
	m.log = append(m.log, l)
	if max := m.set.Scrollback(); len(m.log) > max {
		m.log = m.log[len(m.log)-max:]
	}
}

// findingsFor returns the findings that concern a key (or its children).
func (m *Model) findingsFor(key string) []engine.Finding {
	var out []engine.Finding
	for _, f := range m.findings {
		if f.Key == key || strings.HasPrefix(f.Key, key+".") || strings.HasPrefix(f.Key, key+"[") {
			out = append(out, f)
		}
	}
	return out
}

func (m *Model) levelFor(key string) string {
	lvl := ""
	for _, f := range m.findingsFor(key) {
		if f.Level == "red" {
			return "red"
		}
		lvl = "yellow"
	}
	return lvl
}

// --- update -----------------------------------------------------------------

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update routes messages, then keeps the menu cursor scrolled into view.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if dbg := os.Getenv("SZMELC_TUI_DEBUG"); dbg != "" {
		if f, err := os.OpenFile(dbg, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "%T %v\n", msg, msg)
			f.Close()
		}
	}
	nm, c := m.update(msg)
	mm := nm.(Model)
	mm.ensureVisible(mm.layout().bodyH - 2)
	return mm, c
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		if m.job == nil {
			m.ticking = false
			return m, nil
		}
		m.spin++
		return m, tick()
	case jobLinesMsg:
		return m.onJobLine(msg)
	case jobDoneMsg:
		return m.onJobDone(msg)
	case execDoneMsg:
		return m.onExecDone(msg)
	case editorDoneMsg:
		return m.onEditorDone(msg)
	case asyncMsg:
		if msg.fn != nil {
			msg.fn(&m)
		}
		return m, nil
	case tea.MouseMsg:
		return m.onMouse(msg)
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	if m.focus == focusCmd {
		var c tea.Cmd
		m.cmd, c = m.cmd.Update(msg)
		return m, c
	}
	return m, nil
}

// asyncMsg applies a mutation computed off the UI goroutine.
type asyncMsg struct{ fn func(*Model) }

func (m Model) onKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		if m.job != nil {
			if m.job.interrupted {
				m.openModal(newConfirm("Kill the job?", m.job.title+" did not stop after the interrupt. Kill it (SIGKILL to the whole process tree)?",
					func(mm *Model) tea.Cmd { mm.cancelJob(true); return nil }))
				return m, nil
			}
			m.openModal(newConfirm("Cancel the running job?", m.job.title+" is still running. Interrupt it (SIGINT to the whole process tree)?",
				func(mm *Model) tea.Cmd { mm.cancelJob(false); return nil }))
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	}
	if m.modal != nil {
		before := m.modal
		closed, c := m.modal.update(&m, k)
		if closed && m.modal == before {
			m.modal = nil // (an action may have opened the next modal)
		}
		return m, c
	}
	if m.focus == focusCmd {
		return m.onCmdKey(k)
	}
	switch key {
	case "q":
		if m.job != nil && !m.job.interrupted {
			m.setStatus(false, "a job is running — ctrl+c to cancel it first")
			return m, nil
		}
		if m.job != nil {
			m.cancelJob(true) // already interrupted once: do not leave it behind
		}
		m.quitting = true
		return m, tea.Quit
	case "/", ":":
		m.focus = focusCmd
		m.cmd.SetValue("/")
		m.cmd.CursorEnd()
		m.refreshSuggestions()
		return m, m.cmd.Focus()
	case "?":
		m.openModal(newHelp(&m))
		return m, nil
	case "f1":
		m.openModal(newDocs(&m, ""))
		return m, nil
	case "tab":
		if m.showLog {
			if m.focus == focusMenu {
				m.focus = focusLog
			} else {
				m.focus = focusMenu
			}
		}
		return m, nil
	case "l", "ctrl+l":
		m.showLog = !m.showLog
		if !m.showLog && m.focus == focusLog {
			m.focus = focusMenu
		}
		return m, nil
	case "r", "ctrl+r":
		m.reload()
		m.setStatus(true, "reloaded %s", short(m.env.Config))
		return m, nil
	case "!":
		m.jumpToFinding()
		return m, nil
	}
	if m.focus == focusLog {
		return m.onLogKey(key)
	}
	return m.onMenuKey(key)
}

func (m Model) onLogKey(key string) (tea.Model, tea.Cmd) {
	page := m.logHeight() - 2
	switch key {
	case "up", "k":
		m.logOff++
	case "down", "j":
		m.logOff--
	case "pgup", "ctrl+u":
		m.logOff += page
	case "pgdown", "ctrl+d":
		m.logOff -= page
	case "home", "g":
		m.logOff = len(m.log)
	case "end", "G":
		m.logOff = 0
	case "esc":
		m.focus = focusMenu
	case "c":
		m.log = nil
		m.logOff = 0
	}
	m.clampLog()
	return m, nil
}

func (m *Model) clampLog() {
	max := len(m.log) - (m.logHeight() - 2)
	if max < 0 {
		max = 0
	}
	if m.logOff > max {
		m.logOff = max
	}
	if m.logOff < 0 {
		m.logOff = 0
	}
}

func (m Model) onMenuKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		for i := 0; i < 8; i++ {
			m.moveCursor(-1)
		}
	case "pgdown":
		for i := 0; i < 8; i++ {
			m.moveCursor(1)
		}
	case "home", "g":
		m.cursor = 0
		m.clampCursor()
	case "end", "G":
		m.cursor = len(m.items) - 1
		for m.cursor > 0 && m.items[m.cursor].kind == itemHeader {
			m.cursor--
		}
	case "enter", " ", "right":
		return m.activate()
	case "e":
		return m.openInEditor()
	case "d", "delete":
		return m.resetItem()
	case "b":
		return m.startCLI("Build ISO", "build")
	case "t":
		return m.startCLI("Test in QEMU", "test")
	case "v":
		return m.startCLI("Validate", "validate")
	case "i":
		m.openModal(newInfo(&m))
	}
	return m, nil
}

func (m *Model) openModal(md modal) { m.modal = md }

// jumpToFinding moves the cursor to the next item with a red, then yellow finding.
func (m *Model) jumpToFinding() {
	for _, lvl := range []string{"red", "yellow"} {
		n := len(m.items)
		for d := 1; d <= n; d++ {
			i := (m.cursor + d) % n
			it := m.items[i]
			if it.kind == itemConfig && m.levelFor(it.key) == lvl {
				m.cursor = i
				m.setStatus(lvl != "red", "%s finding: %s", lvl, it.label)
				return
			}
		}
	}
	m.setStatus(true, "no findings — the config is clean")
}

// --- mouse ------------------------------------------------------------------

func (m Model) onMouse(ev tea.MouseMsg) (tea.Model, tea.Cmd) {
	if !m.set.MouseOn() {
		return m, nil
	}
	if m.modal != nil {
		if mm, ok := m.modal.(mouseModal); ok {
			c := mm.mouse(&m, ev)
			return m, c
		}
		return m, nil
	}
	l := m.layout()
	switch ev.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		d := 1
		if ev.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		if m.showLog && ev.Y >= l.logTop && ev.Y < l.logTop+l.logH {
			m.logOff -= d * 3
			m.clampLog()
		} else {
			m.moveCursor(d)
		}
		return m, nil
	case tea.MouseButtonLeft:
		if ev.Action != tea.MouseActionPress {
			return m, nil
		}
		// menu rows start one line below the pane's top border
		if ev.X < l.menuW && ev.Y > l.bodyTop && ev.Y < l.bodyTop+l.bodyH-1 {
			i := m.off + (ev.Y - l.bodyTop - 1)
			if i >= 0 && i < len(m.items) && m.items[i].kind != itemHeader {
				if i == m.cursor {
					return m.activate()
				}
				m.cursor = i
				m.focus = focusMenu
			}
		}
		if ev.Y == l.cmdTop {
			m.focus = focusCmd
			return m, m.cmd.Focus()
		}
	}
	return m, nil
}

// --- small helpers ----------------------------------------------------------

func short(p string) string {
	if p == "" {
		return "(no config)"
	}
	parts := strings.Split(p, "/")
	if len(parts) > 3 {
		return "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	return p
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func pad(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// logText is the log as plain text (tests, "copy log").
func (m Model) logText() string {
	var b strings.Builder
	for _, l := range m.log {
		b.WriteString(l.text + "\n")
	}
	return b.String()
}
