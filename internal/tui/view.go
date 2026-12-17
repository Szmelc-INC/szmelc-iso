package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/sernik77/szmelc-iso/internal/engine"
)

const (
	minW = 64
	minH = 18
)

type layout struct {
	menuW, prevW    int
	bodyTop, bodyH  int
	logTop, logH    int
	suggTop, suggH  int
	cmdTop, footTop int
}

func (m Model) logHeight() int {
	if !m.showLog {
		return 0
	}
	h := m.h * 38 / 100
	if h < 6 {
		h = 6
	}
	return h
}

func (m Model) layout() layout {
	var l layout
	l.footTop = m.h - 1
	l.cmdTop = m.h - 2
	l.suggH = 0
	if m.focus == focusCmd {
		l.suggH = len(m.sugg)
	}
	l.suggTop = l.cmdTop - l.suggH
	l.logH = m.logHeight()
	l.bodyTop = 1
	l.bodyH = l.suggTop - l.bodyTop - l.logH
	if l.bodyH < 6 {
		l.logH -= 6 - l.bodyH
		if l.logH < 0 {
			l.logH = 0
		}
		l.bodyH = l.suggTop - l.bodyTop - l.logH
	}
	l.logTop = l.bodyTop + l.bodyH
	l.menuW = m.w * 46 / 100
	if l.menuW < 40 {
		l.menuW = 40
	}
	if l.menuW > 64 {
		l.menuW = 64
	}
	l.prevW = m.w - l.menuW
	return l
}

// View renders the whole screen.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	if m.w < minW || m.h < minH {
		return fmt.Sprintf("szmelc-iso needs at least %dx%d — this terminal is %dx%d.\nEnlarge it, or use the CLI: szmelc-iso --help", minW, minH, m.w, m.h)
	}
	l := m.layout()
	parts := []string{m.headerView()}
	if m.modal != nil {
		parts = append(parts, m.modalView(m.w, l.bodyH+l.logH))
	} else {
		parts = append(parts, lipgloss.JoinHorizontal(lipgloss.Top, m.menuView(l.menuW, l.bodyH), m.previewView(l.prevW, l.bodyH)))
		if l.logH > 0 {
			parts = append(parts, m.logView(m.w, l.logH))
		}
	}
	if l.suggH > 0 {
		parts = append(parts, m.suggView(m.w))
	}
	parts = append(parts, m.cmdView(m.w), m.footerView(m.w))
	return strings.Join(parts, "\n")
}

func (m Model) headerView() string {
	left := m.st.Title.Render("szmelc-iso")
	if m.env.Config == "" {
		left += " " + m.st.Silver.Render("no project open")
	} else if m.cfg != nil {
		name, _ := m.value("os.name")
		ed, _ := m.value("os.edition")
		left += " " + m.st.Silver.Render(fmt.Sprint(orDash(name))) + m.st.Muted.Render(" · "+fmt.Sprint(orDash(ed))+" · "+short(m.env.Project))
	}
	var right []string
	if m.job != nil {
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		el := time.Since(m.job.start).Round(time.Second)
		right = append(right, m.st.Hi.Render(" "+frames[m.spin%len(frames)]+" "+truncate(m.job.title, 24)+" "+el.String()+" "))
	}
	if m.env.Config != "" {
		reds, yellows := engine.Counts(m.findings)
		switch {
		case m.loadErr != nil:
			right = append(right, m.st.BadgeRed.Render("config error"))
		case reds+yellows == 0:
			right = append(right, m.st.BadgeOK.Render("✓ clean"))
		default:
			if reds > 0 {
				right = append(right, m.st.BadgeRed.Render(fmt.Sprintf("✗ %d", reds)))
			}
			if yellows > 0 {
				right = append(right, m.st.BadgeYellow.Render(fmt.Sprintf("! %d", yellows)))
			}
		}
	}
	r := strings.Join(right, " ")
	gap := m.w - lipgloss.Width(left) - lipgloss.Width(r)
	if gap < 1 {
		left = truncate(left, m.w-lipgloss.Width(r)-1)
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + r
}

func orDash(v any) any {
	if v == nil {
		return "—"
	}
	return v
}

func (m Model) box(title string, w, h int, focused bool, body []string) string {
	st := m.st.Border
	if focused {
		st = m.st.BorderFocus
	}
	inner := h - 2
	for len(body) < inner {
		body = append(body, "")
	}
	if len(body) > inner {
		body = body[:inner]
	}
	for i := range body {
		body[i] = pad(truncate(body[i], w-4), w-4)
	}
	out := st.Width(w-2).Padding(0, 1).Render(strings.Join(body, "\n"))
	// put the title into the top border
	if title != "" {
		lines := strings.Split(out, "\n")
		t := " " + title + " "
		tw := lipgloss.Width(t)
		if tw < w-4 {
			bc := m.st.P.Line
			if focused {
				bc = m.st.P.AccentText
			}
			border := lipgloss.NewStyle().Foreground(bc)
			lines[0] = border.Render("╭─") + m.st.Heading.Render(t) + border.Render(strings.Repeat("─", w-4-tw)+"─╮")
		}
		out = strings.Join(lines, "\n")
	}
	return out
}

func (m *Model) ensureVisible(h int) {
	if m.cursor < m.off {
		m.off = m.cursor
	}
	if m.cursor >= m.off+h {
		m.off = m.cursor - h + 1
	}
	if m.off > 0 && m.cursor > 0 && m.items[m.cursor-1].kind == itemHeader && m.cursor-1 < m.off {
		m.off = m.cursor - 1
	}
	if m.off < 0 {
		m.off = 0
	}
}

func (m Model) menuView(w, h int) string {
	inner := h - 2
	iw := w - 4
	labelW := 0
	for _, it := range m.items {
		if it.kind != itemHeader && len(it.label) > labelW {
			labelW = len(it.label)
		}
	}
	labelW += 3
	if labelW > iw/2+4 {
		labelW = iw/2 + 4
	}
	var rows []string
	for i := m.off; i < len(m.items) && len(rows) < inner; i++ {
		it := m.items[i]
		if it.kind == itemHeader {
			rule := strings.Repeat("─", max(0, iw-lipgloss.Width(it.label)-2))
			rows = append(rows, m.st.Muted.Render(strings.ToUpper(it.label)+" "+rule))
			continue
		}
		glyph := "  "
		lvl := ""
		if it.kind == itemConfig {
			lvl = m.levelFor(it.key)
		}
		switch lvl {
		case "red":
			glyph = "✗ "
		case "yellow":
			glyph = "! "
		}
		label := pad(truncate(it.label, labelW-1), labelW)
		val := m.summary(it)
		if it.kind == itemAction || it.kind == itemFn {
			val = ""
		}
		val = truncate(val, iw-labelW-2)
		if i == m.cursor {
			row := pad(glyph+label+val, iw)
			if m.focus == focusMenu {
				rows = append(rows, m.st.Selected.Render(row))
			} else {
				rows = append(rows, m.st.SelectedDim.Render(row))
			}
			continue
		}
		g := glyph
		switch lvl {
		case "red":
			g = m.st.Red.Render(glyph)
			label = m.st.Red.Render(label)
		case "yellow":
			g = m.st.Yellow.Render(glyph)
			label = m.st.Yellow.Render(label)
		}
		if it.kind == itemAction {
			label = m.st.Key.Render(label)
		}
		rows = append(rows, g+label+m.st.Silver.Render(val))
	}
	title := "Configuration"
	if m.env.Config == "" {
		title = "Welcome"
	}
	if extra := len(m.items) - (m.off + inner); extra > 0 {
		title += fmt.Sprintf(" ↓%d", extra)
	}
	return m.box(title, w, h, m.focus == focusMenu, rows)
}

func (m Model) previewView(w, h int) string {
	iw := w - 4
	var out []string
	add := func(s ...string) { out = append(out, s...) }
	wrapS := func(s string, st lipgloss.Style) {
		for _, l := range strings.Split(wrapText(s, iw), "\n") {
			add(st.Render(l))
		}
	}
	if len(m.items) == 0 {
		return m.box("", w, h, false, nil)
	}
	it := m.items[m.cursor]
	title := it.label
	if m.env.Config == "" {
		add(m.st.Heading.Render("Welcome to szmelc-iso"), "")
		wrapS("Build your own Arch Linux live ISO from one TOML config. Nothing is open yet: create a project (it takes ten seconds) or open an existing one.", m.st.Silver)
		add("")
		if it.desc != "" {
			wrapS(it.desc, m.st.Value)
		}
		add("", m.st.Muted.Render("enter select · ↑↓ move · / commands · ? help · F1 manual"))
		return m.box(title, w, h, false, out)
	}
	if m.loadErr != nil {
		add(m.st.BadgeRed.Render("config error"), "")
		wrapS(m.loadErr.Error(), m.st.Red)
		add("", m.st.Muted.Render("press e to open the config, fix it, then r to reload"))
		return m.box(title, w, h, false, out)
	}
	switch it.kind {
	case itemConfig:
		ki, _ := engine.Lookup(it.key)
		add(m.st.Muted.Render(it.key+"  ·  "+string(ki.Kind)), "")
		v, set := m.value(it.key)
		switch {
		case !set:
			add(m.st.Muted.Render("not set"))
		case it.key == "files":
			for _, f := range m.files() {
				add(m.st.Value.Render(truncate(fmt.Sprintf("%s → %s  %s", f.Src, f.Dst, f.Mode), iw)))
			}
		case it.key == "pacman.repos":
			for _, r := range m.repos() {
				add(m.st.Value.Render(truncate(r.Name+"  "+r.Server, iw)))
			}
		default:
			if l := strList(v); l != nil {
				line := ""
				for _, s := range l {
					if lipgloss.Width(line)+len(s)+2 > iw {
						add(m.st.Value.Render(line))
						line = ""
					}
					if line != "" {
						line += ", "
					}
					line += s
				}
				if line != "" {
					add(m.st.Value.Render(line))
				}
			} else {
				s := fmt.Sprint(v)
				for i, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
					if i >= 8 {
						add(m.st.Muted.Render("…"))
						break
					}
					add(m.st.Value.Render(truncate(l, iw)))
				}
			}
		}
		if fs := m.findingsFor(it.key); len(fs) > 0 {
			add("")
			for _, f := range fs {
				st, g := m.st.Yellow, "! "
				if f.Level == "red" {
					st, g = m.st.Red, "✗ "
				}
				wrapS(g+f.Msg, st)
			}
		}
		add("")
		wrapS(ki.Help, m.st.Silver)
		if len(ki.Choices) > 0 {
			add("", m.st.Muted.Render("allowed: ")+strings.Join(ki.Choices, ", "))
		}
		if file, line := m.location(it.key); file != "" {
			add("", m.st.Muted.Render(fmt.Sprintf("set in %s:%d", filepath.Base(file), line)))
		}
		add("", m.st.Muted.Render("enter edit · e open in editor · d remove"))
		add(m.st.Muted.Render("CLI: szmelc-iso config " + editVerb(ki.Kind) + " " + it.key + " …"))
	case itemAction:
		add(m.st.Key.Render("$ szmelc-iso "+strings.Join(it.args, " ")), "")
		wrapS(it.desc, m.st.Silver)
		if it.confirm != "" {
			add("", m.st.Red.Render("asks for confirmation"))
		}
		if it.args[0] == "build" || it.args[0] == "test" {
			if reds, _ := engine.Counts(m.findings); reds > 0 && it.args[0] == "build" {
				add("", m.st.Red.Render(fmt.Sprintf("✗ %d red finding(s) — the build will refuse to start. Press ! to jump to them.", reds)))
			}
			if len(m.inf.ISOs) > 0 {
				add("", m.st.Muted.Render("newest ISO: "+filepath.Base(m.inf.ISOs[0].Path)+"  "+human(m.inf.ISOs[0].Size)))
			}
		}
		add("", m.st.Muted.Render("enter run · output streams into the log (l) · ctrl+c cancels"))
	default:
		wrapS(it.desc, m.st.Silver)
	}
	return m.box(title, w, h, false, out)
}

func editVerb(k engine.Kind) string {
	switch k {
	case engine.KindList, engine.KindRepos, engine.KindFiles:
		return "add|rm"
	}
	return "set"
}

func (m Model) logView(w, h int) string {
	inner := h - 2
	end := len(m.log) - m.logOff
	if end < 0 {
		end = 0
	}
	start := end - inner
	if start < 0 {
		start = 0
	}
	var rows []string
	for _, l := range m.log[start:end] {
		s := l.text
		switch l.kind {
		case 'c':
			s = m.st.Key.Render(s)
		case 'e':
			s = m.st.Red.Render(s)
		case 'o':
			s = m.st.Green.Render(s)
		case 'w':
			s = m.st.Yellow.Render(s)
		case 'i':
			s = m.st.Silver.Render(s)
		default:
			s = m.st.Muted.Render(s)
		}
		rows = append(rows, s)
	}
	title := "Log"
	if m.job != nil {
		title += " — " + truncate(m.job.title, 30) + " (ctrl+c cancels)"
	}
	if m.logOff > 0 {
		title += fmt.Sprintf(" ↑%d", m.logOff)
	}
	if len(m.log) == 0 {
		rows = []string{m.st.Muted.Render("no output yet — run something: b build, t test, v validate, or /command")}
	}
	return m.box(title, w, h, m.focus == focusLog, rows)
}

func (m Model) suggView(w int) string {
	var rows []string
	for i, s := range m.sugg {
		txt := pad(s.text, 26)
		line := "  " + txt + " " + s.desc
		if i == m.suggIdx {
			rows = append(rows, m.st.Selected.Render(pad(truncate(line, w), w)))
		} else {
			rows = append(rows, m.st.Key.Render("  "+txt)+" "+m.st.Muted.Render(truncate(s.desc, w-30)))
		}
	}
	return strings.Join(rows, "\n")
}

func (m Model) cmdView(w int) string {
	c := m.cmd
	c.Width = w - 4
	if m.focus != focusCmd {
		return m.st.Muted.Render("› press / for commands — e.g. /build --test, /add pacman.packages htop, /docs")
	}
	return c.View()
}

func (m Model) footerView(w int) string {
	if m.status != "" && time.Since(m.statusAt) < 8*time.Second {
		st := m.st.Green
		if !m.statusOK {
			st = m.st.Red
		}
		return st.Render(truncate(m.status, w))
	}
	var hint string
	switch {
	case m.modal != nil:
		hint = m.modal.hints()
	case m.focus == focusCmd:
		hint = "enter run · tab complete · ↑↓ pick/history · !cmd runs in the terminal · esc close"
	case m.focus == focusLog:
		hint = "↑↓ pgup pgdn scroll · g/G top/bottom · c clear · tab menu · esc back"
	case m.env.Config == "":
		hint = "↑↓ move · enter select · / commands · ? help · F1 manual · q quit"
	default:
		hint = "↑↓ move · enter edit · e editor · d remove · ! next problem · b build · t test · v validate · l log · / cmd · ? help · F1 docs · q quit"
	}
	return m.st.Muted.Render(truncate(hint, w))
}

func (m Model) modalView(w, h int) string {
	md := m.modal
	mw := md.width(&m)
	if mw > w-4 {
		mw = w - 4
	}
	inner := mw - 4
	mh := h - 2
	content := md.view(&m, inner, mh-2)
	lines := strings.Split(content, "\n")
	if len(lines) > mh-2 {
		lines = lines[:mh-2]
	}
	boxH := len(lines) + 2
	if _, ok := md.(*docsModal); ok {
		boxH = mh
	}
	if _, ok := md.(*textModal); ok {
		boxH = min(mh, max(boxH, 8))
	}
	b := m.box(md.title(), mw, boxH, true, lines)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, b)
}
