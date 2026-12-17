package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"

	"github.com/sernik77/szmelc-iso/docs"
	"github.com/sernik77/szmelc-iso/internal/doctor"
	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/info"
	"github.com/sernik77/szmelc-iso/internal/scaffold"
)

// --- scrollable text (help, info, doctor) -------------------------------------

type textModal struct {
	head  string
	body  func(m *Model, w int) []string
	off   int
	wide  int
	extra func(m *Model, k string) tea.Cmd
	hint  string
}

func (t *textModal) title() string      { return t.head }
func (t *textModal) width(m *Model) int { return t.wide }
func (t *textModal) hints() string {
	if t.hint != "" {
		return t.hint
	}
	return "↑↓ / pgup pgdn scroll · esc close"
}
func (t *textModal) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch s := k.String(); s {
	case "esc", "q", "?", "enter":
		return true, nil
	case "up", "k":
		t.off--
	case "down", "j":
		t.off++
	case "pgup", "ctrl+u":
		t.off -= 10
	case "pgdown", "ctrl+d", " ":
		t.off += 10
	case "home", "g":
		t.off = 0
	default:
		if t.extra != nil {
			return false, t.extra(m, s)
		}
	}
	if t.off < 0 {
		t.off = 0
	}
	return false, nil
}

func (t *textModal) view(m *Model, w, h int) string {
	lines := t.body(m, w)
	if max := len(lines) - h; t.off > max {
		t.off = max
	}
	if t.off < 0 {
		t.off = 0
	}
	end := t.off + h
	if end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[t.off:end], "\n")
}

func newHelp(m *Model) *textModal {
	return &textModal{head: "Keys & commands", wide: 90, body: func(m *Model, w int) []string {
		k := func(key, what string) string { return "  " + m.st.Key.Render(pad(key, 18)) + what }
		h := func(s string) string { return m.st.Heading.Render(s) }
		out := []string{
			h("Menu"),
			k("↑↓  j k  wheel", "move (headers are skipped)"),
			k("enter  space  →", "edit the setting / run the action"),
			k("e", "open the line that sets it in your editor"),
			k("d  del", "remove the setting from the config"),
			k("!", "jump to the next red/yellow finding"),
			k("b  t  v  i", "build · test · validate · info"),
			k("r", "reload the config from disk"),
			k("l", "show / hide the log pane"),
			k("tab", "switch focus menu ↔ log"),
			k("/  :", "command bar"),
			k("?  F1", "this help · the manual"),
			k("q  ctrl+c", "quit · cancel a running job"),
			"",
			h("Editors"),
			k("enter", "save (lists: add what you typed)"),
			k("tab", "complete (package names, overlay files, pkgbuilds)"),
			k("ctrl+d  del", "remove the selected list item"),
			k("space", "toggle a checkbox"),
			k("esc", "close without saving"),
			"",
			h("Log"),
			k("↑↓ pgup pgdn", "scroll (it follows new output at the bottom)"),
			k("g  G  c", "top · bottom · clear"),
			"",
			h("Command bar"),
			"  " + m.st.Silver.Render("Type a szmelc-iso command line; Tab completes, ↑↓ history, ! runs it in the terminal."),
		}
		for _, c := range commandSpecs {
			out = append(out, k("/"+c.name, strings.TrimSpace(c.args+"  "+m.st.Muted.Render(c.desc))))
		}
		if len(m.set.Aliases) > 0 {
			out = append(out, "", h("Your aliases"))
			for _, a := range m.set.AliasNames() {
				out = append(out, k("/"+a, m.set.Aliases[a]))
			}
		}
		out = append(out, "", m.st.Muted.Render("  Every action here is a CLI command too — see `szmelc-iso --help`."))
		return out
	}}
}

func newInfo(m *Model) *textModal {
	return &textModal{head: "Project info", wide: 90, body: func(m *Model, w int) []string {
		in := m.inf
		if in.Config == "" {
			return []string{"no project open"}
		}
		k := func(a, b string) string { return "  " + m.st.Key.Render(pad(a, 12)) + truncate(b, w-14) }
		lvl := m.st.Green.Render("clean")
		if in.Reds+in.Yellows > 0 {
			lvl = m.st.Red.Render(fmt.Sprintf("%d red", in.Reds)) + ", " + m.st.Yellow.Render(fmt.Sprintf("%d yellow", in.Yellows))
		}
		out := []string{
			m.st.Heading.Render(in.Name) + "  " + m.st.Muted.Render(in.Edition+" · "+in.Arch+" · label "+in.Label), "",
			k("config", in.Config), k("project", in.Project), k("toolkit", in.Share),
			k("bootmodes", strings.Join(in.Bootmodes, ", ")),
			k("packages", fmt.Sprintf("%d repo + %d local", in.Packages, in.LocalPackages)),
			k("files", plural(in.Files, "mapping")), k("hooks", strings.Join(in.Hooks, ", ")),
			k("validation", lvl), "",
			m.st.Heading.Render("Built ISOs"),
		}
		if len(in.ISOs) == 0 {
			out = append(out, m.st.Muted.Render("  none yet — press b to build"))
		}
		for _, iso := range in.ISOs {
			out = append(out, fmt.Sprintf("  %s  %s  %s", filepath.Base(iso.Path), human(iso.Size), iso.MTime.Format("2006-01-02 15:04")))
		}
		out = append(out, "", m.st.Muted.Render("  CLI: szmelc-iso info [--sizes] [--json]"))
		return out
	}}
}

func human(n int64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(u), 0
	for x := n / u; x >= u; x /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// openDoctor shows a placeholder and fills it in from a goroutine.
func (m *Model) openDoctor() tea.Cmd {
	var rep *doctor.Report
	md := &textModal{head: "Doctor — host checks", wide: 96, body: func(m *Model, w int) []string {
		if rep == nil {
			return []string{m.st.Muted.Render("checking tools, sandbox, firmware, disk…")}
		}
		var out []string
		group := ""
		for _, c := range rep.Checks {
			if c.Group != group {
				group = c.Group
				out = append(out, m.st.Heading.Render(group))
			}
			mark := map[doctor.Status]string{doctor.OK: m.st.Green.Render("✓"), doctor.Warn: m.st.Yellow.Render("!"),
				doctor.Fail: m.st.Red.Render("✗"), doctor.Info: m.st.Key.Render("i")}[c.Status]
			out = append(out, fmt.Sprintf("  %s %-22s %s", mark, c.Name, m.st.Silver.Render(truncate(c.Detail, w-28))))
			if c.Fix != "" {
				out = append(out, "      "+m.st.Muted.Render("fix: ")+truncate(c.Fix, w-12))
			}
		}
		out = append(out, "", fmt.Sprintf("  %d failed, %d warning(s)", rep.Fails, rep.Warns))
		return out
	}}
	m.openModal(md)
	env := m.env
	return func() tea.Msg {
		r := doctor.Run(env)
		return asyncMsg{func(mm *Model) { rep = &r }}
	}
}

// --- docs browser -----------------------------------------------------------

type docsModal struct {
	topics   []docs.Topic
	idx      int
	off      int
	right    bool
	rendered map[string][]string
	rw       int
}

func newDocs(m *Model, topic string) *docsModal {
	d := &docsModal{topics: docs.Topics(), rendered: map[string][]string{}}
	if topic != "" {
		if t, _, ok := docs.Get(topic); ok {
			for i, x := range d.topics {
				if x.ID == t.ID {
					d.idx, d.right = i, true
				}
			}
		}
	}
	return d
}

func (d *docsModal) title() string {
	return "Manual — " + d.topics[d.idx].Title
}
func (d *docsModal) hints() string {
	return "↑↓ topic · tab/→ read · j k pgup pgdn scroll · esc close · CLI: szmelc-iso docs " + d.topics[d.idx].ID
}
func (d *docsModal) width(m *Model) int { return 1000 } // as wide as the screen allows

func (d *docsModal) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc", "q", "f1":
		return true, nil
	case "tab", "right", "l":
		d.right = !d.right || k.String() != "tab"
	case "left", "h":
		d.right = false
	case "up", "k":
		if d.right {
			d.off--
		} else if d.idx > 0 {
			d.idx--
			d.off = 0
		}
	case "down", "j":
		if d.right {
			d.off++
		} else if d.idx < len(d.topics)-1 {
			d.idx++
			d.off = 0
		}
	case "pgup", "ctrl+u":
		d.off -= 15
	case "pgdown", "ctrl+d", " ":
		d.off += 15
	case "home", "g":
		d.off = 0
	case "enter":
		d.right = true
	}
	if d.off < 0 {
		d.off = 0
	}
	return false, nil
}

func (d *docsModal) mouse(m *Model, ev tea.MouseMsg) tea.Cmd {
	switch ev.Button {
	case tea.MouseButtonWheelUp:
		d.off -= 3
	case tea.MouseButtonWheelDown:
		d.off += 3
	}
	if d.off < 0 {
		d.off = 0
	}
	return nil
}

func (d *docsModal) render(m *Model, w int) []string {
	t := d.topics[d.idx]
	if d.rw != w {
		d.rendered, d.rw = map[string][]string{}, w
	}
	if r, ok := d.rendered[t.ID]; ok {
		return r
	}
	_, body, _ := docs.Get(t.ID)
	out := body
	if r, err := glamour.NewTermRenderer(glamour.WithStylesFromJSONBytes([]byte(GlamourStyle)), glamour.WithWordWrap(w-6)); err == nil {
		if s, err := r.Render(body); err == nil {
			out = s
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	d.rendered[t.ID] = lines
	return lines
}

func (d *docsModal) view(m *Model, w, h int) string {
	listW := 24
	for _, t := range d.topics {
		if len(t.Title)+4 > listW {
			listW = len(t.Title) + 4
		}
	}
	if listW > 30 {
		listW = 30
	}
	var left []string
	group := ""
	for i, t := range d.topics {
		if t.Group != group {
			group = t.Group
			left = append(left, m.st.Muted.Render(strings.ToUpper(group)))
		}
		row := " " + truncate(t.Title, listW-2)
		switch {
		case i == d.idx && !d.right:
			left = append(left, m.st.Selected.Render(pad(row, listW)))
		case i == d.idx:
			left = append(left, m.st.SelectedDim.Render(pad(row, listW)))
		default:
			left = append(left, row)
		}
	}
	right := d.render(m, w-listW-3)
	if max := len(right) - h; d.off > max {
		d.off = max
	}
	if d.off < 0 {
		d.off = 0
	}
	end := d.off + h
	if end > len(right) {
		end = len(right)
	}
	right = right[d.off:end]
	sep := m.st.Muted.Render("│")
	var rows []string
	for i := 0; i < h; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		rows = append(rows, pad(l, listW)+" "+sep+" "+r)
	}
	return strings.Join(rows, "\n")
}

// --- new project wizard -----------------------------------------------------

type wizField struct {
	label, help string
	input       textinput.Model
	choice      bool
}

type wizard struct {
	fields     []wizField
	idx        int
	tpl        int
	labelTouch bool
	err        string
}

func newWizard(m *Model) *wizard {
	wd, _ := os.Getwd()
	dir := filepath.Join(wd, "my-distro")
	w := &wizard{}
	mk := func(label, help, val string) wizField {
		ti := newInput(m, "", val)
		ti.Blur()
		return wizField{label: label, help: help, input: ti}
	}
	w.fields = []wizField{
		mk("Directory", "Where the project goes. Created if missing; must be empty.", dir),
		mk("Name", "Your distro's name. Shown in the ISO file name and in hooks as $OS_NAME.", "My Distro"),
		mk("ISO label", "Volume label, at most 11 characters (A–Z, 0–9, _). Follows the name until you edit it.", scaffold.DefaultLabel("My Distro")),
		{label: "Template", help: "", choice: true},
		mk("Edition", "Free-form tag (base, desktop, server…). Empty = template name.", ""),
	}
	w.fields[0].input.Focus()
	return w
}

func (w *wizard) title() string      { return "New project" }
func (w *wizard) width(m *Model) int { return 80 }
func (w *wizard) hints() string {
	return "tab/↓ next · shift+tab/↑ back · ←→ template · ctrl+s or enter on the last field: create · esc cancel"
}

func (w *wizard) focusField(i int) tea.Cmd {
	if i < 0 || i >= len(w.fields) {
		return nil
	}
	for j := range w.fields {
		w.fields[j].input.Blur()
	}
	w.idx = i
	if !w.fields[i].choice {
		return w.fields[i].input.Focus()
	}
	return nil
}

func (w *wizard) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		return true, nil
	case "tab", "down":
		return false, w.focusField(w.idx + 1)
	case "shift+tab", "up":
		return false, w.focusField(w.idx - 1)
	case "left":
		if w.fields[w.idx].choice {
			w.tpl = (w.tpl + len(scaffold.Templates) - 1) % len(scaffold.Templates)
			return false, nil
		}
	case "right", " ":
		if w.fields[w.idx].choice {
			w.tpl = (w.tpl + 1) % len(scaffold.Templates)
			return false, nil
		}
	case "ctrl+s":
		return w.create(m)
	case "enter":
		if w.idx == len(w.fields)-1 {
			return w.create(m)
		}
		return false, w.focusField(w.idx + 1)
	}
	f := &w.fields[w.idx]
	if f.choice {
		return false, nil
	}
	var c tea.Cmd
	f.input, c = f.input.Update(k)
	w.err = ""
	if w.idx == 2 {
		w.labelTouch = true
	}
	if w.idx == 1 && !w.labelTouch {
		w.fields[2].input.SetValue(scaffold.DefaultLabel(f.input.Value()))
	}
	return false, c
}

func (w *wizard) create(m *Model) (bool, tea.Cmd) {
	o := scaffold.Options{
		Dir:      strings.TrimSpace(expandTilde(w.fields[0].input.Value())),
		Name:     strings.TrimSpace(w.fields[1].input.Value()),
		Label:    strings.TrimSpace(w.fields[2].input.Value()),
		Template: scaffold.Templates[w.tpl].Name,
		Edition:  strings.TrimSpace(w.fields[4].input.Value()),
	}
	files, err := scaffold.Create(o)
	if err != nil {
		w.err = err.Error()
		return false, nil
	}
	dir, _ := filepath.Abs(o.Dir)
	m.switchProject(filepath.Join(dir, "szmelc.toml"))
	m.logf('o', "✓ created %s (%s, %d files) — equivalent: szmelc-iso init %s -t %s -n %q", dir, o.Template, len(files), dir, o.Template, o.Name)
	m.setStatus(true, "project created: %s — walk the menu top to bottom, then press b to build", dir)
	return true, nil
}

func (w *wizard) view(m *Model, width, h int) string {
	var lines []string
	for i, f := range w.fields {
		lab := m.st.Silver.Render(pad(f.label, 11))
		if i == w.idx {
			lab = m.st.Key.Render(pad("› "+f.label, 11))
		}
		if f.choice {
			var opts []string
			for j, t := range scaffold.Templates {
				if j == w.tpl {
					st := m.st.SelectedDim
					if i == w.idx {
						st = m.st.Selected
					}
					opts = append(opts, st.Render(" "+t.Title+" "))
				} else {
					opts = append(opts, " "+t.Title+" ")
				}
			}
			lines = append(lines, lab+" "+strings.Join(opts, " "))
			lines = append(lines, "            "+m.st.Muted.Render(truncate(scaffold.Templates[w.tpl].Desc, width-12)))
			continue
		}
		f.input.Width = width - 16
		lines = append(lines, lab+" "+f.input.View())
		if i == w.idx {
			lines = append(lines, "            "+m.st.Muted.Render(truncate(f.help, width-12)))
		}
	}
	lines = append(lines, errLine(m, w.err, width)...)
	return strings.Join(lines, "\n")
}

func expandTilde(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// --- open project -----------------------------------------------------------

type openModal struct {
	input textinput.Model
	err   string
}

func newOpenProject(m *Model) *openModal {
	wd, _ := os.Getwd()
	return &openModal{input: newInput(m, "a project directory, szmelc.toml or config.d/", wd)}
}

func (o *openModal) title() string      { return "Open a project" }
func (o *openModal) hints() string      { return "enter open · esc cancel" }
func (o *openModal) width(m *Model) int { return 72 }
func (o *openModal) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		return true, nil
	case "enter":
		p, _ := filepath.Abs(expandTilde(strings.TrimSpace(o.input.Value())))
		fi, err := os.Stat(p)
		if err != nil {
			o.err = err.Error()
			return false, nil
		}
		cfg := p
		if fi.IsDir() && filepath.Base(p) != "config.d" {
			c, ok := engine.FindConfig(p)
			if !ok {
				o.err = "no szmelc.toml or config.d/ in " + p + " — use New project to create one"
				return false, nil
			}
			cfg = c
		}
		m.switchProject(cfg)
		m.setStatus(true, "opened %s", cfg)
		return true, nil
	}
	var c tea.Cmd
	o.input, c = o.input.Update(k)
	o.err = ""
	return false, c
}

func (o *openModal) view(m *Model, w, h int) string {
	o.input.Width = w - 4
	return m.st.Silver.Render("Equivalent on the command line: szmelc-iso -C <dir>") + "\n\n" + o.input.View() + "\n" + strings.Join(errLine(m, o.err, w), "\n")
}

// switchProject points the TUI at another config.
func (m *Model) switchProject(cfg string) {
	m.env.Config = cfg
	os.Unsetenv("SZMELC_PROJECT") // else ProjectDir returns the old project
	os.Unsetenv("SZMELC_ROOT")
	m.env.Project = engine.ProjectDir(cfg)
	os.Setenv("SZMELC_PROJECT", m.env.Project)
	m.cursor = 0
	m.reload()
}

var _ = info.Info{}
