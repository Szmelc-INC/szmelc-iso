// Package tui is the interactive front-end. It owns no logic of its own: rows
// come from the engine's key registry, edits go through the same edit API as
// `szmelc-iso config`, and builds run the same plan as `szmelc-iso build`.
package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/internal/build"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/settings"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
	"github.com/Szmelc-INC/szmelc-iso/internal/theme"
)

type page int

const (
	pgOverview page = iota
	pgSystem
	pgSoftware
	pgFiles
	pgLayers
	pgBuild
	pgDocs
	nPages
)

var pageNames = [nPages]string{"Overview", "System", "Software", "Files & hooks", "Layers", "Build", "Docs"}

// modal is anything drawn on top that takes the keyboard.
type modal interface {
	title() string
	hints() string
	// update handles a key; close = true pops the modal.
	update(m *Model, k tea.KeyMsg) (close bool, cmd tea.Cmd)
	// view renders the body for the given inner size.
	view(m *Model, w, h int) []string
}

// Model is the whole UI state.
type Model struct {
	env paths.Env
	set *settings.Settings
	st  theme.Styles
	w   int
	h   int

	page   page
	cur    [nPages]int
	off    [nPages]int
	filter string
	typing bool // the filter line has the keyboard
	detOff int

	conf     spec.Config
	findings []engine.Finding
	loc      map[string]engine.OutlineItem
	loadErr  error
	plan     *plan.Plan
	planErr  error
	images   []string

	modals []modal
	job    *job
	log    []string
	logOff int // lines scrolled up from the end; 0 follows
	undo   []map[string][]byte

	toast    string
	toastBad bool
	docCache map[string][]string
	quitting bool
}

// New builds the model for an environment (possibly without a project).
func New(env paths.Env, set *settings.Settings) Model {
	m := Model{env: env, set: set, st: theme.New(theme.FromSettings(set.Theme)), w: 100, h: 30, docCache: map[string][]string{}}
	m.reload()
	return m
}

// Run starts the TUI.
func Run(env paths.Env, set *settings.Settings) error {
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if set.MouseOn() {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	m, err := tea.NewProgram(New(env, set), opts...).Run()
	if fm, ok := m.(Model); ok && fm.job != nil {
		fm.job.stop()
		// Leave only when nothing writes to the project any more.
		for i := 0; i < 100 && !fm.job.finished(); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	return err
}

func (m Model) Init() tea.Cmd { return nil }

func (m *Model) hasProject() bool { return m.env.Config != "" }

// reload reads everything from disk again.
func (m *Model) reload() {
	m.conf, m.findings, m.loadErr, m.plan, m.planErr, m.images = spec.Config{}, nil, nil, nil, nil, nil
	m.loc = map[string]engine.OutlineItem{}
	if !m.hasProject() {
		return
	}
	engine.Forget()
	var err error
	if m.findings, err = engine.Validate(m.env.Config); err != nil {
		m.loadErr = err
		return
	}
	if m.conf, _, err = engine.Load(m.env.Config); err != nil {
		m.loadErr = err
		return
	}
	if o, err := engine.LoadOutline(m.env.Config); err == nil {
		for _, it := range o.Items {
			m.loc[it.ID] = it
		}
	}
	if reds, _ := engine.Counts(m.findings); reds == 0 {
		m.plan, m.planErr = build.Compile(m.conf, m.dirs())
	}
	m.scanImages()
	m.clamp()
}

func (m *Model) dirs() build.Dirs { return build.DefaultDirs(m.env.Project) }

func (m *Model) scanImages() {
	m.images = nil
	for _, pat := range []string{"*.iso", "*.img", "*.oci.tar", "*.rootfs.*"} {
		fs, _ := filepath.Glob(filepath.Join(m.dirs().Out, pat))
		for _, f := range fs {
			if !strings.HasSuffix(f, ".sha256") && !strings.HasSuffix(f, ".log") {
				m.images = append(m.images, f)
			}
		}
	}
	sort.Slice(m.images, func(i, j int) bool { return mtime(m.images[i]).After(mtime(m.images[j])) })
}

func mtime(p string) time.Time {
	if fi, err := os.Stat(p); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

func (m *Model) say(f string, a ...any)  { m.toast, m.toastBad = fmt.Sprintf(f, a...), false }
func (m *Model) fail(f string, a ...any) { m.toast, m.toastBad = fmt.Sprintf(f, a...), true }

func (m *Model) push(x modal) { m.modals = append(m.modals, x) }
func (m *Model) top() modal {
	if len(m.modals) == 0 {
		return nil
	}
	return m.modals[len(m.modals)-1]
}

// --- editing ------------------------------------------------------------------

// snapshot remembers the config files, for undo.
func (m *Model) snapshot() map[string][]byte {
	snap := map[string][]byte{}
	files := []string{m.env.Config}
	if fi, err := os.Stat(m.env.Config); err == nil && fi.IsDir() {
		files, _ = filepath.Glob(filepath.Join(m.env.Config, "*.toml"))
	}
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil {
			snap[f] = b
		}
	}
	return snap
}

func (m *Model) restore(snap map[string][]byte) error {
	for f, b := range snap {
		if err := os.WriteFile(f, b, 0o644); err != nil {
			return err
		}
	}
	m.reload()
	return nil
}

// edit is one engine operation.
type edit struct{ op, key, val string }

// apply runs edits as one unit: all of them, or none.
func (m *Model) apply(es ...edit) error {
	if m.job != nil && !m.job.finished() && m.job.kind == jobBuild {
		return fmt.Errorf("a build is running; stop it first (s)")
	}
	snap := m.snapshot()
	engine.Forget()
	var last string
	for _, e := range es {
		msg, err := engine.Edit(m.env.Config, e.op, e.key, e.val)
		if err != nil {
			if rerr := m.restore(snap); rerr != nil {
				return fmt.Errorf("%v; restoring the config failed too: %w", err, rerr)
			}
			return err
		}
		last = msg
	}
	if len(es) > 0 {
		m.undo = append(m.undo, snap)
		m.say("%s", last)
	}
	m.reload()
	return nil
}

func (m *Model) undoLast() {
	if len(m.undo) == 0 {
		m.fail("nothing to undo")
		return
	}
	snap := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	if err := m.restore(snap); err != nil {
		m.fail("%v", err)
		return
	}
	m.say("undone (%d more)", len(m.undo))
}

// --- update -------------------------------------------------------------------

type tickMsg struct{}
type execDone struct {
	what  string
	err   error
	after func(*Model) error
}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = t.Width, t.Height
		m.docCache = map[string][]string{}
		m.clamp()
	case tickMsg:
		cmd := m.onTick()
		return m, cmd
	case execDone:
		if t.err != nil {
			m.fail("%s: %v", t.what, t.err)
		}
		if t.after != nil {
			if err := t.after(&m); err != nil {
				m.fail("%v", err)
			}
		}
		m.reload()
	case tea.MouseMsg:
		cmd := m.onMouse(t)
		return m, cmd
	case tea.KeyMsg:
		cmd := m.onKey(t)
		if m.quitting {
			return m, tea.Quit
		}
		return m, cmd
	}
	return m, nil
}

func (m *Model) onKey(k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" {
		m.quit()
		return nil
	}
	if x := m.top(); x != nil {
		n := len(m.modals)
		closed, cmd := x.update(m, k)
		if closed {
			// The modal may have pushed another one on top of itself.
			i := n - 1
			m.modals = append(m.modals[:i:i], m.modals[i+1:]...)
		}
		return cmd
	}
	if m.typing {
		return m.onFilterKey(k)
	}
	m.toast = ""
	switch s {
	case "q":
		m.quit()
	case "?", "f1":
		m.push(newHelp(m))
	case ":", "ctrl+p":
		m.push(newPalette(m))
	case "/":
		m.typing, m.filter = true, ""
	case "esc":
		m.filter = ""
	case "tab", "right", "L":
		m.goPage((m.page + 1) % nPages)
	case "shift+tab", "left", "H":
		m.goPage((m.page + nPages - 1) % nPages)
	case "1", "2", "3", "4", "5", "6", "7":
		m.goPage(page(s[0] - '1'))
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "home", "g":
		m.jump(0)
	case "end", "G":
		m.jump(1 << 30)
	case "pgup", "K", "ctrl+u":
		m.scroll(-(m.bodyH() - 4))
	case "pgdown", "J", "ctrl+d", " ":
		m.scroll(m.bodyH() - 4)
	case "enter":
		return m.activate()
	case "n":
		m.nextProblem(1)
	case "N":
		m.nextProblem(-1)
	case "r":
		m.reload()
		m.say("reloaded")
	case "s":
		if m.job != nil && !m.job.finished() {
			m.push(confirm("Stop "+m.job.title+"?", "The next build starts clean, so nothing is left half-done.", func(m *Model) tea.Cmd { m.job.stop(); return nil }))
		}
	case "o":
		m.push(newOpen(m))
	case "c":
		m.push(newWizard(m))
	default:
		if !m.hasProject() {
			return nil
		}
		switch s {
		case "u":
			m.undoLast()
		case "b":
			return m.startBuild()
		case "t":
			return m.startTest(false, "")
		case "T":
			return m.startTest(true, "")
		case "e":
			return m.openAtRow()
		case "d", "delete", "x":
			return m.removeRow()
		case "a", "+":
			return m.addHere()
		}
	}
	return nil
}

func (m *Model) quit() {
	if m.job != nil && !m.job.finished() {
		m.push(confirm("Quit and stop "+m.job.title+"?", "", func(m *Model) tea.Cmd { m.job.stop(); m.quitting = true; return nil }))
		return
	}
	m.quitting = true
}

func (m *Model) goPage(p page) {
	if !m.hasProject() && p != pgDocs {
		p = pgOverview
	}
	m.page, m.filter, m.typing, m.detOff = p, "", false, 0
	m.clamp()
}

func (m *Model) onFilterKey(k tea.KeyMsg) tea.Cmd {
	switch k.Type {
	case tea.KeyEsc:
		m.typing, m.filter = false, ""
	case tea.KeyEnter:
		m.typing = false
	case tea.KeyBackspace:
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case tea.KeyUp:
		m.move(-1)
	case tea.KeyDown:
		m.move(1)
	case tea.KeyRunes, tea.KeySpace:
		m.filter += string(k.Runes)
		m.cur[m.page] = 0
	}
	m.clamp()
	return nil
}

func (m *Model) scroll(d int) {
	if m.page == pgBuild {
		m.logOff = max(0, min(m.logOff-d, max(0, len(m.log)-1)))
		return
	}
	m.detOff = max(0, m.detOff+d)
}

func (m *Model) onMouse(ev tea.MouseMsg) tea.Cmd {
	if m.top() != nil {
		return nil
	}
	switch {
	case ev.Button == tea.MouseButtonWheelUp || ev.Button == tea.MouseButtonWheelDown:
		d := 1
		if ev.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		if ev.X >= m.listW() {
			m.scroll(3 * d)
		} else {
			m.move(d)
		}
	case ev.Button == tea.MouseButtonLeft && ev.Action == tea.MouseActionPress:
		if ev.Y == tabsY {
			x := 0
			for i := page(0); i < nPages; i++ {
				w := len([]rune(tabLabel(i)))
				if ev.X >= x && ev.X < x+w {
					m.goPage(i)
					return nil
				}
				x += w
			}
			return nil
		}
		i := ev.Y - bodyY - 1 + m.off[m.page]
		rs := m.rows()
		if ev.X < m.listW() && ev.Y > bodyY && ev.Y < bodyY+m.listH()-1 && i >= 0 && i < len(rs) && !rs[i].header {
			if m.cur[m.page] == i {
				return m.activate()
			}
			m.cur[m.page], m.detOff = i, 0
		}
	}
	return nil
}
