package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m model) View() string {
	if !m.ready || m.width < 20 || m.height < 8 {
		return "szmelc-tui — terminal too small\n"
	}

	body := lipgloss.JoinHorizontal(lipgloss.Top,
		m.viewList(),
		m.viewDetail(),
	)
	screen := strings.Join([]string{m.viewHeader(), "", body, m.viewFooter()}, "\n")

	switch {
	case m.menuOpen:
		return m.modal(m.viewMenu())
	case m.inputOpen:
		return m.modal(m.viewInput())
	}
	return screen
}

func (m model) viewHeader() string {
	left := stTitle.Render("SzmelcISO") + stFooter.Render(" · "+filepath.Base(m.cfgPath))

	health := stOK.Render("clean")
	if m.out.Reds > 0 || m.out.Yellows > 0 {
		parts := []string{}
		if m.out.Reds > 0 {
			parts = append(parts, stRed.Render(fmt.Sprintf("%d red", m.out.Reds)))
		}
		if m.out.Yellows > 0 {
			parts = append(parts, stYellow.Render(fmt.Sprintf("%d yellow", m.out.Yellows)))
		}
		health = strings.Join(parts, stFooter.Render(" · "))
	}
	if n := len(m.out.Orphans); n > 0 {
		health += stFooter.Render(fmt.Sprintf("  (%d unplaced)", n))
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(health)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + health
}

func (m model) viewList() string {
	w := m.listWidth()
	rows := m.rows()
	top := m.windowTop(rows)
	h := m.listHeight()

	var b strings.Builder
	for i := top; i < len(rows) && i < top+h; i++ {
		r := rows[i]
		if r.header {
			b.WriteString(stSection.Render("[" + r.text + "]"))
			b.WriteString("\n")
			continue
		}
		it := m.out.Items[r.item]

		selected := r.item == m.cursor
		marker := "  "
		if selected {
			marker = "▸ "
		}
		// Lay out from the plain strings, then style — so the value column
		// sits in the same place whether or not the row is selected. The
		// label is capped one short of the column so there is always at
		// least one space of padding and the column never drifts.
		label := truncate(marker+it.Label, w/2-1)
		val := truncate(it.Value, w-w/2-4)
		pad := w/2 - lipgloss.Width(label)
		if pad < 1 {
			pad = 1
		}

		var line string
		if selected {
			line = stSelected.Render(label + strings.Repeat(" ", pad) + val)
		} else {
			// The validation engine drives the colour, so problems are
			// visible in place rather than only in a report.
			st := stLabel
			switch it.Level {
			case "red":
				st = stRed
			case "yellow":
				st = stYellow
			}
			line = st.Render(label) + strings.Repeat(" ", pad) + stValue.Render(val)
		}
		b.WriteString(line + "\n")
	}
	// Findings that belong to no row (a missing required key, an unknown key)
	// would otherwise vanish from the TUI entirely.
	if len(m.out.Orphans) > 0 {
		b.WriteString("\n" + stSection.Render("[unplaced]") + "\n")
		for _, f := range m.out.Orphans {
			st := stYellow
			if f.Level == "red" {
				st = stRed
			}
			b.WriteString("  " + st.Render(truncate(f.Msg, w-3)) + "\n")
		}
	}

	return lipgloss.NewStyle().Width(w).Height(h).Render(b.String())
}

func (m model) viewDetail() string {
	title := stFooter.Render("│ ")
	if m.focus == paneDetail {
		title = stTitle.Render("│ ")
	}
	content := m.detail.View()
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = title + lines[i]
	}
	return strings.Join(lines, "\n")
}

func (m model) viewFooter() string {
	keys := "↑↓/jk move · tab pane · d detail · e edit · E ref · ` actions · r reload · q quit"
	if m.status != "" {
		st := stOK
		if m.statusErr {
			st = stErr
		}
		return stFooter.Render(truncate(keys, m.width)) + "\n" + st.Render(truncate(m.status, m.width))
	}
	return stFooter.Render(truncate(keys, m.width))
}

func (m model) viewMenu() string {
	// Build the lines first, then show a window around the selection so the
	// menu still works on a short terminal.
	type mline struct {
		text string
		idx  int // action index, -1 for a group heading
	}
	var lines []mline
	group := ""
	for i, a := range m.actions {
		if a.Group != group {
			group = a.Group
			if group != "" {
				lines = append(lines, mline{stSection.Render(group), -1})
			}
		}
		text := truncate(fmt.Sprintf("  %-14s %s", a.Name, a.Desc), m.width-8)
		if i == m.menuIdx {
			text = stSelected.Render(truncate(fmt.Sprintf("▸ %-14s %s", a.Name, a.Desc), m.width-8))
		}
		lines = append(lines, mline{text, i})
	}

	avail := m.height - 8 // title, blank, footer, borders, centring slack
	top := 0
	if avail > 0 && len(lines) > avail {
		cur := 0
		for i, l := range lines {
			if l.idx == m.menuIdx {
				cur = i
				break
			}
		}
		top = clamp(cur-avail/2, 0, len(lines)-avail)
	} else {
		avail = len(lines)
	}

	var b strings.Builder
	b.WriteString(stTitle.Render("actions") + stFooter.Render("  (every entry is a make target)") + "\n\n")
	for i := top; i < len(lines) && i < top+avail; i++ {
		b.WriteString(lines[i].text + "\n")
	}
	b.WriteString("\n" + stFooter.Render("enter run · esc close"))
	return stBox.Render(b.String())
}

func (m model) viewInput() string {
	a := m.pendingAction
	name, v := "", ""
	if a != nil {
		name = a.Name
		if len(a.Vars) > 0 {
			v = a.Vars[0]
		}
	}
	body := fmt.Sprintf("%s\n\n%s\n\n%s",
		stTitle.Render("make "+name),
		stFooter.Render(v+" is required for this target"),
		m.input.View(),
	)
	return stBox.Render(body + "\n\n" + stFooter.Render("enter run · esc cancel"))
}

// modal centres a box on an otherwise empty screen. The menu deliberately
// replaces the body rather than floating over it — compositing would buy
// nothing here and cost a lot of width arithmetic.
func (m model) modal(box string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
