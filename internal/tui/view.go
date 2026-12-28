package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-iso/docs"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

const (
	tabsY = 1 // screen row of the tab bar
	bodyY = 2 // first screen row of the panes
	minW  = 64
	minH  = 16
)

// --- text helpers ------------------------------------------------------------------

func cutTo(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

func pad(s string, w int) string {
	if n := w - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// fit makes s exactly w cells wide.
func fit(s string, w int) string { return pad(cutTo(s, w), w) }

func wrapLines(s string, w int) []string {
	if s == "" {
		return nil
	}
	return strings.Split(ansi.Wrap(s, max(8, w), " /-,"), "\n")
}

func styled(st lipgloss.Style, ls []string) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = st.Render(l)
	}
	return out
}

// window returns at most h lines of ls around index at.
func window(ls []string, at, h int) []string {
	if len(ls) <= h {
		return ls
	}
	off := max(0, min(at-h/2, len(ls)-h))
	return ls[off : off+h]
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

func human(n int64) string {
	f := float64(n)
	for _, u := range []string{"B", "KiB", "MiB", "GiB"} {
		if f < 1024 || u == "GiB" {
			if u == "B" {
				return fmt.Sprintf("%d B", n)
			}
			return fmt.Sprintf("%.1f %s", f, u)
		}
		f /= 1024
	}
	return ""
}

// --- geometry ----------------------------------------------------------------------

func (m *Model) stacked() bool { return m.w < 92 }
func (m *Model) bodyH() int    { return max(6, m.h-bodyY-1) }
func (m *Model) listW() int {
	if m.stacked() {
		return m.w
	}
	if m.page == pgDocs {
		return 34
	}
	return m.w * 46 / 100
}
func (m *Model) listH() int {
	if m.stacked() {
		return m.bodyH() * 55 / 100
	}
	return m.bodyH()
}

// pane draws a titled box of exactly w × h cells.
func (m *Model) pane(title, corner string, body []string, w, h int, focus bool) []string {
	line := lipgloss.NewStyle().Foreground(m.st.P.Line)
	if focus {
		line = lipgloss.NewStyle().Foreground(m.st.P.AccentText)
	}
	t := ""
	if title != "" {
		t = " " + cutTo(title, max(1, w-8)) + " "
	}
	c := ""
	if corner != "" && ansi.StringWidth(t)+ansi.StringWidth(corner)+6 < w {
		c = " " + corner + " "
	}
	fill := max(0, w-3-ansi.StringWidth(t)-ansi.StringWidth(c)-1)
	out := []string{line.Render("╭─") + m.st.Heading.Render(t) + line.Render(strings.Repeat("─", fill)) + m.st.Muted.Render(c) + line.Render("─╮")}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		out = append(out, line.Render("│")+fit(l, w-2)+line.Render("│"))
	}
	return append(out, line.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}

// --- the screen --------------------------------------------------------------------

func (m Model) View() string {
	if m.quitting {
		return ""
	}
	if m.w < minW || m.h < minH {
		return fmt.Sprintf("szmelc-iso needs at least %d×%d cells\n(this terminal: %d×%d)\n\nq quits", minW, minH, m.w, m.h)
	}
	p := &m
	lines := []string{p.headerLine(), p.tabsLine()}
	left := p.listPane(p.listW(), p.listH())
	if p.stacked() {
		lines = append(append(lines, left...), p.detailPane(p.w, p.bodyH()-p.listH())...)
	} else {
		right := p.detailPane(p.w-p.listW(), p.bodyH())
		for i := range left {
			lines = append(lines, left[i]+right[i])
		}
	}
	lines = append(lines, p.footerLine())
	if x := p.top(); x != nil {
		lines = p.overlay(lines, x)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) headerLine() string {
	l := m.st.Title.Render("szmelc-iso")
	if m.hasProject() {
		name := m.conf.OS.Name
		if name == "" {
			name = "(unnamed)"
		}
		c := m.conf
		c.Defaults()
		l += m.st.Bar.Render("  "+name+" ") + m.st.BarDim.Render(" "+c.Build.Distro+" · "+c.OS.Arch+" · "+strings.Join(c.Build.Outputs, "+")+" ")
	} else {
		l += m.st.BarDim.Render("  no project open ")
	}
	r := ""
	if j := m.job; j != nil && !j.finished() {
		_, now, total, title := j.progress()
		t := time.Since(j.started).Round(time.Second).String()
		if total > 0 {
			r = m.st.Hi.Render(fmt.Sprintf(" %d/%d %s  %s ", now, total, cutTo(title, 34), t))
		} else {
			r = m.st.Hi.Render(" " + j.title + "  " + t + " ")
		}
	} else if m.hasProject() {
		reds, yellows := engine.Counts(m.findings)
		if m.loadErr != nil || m.planErr != nil {
			reds++
		}
		switch {
		case reds > 0:
			r = m.st.BadgeRed.Render(fmt.Sprintf("%d to fix", reds))
		case yellows > 0:
			r = m.st.BadgeYellow.Render(plural(yellows, "warning"))
		default:
			r = m.st.BadgeOK.Render("ready")
		}
	}
	gap := m.w - ansi.StringWidth(l) - ansi.StringWidth(r)
	if gap < 0 {
		return fit(l, m.w)
	}
	return l + m.st.Bar.Render(strings.Repeat(" ", gap)) + r
}

func tabLabel(i page) string { return fmt.Sprintf(" %d %s ", i+1, pageNames[i]) }

func (m *Model) tabsLine() string {
	var b strings.Builder
	for i := page(0); i < nPages; i++ {
		switch {
		case i == m.page:
			b.WriteString(m.st.Selected.Render(tabLabel(i)))
		case !m.hasProject() && i != pgDocs && i != pgOverview:
			b.WriteString(m.st.Muted.Render(tabLabel(i)))
		default:
			b.WriteString(m.st.Silver.Render(tabLabel(i)))
		}
	}
	return fit(b.String(), m.w)
}

var levelMark = map[string]string{"red": "✗", "yellow": "!", "ok": "✓", "run": "●", "wait": "·"}

func (m *Model) mark(level string) string {
	c := levelMark[level]
	switch level {
	case "red":
		return m.st.Red.Render(c)
	case "yellow":
		return m.st.Yellow.Render(c)
	case "ok":
		return m.st.Green.Render(c)
	case "run":
		return m.st.Key.Render(c)
	case "wait":
		return m.st.Muted.Render(c)
	}
	return " "
}

func (m *Model) listPane(w, h int) []string {
	rs := m.rows()
	in := w - 2
	// The label column gets whatever the values do not need.
	lw, vw := 0, 0
	for _, r := range rs {
		if !r.header && r.value != "" {
			lw, vw = max(lw, ansi.StringWidth(r.label)), max(vw, ansi.StringWidth(r.value))
		}
	}
	lw = min(lw, max(in*50/100, in-6-vw))
	var body []string
	end := min(len(rs), m.off[m.page]+h-2)
	for i := m.off[m.page]; i < end; i++ {
		r := rs[i]
		if r.header {
			t := " " + r.label + " "
			body = append(body, m.st.Heading.Render(t)+lipgloss.NewStyle().Foreground(m.st.P.Line).Render(strings.Repeat("─", max(0, in-ansi.StringWidth(t)-1))))
			continue
		}
		label, value := cutTo(r.label, in-4), ""
		if r.value != "" {
			label = fit(r.label, lw)
			value = "  " + cutTo(r.value, max(0, in-lw-6))
		}
		if i == m.cur[m.page] {
			mk := " "
			if r.level != "" {
				mk = levelMark[r.level]
			}
			body = append(body, m.st.Selected.Render(fit(" "+mk+" "+label+value, in)))
			continue
		}
		body = append(body, " "+m.mark(r.level)+" "+m.st.Silver.Render(label)+m.st.Muted.Render(value))
	}
	if len(rs) == 0 {
		body = []string{"", m.st.Muted.Render("   nothing matches")}
	}
	title := pageNames[m.page]
	if m.typing || m.filter != "" {
		title += "  /" + m.filter
		if m.typing {
			title += "▏"
		}
	}
	corner := ""
	if len(rs) > h-2 {
		corner = fmt.Sprintf("%d/%d", m.cur[m.page]+1, len(rs))
	}
	return m.pane(title, corner, body, w, h, m.top() == nil)
}

func (m *Model) detailPane(w, h int) []string {
	if m.page == pgBuild && m.hasProject() {
		return m.logPane(w, h)
	}
	r, ok := m.row()
	if !ok {
		return m.pane("", "", nil, w, h, false)
	}
	in := w - 4
	var body []string
	title := r.label
	switch {
	case strings.HasPrefix(r.key, "doc:"):
		body = m.docLines(strings.TrimPrefix(r.key, "doc:"), in)
	case r.detail == "" && r.key != "":
		body = m.keyDetail(r, in)
	default:
		body = styled(m.st.Silver, wrapLines(r.detail, in))
		body = append(body, m.findingLines(r.key, in)...)
	}
	maxOff := max(0, len(body)-(h-2))
	m.detOff = min(m.detOff, maxOff)
	corner := ""
	if maxOff > 0 {
		corner = fmt.Sprintf("%d%%", 100*m.detOff/maxOff)
	}
	vis := body[m.detOff:min(len(body), m.detOff+h-2)]
	out := make([]string, len(vis))
	for i, l := range vis {
		out[i] = " " + l
	}
	return m.pane(title, corner, out, w, h, false)
}

func (m *Model) findingLines(key string, w int) []string {
	var out []string
	if key == "" {
		return nil
	}
	for _, f := range m.findings {
		if f.Key == key || strings.HasPrefix(f.Key, key+".") || strings.HasPrefix(f.Key, key+"[") {
			st := m.st.Yellow
			if f.Level == "red" {
				st = m.st.Red
			}
			out = append(append(out, ""), styled(st, wrapLines(levelMark[f.Level]+" "+f.Msg, w))...)
		}
	}
	return out
}

// keyDetail explains a setting: value, meaning, allowed values, origin.
func (m *Model) keyDetail(r row, w int) []string {
	ki, _ := engine.Lookup(r.key)
	var out []string
	v, set, _ := engine.Get(m.env.Config, r.key)
	switch t := v.(type) {
	case []any:
		var xs []string
		for _, x := range t {
			xs = append(xs, fmt.Sprint(x))
		}
		out = append(out, styled(m.st.Silver, wrapLines(strings.Join(xs, "  "), w))...)
	default:
		if set {
			out = append(out, styled(m.st.Silver.Bold(true), wrapLines(fmt.Sprint(t), w))...)
		} else {
			d := m.defaultOf(r.key)
			if d == "" {
				d = "nothing"
			}
			out = append(out, m.st.Muted.Render("not set, default: "+d))
		}
	}
	out = append(out, m.findingLines(r.key, w)...)
	out = append(append(out, ""), styled(m.st.Silver, wrapLines(ki.Help, w))...)
	if len(ki.Choices) > 0 && ki.Kind != engine.KindBool {
		out = append(append(out, ""), styled(m.st.Muted, wrapLines("choices: "+strings.Join(ki.Choices, ", "), w))...)
	}
	out = append(out, "")
	if it := m.loc[r.key]; it.File != "" {
		out = append(out, m.st.Muted.Render(cutTo(fmt.Sprintf("set in %s:%d", strings.TrimPrefix(it.File, m.env.Project+"/"), it.Line), w)))
	}
	verb := "set"
	if ki.Kind == engine.KindList {
		verb = "add"
	}
	return append(out, m.st.Muted.Render(cutTo("szmelc-iso config "+verb+" "+r.key+" …", w)))
}

// --- build page --------------------------------------------------------------------

func (m *Model) buildRows() []row {
	var rs []row
	if j := m.job; j != nil && j.kind == jobBuild {
		steps, _, _, _ := j.progress()
		rs = append(rs, head("Build"))
		for _, s := range steps {
			r := row{label: s.title, level: [...]string{"wait", "run", "ok", "red"}[s.state], run: func(m *Model) tea.Cmd { m.logOff = 0; return nil }}
			switch s.state {
			case 1:
				r.value = time.Since(s.started).Round(time.Second).String()
			case 2, 3:
				r.value = s.elapsed.Round(100 * time.Millisecond).String()
			}
			rs = append(rs, r)
		}
	} else if m.plan != nil {
		rs = append(rs, head("Plan"))
		for _, s := range m.plan.Steps {
			s := s
			rs = append(rs, row{label: s.Title, level: "wait", value: string(s.Where), run: func(m *Model) tea.Cmd {
				m.push(&textBox{head: s.Title, lines: strings.Split(strings.TrimRight(strings.ReplaceAll(s.Script, "\t", "  "), "\n"), "\n")})
				return nil
			}})
		}
	} else {
		rs = append(rs, head("Plan"), row{label: "fix the problems first", level: "red", run: func(m *Model) tea.Cmd { m.goPage(pgOverview); return nil }})
	}
	rs = append(rs, head("Run"),
		row{label: "Build", value: "b", run: (*Model).startBuild},
		row{label: "Boot test, BIOS", value: "t", run: func(m *Model) tea.Cmd { return m.startTest(false, "") }},
		row{label: "Boot test, UEFI", value: "T", run: func(m *Model) tea.Cmd { return m.startTest(true, "") }},
		row{label: "Write a standalone build.sh", run: (*Model).writeScript})
	return rs
}

func (m *Model) logPane(w, h int) []string {
	title, corner := "Log", ""
	if m.job != nil {
		title = "Log: " + m.job.title
	}
	if len(m.log) == 0 {
		return m.pane(title, "", []string{"", m.st.Muted.Render("  Output appears here. Press b to build."), "", m.st.Muted.Render("  enter on a step shows the commands it runs.")}, w, h, false)
	}
	n := h - 2
	m.logOff = max(0, min(m.logOff, len(m.log)-n))
	end := len(m.log) - m.logOff
	var body []string
	for _, l := range m.log[max(0, end-n):end] {
		st := m.st.Silver
		low := strings.ToLower(l)
		switch {
		case strings.HasPrefix(l, ":: "):
			st = m.st.Heading
		case strings.Contains(low, "error") || strings.HasPrefix(low, "e: ") || strings.Contains(low, "failed"):
			st = m.st.Red
		case strings.Contains(low, "warning"):
			st = m.st.Yellow
		case strings.HasPrefix(l, "✓"):
			st = m.st.Green
		}
		body = append(body, " "+st.Render(cutTo(l, w-4)))
	}
	if m.logOff > 0 {
		corner = fmt.Sprintf("%d more below, G follows", m.logOff)
	}
	return m.pane(title, corner, body, w, h, false)
}

// --- docs --------------------------------------------------------------------------

func (m *Model) docLines(id string, w int) []string {
	key := fmt.Sprintf("%s/%d", id, w)
	if ls, ok := m.docCache[key]; ok {
		return ls
	}
	_, body, ok := docs.Get(id)
	if !ok {
		return []string{"no such page"}
	}
	out := body
	if r, err := glamour.NewTermRenderer(glamour.WithStylesFromJSONBytes([]byte(GlamourStyle)), glamour.WithWordWrap(max(20, w-2))); err == nil {
		if s, err := r.Render(body); err == nil {
			out = s
		}
	}
	ls := strings.Split(strings.Trim(out, "\n"), "\n")
	m.docCache[key] = ls
	return ls
}

func (m *Model) openDoc(id string) {
	m.goPage(pgDocs)
	for i, r := range m.rows() {
		if r.key == "doc:"+id {
			m.cur[pgDocs] = i
		}
	}
	m.clamp()
}

// --- footer and modals ---------------------------------------------------------------

func (m *Model) footerLine() string {
	if m.toast != "" {
		st := m.st.Bar
		if m.toastBad {
			st = lipgloss.NewStyle().Foreground(m.st.P.White).Background(m.st.P.Danger)
		}
		return st.Render(fit(" "+strings.ReplaceAll(m.toast, "\n", " "), m.w))
	}
	keys := []string{":", "commands", "enter", "edit", "/", "filter", "?", "keys"}
	switch {
	case m.top() != nil:
		return m.st.BarDim.Render(fit(" "+m.top().hints(), m.w))
	case m.typing:
		return m.st.BarDim.Render(fit(" type to filter · enter keep · esc clear", m.w))
	case !m.hasProject():
		keys = []string{"c", "new", "o", "open", ":", "commands", "?", "keys", "q", "quit"}
	case m.page == pgBuild:
		keys = []string{"b", "build", "t/T", "test BIOS/UEFI", "s", "stop", "pgup/pgdn", "log", ":", "commands", "?", "keys"}
	case m.page == pgDocs:
		keys = []string{"↑↓", "page", "pgup/pgdn", "scroll", "/", "filter", ":", "commands"}
	default:
		if r, ok := m.row(); ok && r.remove != nil {
			keys = append([]string{"d", "remove"}, keys...)
		}
		for _, r := range m.rows() {
			if strings.HasPrefix(r.label, "+ ") {
				keys = append(keys, "a", "add")
				break
			}
		}
		keys = append(keys, "b", "build", "u", "undo", "q", "quit")
	}
	s := " "
	for i := 0; i+1 < len(keys); i += 2 {
		k := lipgloss.NewStyle().Foreground(m.st.P.AccentText).Background(m.st.P.Panel2).Bold(true).Render(keys[i])
		s += k + m.st.BarDim.Render(" "+keys[i+1]+"   ")
	}
	s = cutTo(s, m.w)
	return s + m.st.BarDim.Render(strings.Repeat(" ", max(0, m.w-ansi.StringWidth(s))))
}

func (m *Model) overlay(bg []string, x modal) []string {
	w := min(88, m.w-6)
	maxH := m.h - 6
	body := x.view(m, w-4, maxH-2)
	if len(body) > maxH-2 {
		body = body[:maxH-2]
	}
	in := make([]string, len(body))
	for i, l := range body {
		in[i] = " " + l
	}
	box := m.pane(x.title(), "", in, w, len(body)+2, true)
	top, left := max(1, (m.h-len(box))/3), (m.w-w)/2
	dim := lipgloss.NewStyle().Foreground(m.st.P.Muted)
	out := make([]string, len(bg))
	for i, l := range bg {
		if i == len(bg)-1 { // the footer shows the modal's keys
			out[i] = l
			continue
		}
		plain := pad(ansi.Strip(l), m.w)
		if i < top || i >= top+len(box) {
			out[i] = dim.Render(plain)
			continue
		}
		out[i] = dim.Render(ansi.Truncate(plain, left, "")) + box[i-top] + dim.Render(ansi.TruncateLeft(plain, left+w, ""))
	}
	return out
}
