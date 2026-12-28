package tui

import (
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/docs"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/shellx"
)

type command struct {
	name, desc string
	run        func(m *Model) tea.Cmd
}

// commands is everything the palette can do.
func (m *Model) commands() []command {
	do := func(f func(m *Model)) func(*Model) tea.Cmd { return func(m *Model) tea.Cmd { f(m); return nil } }
	cs := []command{
		{"new project", "create one for any distribution", do(func(m *Model) { m.push(newWizard(m)) })},
		{"open project", "switch to another directory", do(func(m *Model) { m.push(newOpen(m)) })},
		{"snapshot", "image an installed system", do(func(m *Model) { m.push(newSnapshot(m)) })},
		{"help", "every key", do(func(m *Model) { m.push(newHelp(m)) })},
		{"quit", "", do(func(m *Model) { m.quit() })},
	}
	if m.hasProject() {
		cs = append([]command{
			{"build", "build every output", (*Model).startBuild},
			{"test uefi", "boot the newest image", func(m *Model) tea.Cmd { return m.startTest(true, "") }},
			{"test bios", "boot the newest image", func(m *Model) tea.Cmd { return m.startTest(false, "") }},
			{"add layer", "graft another distribution", do(func(m *Model) { m.goPage(pgLayers); m.push(newLayer(m, -1, nil)) })},
			{"add file", "map something from overlay/", do(func(m *Model) { m.goPage(pgFiles); m.push(newFile(m, -1, nil)) })},
			{"edit config", "open it in your editor", func(m *Model) tea.Cmd { return m.editor(m.firstFile(), 0, nil) }},
			{"next problem", "", do(func(m *Model) { m.nextProblem(1) })},
			{"undo", "the last change", do((*Model).undoLast)},
			{"doctor", "check this host", func(m *Model) tea.Cmd { return m.startCLI("doctor", "doctor") }},
			{"plan script", "write build.sh, a standalone script", func(m *Model) tea.Cmd { return m.writeScript() }},
			{"clean", "remove build scratch", func(m *Model) tea.Cmd { return m.startCLI("clean", "clean") }},
		}, cs...)
		for _, ki := range engine.Keys() {
			if strings.Contains(ki.Key, "[]") || ki.Kind == engine.KindHookTable || ki.Kind == engine.KindOpen {
				continue
			}
			key := ki.Key
			cs = append(cs, command{"edit " + key, ki.Title, func(m *Model) tea.Cmd {
				if cmd := m.gotoKey(key); cmd != nil {
					return cmd
				}
				if r, ok := m.row(); ok && r.key == key {
					return m.activate()
				}
				return nil
			}})
		}
	}
	for i := page(0); i < nPages; i++ {
		p := i
		cs = append(cs, command{"go " + strings.ToLower(pageNames[p]), "tab", do(func(m *Model) { m.goPage(p) })})
	}
	for _, t := range docs.Topics() {
		id := t.ID
		cs = append(cs, command{"docs " + id, t.Title, do(func(m *Model) { m.openDoc(id) })})
	}
	return cs
}

type palette struct {
	in  textinput.Model
	all []command
	hit []command
	i   int
}

func newPalette(m *Model) *palette {
	p := &palette{in: input(m, "", "type a command, a setting, or any szmelc-iso command line"), all: m.commands()}
	p.hit = p.all
	return p
}

// score ranks a fuzzy match: 0 = no match, higher is better.
func score(q, s string) int {
	q, s = strings.ToLower(q), strings.ToLower(s)
	switch {
	case s == q:
		return 1000
	case strings.HasPrefix(s, q):
		return 500 - len(s)
	case strings.Contains(s, q):
		return 300 - strings.Index(s, q)
	}
	j, run, best := 0, 0, 0
	for i := 0; i < len(s) && j < len(q); i++ {
		if s[i] == q[j] {
			j++
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	if j < len(q) {
		return 0
	}
	return 10 + best
}

func (p *palette) title() string { return "Command" }
func (p *palette) hints() string { return "↑↓ choose · tab complete · enter run · esc close" }
func (p *palette) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		return true, nil
	case "up", "ctrl+p":
		p.i = max(0, p.i-1)
		return false, nil
	case "down", "ctrl+n":
		p.i = min(len(p.hit)-1, p.i+1)
		return false, nil
	case "tab":
		if p.i >= 0 && p.i < len(p.hit) {
			p.in.SetValue(p.hit[p.i].name)
			p.in.CursorEnd()
		}
		return false, nil
	case "enter":
		if p.i >= 0 && p.i < len(p.hit) {
			return true, p.hit[p.i].run(m)
		}
		args := shellx.SplitArgs(strings.TrimPrefix(strings.TrimSpace(p.in.Value()), "szmelc-iso "))
		if len(args) == 0 {
			return true, nil
		}
		if exp, ok := m.set.Aliases[args[0]]; ok {
			args = append(shellx.SplitArgs(exp), args[1:]...)
		}
		return true, m.startCLI(args[0], args...)
	}
	var cmd tea.Cmd
	p.in, cmd = p.in.Update(k)
	q := strings.TrimSpace(p.in.Value())
	p.i, p.hit = 0, p.all
	if q != "" {
		type sc struct {
			c command
			n int
		}
		var xs []sc
		for _, c := range p.all {
			if n := max(score(q, c.name), score(q, c.desc)-200); n > 0 {
				xs = append(xs, sc{c, n})
			}
		}
		sort.SliceStable(xs, func(i, j int) bool { return xs[i].n > xs[j].n })
		p.hit = nil
		for _, x := range xs {
			p.hit = append(p.hit, x.c)
		}
	}
	return false, cmd
}
func (p *palette) view(m *Model, w, h int) []string {
	out := []string{m.field(p.in, w, true), ""}
	if len(p.hit) == 0 {
		return append(out, m.st.Silver.Render(fit(" enter runs: szmelc-iso "+p.in.Value(), w)))
	}
	var body []string
	for i, c := range p.hit {
		if i == p.i {
			body = append(body, m.st.Selected.Render(fit(" "+pad(c.name, 30)+" "+c.desc, w)))
		} else {
			body = append(body, m.st.Silver.Render(" "+pad(c.name, 30))+" "+m.st.Muted.Render(cutTo(c.desc, w-32)))
		}
	}
	return append(out, window(body, p.i, max(3, h-2))...)
}

// --- help ------------------------------------------------------------------------------

type textBox struct {
	head  string
	lines []string
	off   int
}

func (t *textBox) title() string { return t.head }
func (t *textBox) hints() string { return "↑↓ scroll · esc close" }
func (t *textBox) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "up", "k":
		t.off--
	case "down", "j":
		t.off++
	case "pgup":
		t.off -= 10
	case "pgdown", " ":
		t.off += 10
	case "esc", "q", "?", "enter", "f1":
		return true, nil
	}
	return false, nil
}
func (t *textBox) view(m *Model, w, h int) []string {
	t.off = max(0, min(t.off, len(t.lines)-h))
	return t.lines[t.off:min(len(t.lines), t.off+h)]
}

func newHelp(m *Model) *textBox {
	t := &textBox{head: "Keys"}
	add := func(h string, kv ...string) {
		t.lines = append(t.lines, m.st.Heading.Render(h))
		for i := 0; i+1 < len(kv); i += 2 {
			t.lines = append(t.lines, m.st.Key.Render("  "+pad(kv[i], 16))+m.st.Silver.Render(kv[i+1]))
		}
		t.lines = append(t.lines, "")
	}
	add("Everywhere", ":", "command palette: every action, setting and manual page", "1 – 7, tab", "switch tabs", "/", "filter the list, esc clears it", "?", "this help", "q", "quit")
	add("Lists", "↑ ↓", "move", "enter", "edit or run", "a", "add an entry", "d", "remove the entry or setting", "u", "undo the last change", "e", "open the config in your editor at that line", "n / N", "next / previous problem", "pgup pgdn", "scroll the right-hand pane")
	add("Building", "b", "build", "t / T", "boot test with BIOS / UEFI", "s", "stop what is running")
	add("Projects", "c", "create", "o", "open", "r", "reload from disk")
	add("Mouse", "click", "select, click again to open; click a tab", "wheel", "scroll the pane under the pointer")
	return t
}
