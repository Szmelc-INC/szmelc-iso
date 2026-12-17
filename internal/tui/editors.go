package tui

// Modal editors, one per key kind. Each one edits through Model.apply →
// engine.Edit, i.e. exactly what `szmelc-iso config …` does; errors are shown
// inline and the modal stays open so the user can correct the input.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/internal/diagnose"
	"github.com/sernik77/szmelc-iso/internal/engine"
)

// modal is anything drawn over the body.
type modal interface {
	title() string
	hints() string
	width(m *Model) int
	update(m *Model, k tea.KeyMsg) (closed bool, cmd tea.Cmd)
	view(m *Model, w, h int) string
}

type mouseModal interface {
	mouse(m *Model, ev tea.MouseMsg) tea.Cmd
}

func newInput(st *Model, placeholder, value string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = placeholder
	ti.CharLimit = 4096
	ti.PromptStyle = st.st.Prompt
	ti.PlaceholderStyle = st.st.Muted
	ti.SetValue(value)
	ti.CursorEnd()
	ti.Focus()
	return ti
}

func helpBlock(m *Model, ki engine.KeyInfo, w int) []string {
	var out []string
	for _, l := range strings.Split(wrapText(ki.Help, w), "\n") {
		out = append(out, m.st.Silver.Render(l))
	}
	return out
}

func errLine(m *Model, err string, w int) []string {
	if err == "" {
		return nil
	}
	var out []string
	for _, l := range strings.Split(wrapText("✗ "+err, w), "\n") {
		out = append(out, m.st.Red.Render(l))
	}
	return out
}

// --- text -------------------------------------------------------------------

type textEditor struct {
	ki    engine.KeyInfo
	input textinput.Model
	err   string
	back  modal // reopened on close (e.g. the files list after editing a mode)
}

func (e *textEditor) done(m *Model) (bool, tea.Cmd) {
	if e.back != nil {
		m.modal = e.back
	}
	return true, nil
}

func newTextEditor(m *Model, ki engine.KeyInfo) *textEditor {
	cur := ""
	if v, ok := m.value(ki.Key); ok {
		cur = fmt.Sprint(v)
	} else if v, ok := lookupIndexed(m, ki.Key); ok {
		cur = v
	}
	return &textEditor{ki: ki, input: newInput(m, ki.Title, cur)}
}

// lookupIndexed reads files[N].field values, which value() does not index.
func lookupIndexed(m *Model, key string) (string, bool) {
	var i int
	var field string
	if n, _ := fmt.Sscanf(strings.Replace(key, "].", "] ", 1), "files[%d] %s", &i, &field); n == 2 {
		fs := m.files()
		if i < len(fs) {
			switch field {
			case "src":
				return fs[i].Src, true
			case "dst":
				return fs[i].Dst, true
			case "mode":
				return fs[i].Mode, true
			}
		}
	}
	return "", false
}

func (e *textEditor) title() string      { return e.ki.Title + "  " + e.ki.Key }
func (e *textEditor) hints() string      { return "enter save · esc cancel · ctrl+u clear" }
func (e *textEditor) width(m *Model) int { return 64 }
func (e *textEditor) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		return e.done(m)
	case "enter":
		v := strings.TrimSpace(e.input.Value())
		if v == "" {
			if e.ki.Required {
				e.err = e.ki.Key + " is required"
				return false, nil
			}
			if _, ok := m.value(e.ki.Key); ok {
				if err := m.apply("unset", e.ki.Key, ""); err != nil {
					e.err = err.Error()
					return false, nil
				}
			}
			return e.done(m)
		}
		if err := m.apply("set", e.ki.Key, v); err != nil {
			e.err = err.Error()
			return false, nil
		}
		return e.done(m)
	}
	var c tea.Cmd
	e.input, c = e.input.Update(k)
	e.err = ""
	return false, c
}

func (e *textEditor) view(m *Model, w, h int) string {
	e.input.Width = w - 4
	lines := helpBlock(m, e.ki, w)
	lines = append(lines, "", e.input.View())
	if e.ki.Key == "os.label" {
		n := len(e.input.Value())
		c := m.st.Green
		if n > 11 {
			c = m.st.Red
		}
		lines = append(lines, c.Render(fmt.Sprintf("  %d/11 characters", n)))
	}
	if e.ki.Example != "" {
		lines = append(lines, m.st.Muted.Render("  e.g. "+e.ki.Example))
	}
	lines = append(lines, errLine(m, e.err, w)...)
	return strings.Join(lines, "\n")
}

// --- select -----------------------------------------------------------------

type selectEditor struct {
	ki  engine.KeyInfo
	idx int
	err string
}

func newSelectEditor(m *Model, ki engine.KeyInfo) *selectEditor {
	e := &selectEditor{ki: ki}
	if v, ok := m.value(ki.Key); ok {
		for i, c := range ki.Choices {
			if c == fmt.Sprint(v) {
				e.idx = i
			}
		}
	}
	return e
}

func (e *selectEditor) title() string      { return e.ki.Title }
func (e *selectEditor) hints() string      { return "↑↓ choose · enter save · esc cancel" }
func (e *selectEditor) width(m *Model) int { return 56 }
func (e *selectEditor) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc", "q":
		return true, nil
	case "up", "k":
		if e.idx > 0 {
			e.idx--
		}
	case "down", "j":
		if e.idx < len(e.ki.Choices)-1 {
			e.idx++
		}
	case "enter", " ":
		if err := m.apply("set", e.ki.Key, e.ki.Choices[e.idx]); err != nil {
			e.err = err.Error()
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func (e *selectEditor) view(m *Model, w, h int) string {
	lines := helpBlock(m, e.ki, w)
	lines = append(lines, "")
	for i, c := range e.ki.Choices {
		row := "  ( ) " + c
		if i == e.idx {
			lines = append(lines, m.st.Selected.Render(pad(" (•) "+c, w)))
			continue
		}
		lines = append(lines, row)
	}
	lines = append(lines, errLine(m, e.err, w)...)
	return strings.Join(lines, "\n")
}

// --- multi (checkboxes) -----------------------------------------------------

var bootmodeHelp = map[string]string{
	"bios.syslinux":     "legacy BIOS (syslinux)",
	"uefi.systemd-boot": "UEFI, systemd-boot (releng default)",
	"uefi.grub":         "UEFI, GRUB (Secure Boot shims)",
}

type multiEditor struct {
	ki      engine.KeyInfo
	idx     int
	checked map[string]bool
	note    string
	err     string
}

func newMultiEditor(m *Model, ki engine.KeyInfo) *multiEditor {
	e := &multiEditor{ki: ki, checked: map[string]bool{}}
	v, _ := m.value(ki.Key)
	var migrated []string
	for _, s := range strList(v) {
		if r, ok := ki.Deprecated[s]; ok {
			e.checked[r] = true
			migrated = append(migrated, s+" → "+r)
			continue
		}
		e.checked[s] = true
	}
	if len(migrated) > 0 {
		e.note = "deprecated values pre-mapped (saved on enter): " + strings.Join(migrated, ", ")
	}
	return e
}

func (e *multiEditor) title() string { return e.ki.Title }
func (e *multiEditor) hints() string {
	return "↑↓ move · space toggle · enter save · esc cancel"
}
func (e *multiEditor) width(m *Model) int { return 66 }
func (e *multiEditor) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc", "q":
		return true, nil
	case "up", "k":
		if e.idx > 0 {
			e.idx--
		}
	case "down", "j":
		if e.idx < len(e.ki.Choices)-1 {
			e.idx++
		}
	case " ", "x":
		c := e.ki.Choices[e.idx]
		e.checked[c] = !e.checked[c]
		e.err = ""
	case "enter":
		var sel []string
		for _, c := range e.ki.Choices {
			if e.checked[c] {
				sel = append(sel, c)
			}
		}
		if len(sel) == 0 {
			e.err = "pick at least one"
			return false, nil
		}
		if err := m.apply("set", e.ki.Key, strings.Join(sel, ",")); err != nil {
			e.err = err.Error()
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func (e *multiEditor) view(m *Model, w, h int) string {
	lines := helpBlock(m, e.ki, w)
	lines = append(lines, "")
	for i, c := range e.ki.Choices {
		box := "[ ]"
		if e.checked[c] {
			box = "[✓]"
		}
		row := fmt.Sprintf(" %s %-20s %s", box, c, bootmodeHelp[c])
		if i == e.idx {
			lines = append(lines, m.st.Selected.Render(pad(row, w)))
		} else {
			lines = append(lines, row)
		}
	}
	if e.note != "" {
		lines = append(lines, "", m.st.Yellow.Render(wrapText(e.note, w)))
	}
	lines = append(lines, errLine(m, e.err, w)...)
	return strings.Join(lines, "\n")
}

// --- lists (packages, local packages, repos, files) -------------------------

type listKind int

const (
	listStrings listKind = iota
	listRepos
	listFiles
)

type listEditor struct {
	ki      engine.KeyInfo
	kind    listKind
	idx     int // selected row in the current list
	off     int
	input   textinput.Model
	sugg    []string
	suggIdx int
	err     string
}

func newListEditor(m *Model, ki engine.KeyInfo) *listEditor {
	ph := "add: names separated by spaces (tab completes)"
	if ki.Key == "pacman.local_packages" {
		ph = "add: a directory name under pkgbuilds/"
	}
	e := &listEditor{ki: ki, kind: listStrings, input: newInput(m, ph, "")}
	e.refresh(m)
	return e
}

func newReposEditor(m *Model, ki engine.KeyInfo) *listEditor {
	return &listEditor{ki: ki, kind: listRepos, input: newInput(m, "add: name=https://server/$arch", "")}
}

func newFilesEditor(m *Model, ki engine.KeyInfo) *listEditor {
	e := &listEditor{ki: ki, kind: listFiles, input: newInput(m, "add: src [dst] [mode]   e.g. etc/motd /etc/motd 0644", "")}
	e.refresh(m)
	return e
}

func (e *listEditor) rows(m *Model) []string {
	switch e.kind {
	case listRepos:
		var out []string
		for _, r := range m.repos() {
			out = append(out, r.Name+"  "+r.Server)
		}
		return out
	case listFiles:
		var out []string
		for _, f := range m.files() {
			out = append(out, fmt.Sprintf("%s → %s  (%s)", f.Src, f.Dst, f.Mode))
		}
		return out
	}
	v, _ := m.value(e.ki.Key)
	return strList(v)
}

// itemID is what `rm` needs for the selected row.
func (e *listEditor) itemID(m *Model) (string, bool) {
	rows := e.rows(m)
	if e.idx < 0 || e.idx >= len(rows) {
		return "", false
	}
	switch e.kind {
	case listRepos:
		return m.repos()[e.idx].Name, true
	case listFiles:
		return m.files()[e.idx].Src, true
	}
	return rows[e.idx], true
}

func (e *listEditor) title() string { return e.ki.Title }
func (e *listEditor) hints() string {
	h := "enter add · ↑↓ select · ctrl+d remove · tab complete (ctrl+n/p pick) · esc close"
	if e.kind == listFiles {
		h = "enter add · ↑↓ select · ctrl+d remove · ctrl+e edit mode · tab complete · esc close"
	}
	return h
}
func (e *listEditor) width(m *Model) int { return 76 }

func (e *listEditor) refresh(m *Model) {
	cur := strings.TrimSpace(e.input.Value())
	if f := strings.Fields(cur); len(f) > 0 && !strings.HasSuffix(cur, " ") {
		cur = f[len(f)-1]
	} else if strings.HasSuffix(e.input.Value(), " ") {
		cur = ""
	}
	e.sugg, e.suggIdx = nil, 0
	var pool []string
	switch {
	case e.ki.Key == "pacman.packages" && len(cur) >= 2:
		have := map[string]bool{}
		for _, r := range e.rows(m) {
			have[r] = true
		}
		for n := range engine.SyncNames() {
			if strings.HasPrefix(n, cur) && !have[n] {
				pool = append(pool, n)
			}
		}
		sort.Slice(pool, func(i, j int) bool {
			if len(pool[i]) != len(pool[j]) {
				return len(pool[i]) < len(pool[j])
			}
			return pool[i] < pool[j]
		})
	case e.ki.Key == "pacman.local_packages":
		have := map[string]bool{}
		for _, r := range e.rows(m) {
			have[r] = true
		}
		for _, n := range m.pkgbuildDirs() {
			if strings.HasPrefix(n, cur) && !have[n] {
				pool = append(pool, n)
			}
		}
	case e.kind == listFiles && !strings.Contains(strings.TrimSpace(e.input.Value()), " "):
		for _, f := range m.unmappedOverlay() {
			if strings.HasPrefix(f, cur) {
				pool = append(pool, f)
			}
		}
	}
	if len(pool) > 6 {
		pool = pool[:6]
	}
	e.sugg = pool
}

func (e *listEditor) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	rows := e.rows(m)
	switch k.String() {
	case "esc":
		if e.input.Value() != "" {
			e.input.SetValue("")
			e.refresh(m)
			return false, nil
		}
		return true, nil
	case "up":
		if e.idx > 0 {
			e.idx--
		}
		return false, nil
	case "down":
		if e.idx < len(rows)-1 {
			e.idx++
		}
		return false, nil
	case "ctrl+n":
		if e.suggIdx < len(e.sugg)-1 {
			e.suggIdx++
		}
		return false, nil
	case "ctrl+p":
		if e.suggIdx > 0 {
			e.suggIdx--
		}
		return false, nil
	case "tab":
		if len(e.sugg) > 0 {
			v := e.input.Value()
			i := strings.LastIndex(v, " ")
			e.input.SetValue(v[:i+1] + e.sugg[e.suggIdx] + " ")
			e.input.CursorEnd()
			e.refresh(m)
		}
		return false, nil
	case "ctrl+d", "delete":
		id, ok := e.itemID(m)
		if !ok {
			return false, nil
		}
		if err := m.apply("rm", e.ki.Key, id); err != nil {
			e.err = err.Error()
		} else {
			e.err = ""
			if e.idx >= len(e.rows(m)) && e.idx > 0 {
				e.idx--
			}
		}
		return false, nil
	case "ctrl+e":
		if e.kind == listFiles && e.idx < len(rows) {
			ki, _ := engine.Lookup("files[].mode")
			ki.Key = fmt.Sprintf("files[%d].mode", e.idx)
			ki.Title = "Mode of " + m.files()[e.idx].Src
			te := newTextEditor(m, ki)
			te.back = e
			m.openModal(te)
		}
		return false, nil
	case "enter":
		v := strings.TrimSpace(e.input.Value())
		if v == "" {
			return true, nil
		}
		var err error
		switch e.kind {
		case listStrings:
			for _, item := range strings.Fields(v) {
				if err = m.apply("add", e.ki.Key, item); err != nil {
					break
				}
			}
		default:
			err = m.apply("add", e.ki.Key, v)
		}
		if err != nil {
			e.err = err.Error()
			return false, nil
		}
		e.err = ""
		e.input.SetValue("")
		e.idx = len(e.rows(m)) - 1
		e.refresh(m)
		return false, nil
	}
	var c tea.Cmd
	e.input, c = e.input.Update(k)
	e.refresh(m)
	return false, c
}

func (e *listEditor) view(m *Model, w, h int) string {
	e.input.Width = w - 4
	lines := helpBlock(m, e.ki, w)
	lines = append(lines, "")
	rows := e.rows(m)
	findings := m.findingsFor(e.ki.Key)
	listH := h - len(lines) - 6 - len(e.sugg)
	if listH < 3 {
		listH = 3
	}
	if e.idx < e.off {
		e.off = e.idx
	}
	if e.idx >= e.off+listH {
		e.off = e.idx - listH + 1
	}
	if len(rows) == 0 {
		lines = append(lines, m.st.Muted.Render("  (empty)"))
	}
	for i := e.off; i < len(rows) && i < e.off+listH; i++ {
		mark := "  "
		for _, f := range findings {
			if strings.Contains(f.Msg, fmt.Sprintf("%q", rows[i])) || strings.Contains(f.Key, fmt.Sprintf("[%d]", i)) {
				if f.Level == "red" {
					mark = m.st.Red.Render("✗ ")
				} else if mark == "  " {
					mark = m.st.Yellow.Render("! ")
				}
			}
		}
		row := truncate(rows[i], w-4)
		if i == e.idx {
			lines = append(lines, mark+m.st.Selected.Render(pad(row, w-2)))
		} else {
			lines = append(lines, mark+row)
		}
	}
	if more := len(rows) - (e.off + listH); more > 0 {
		lines = append(lines, m.st.Muted.Render(fmt.Sprintf("  … %d more (↑↓)", more)))
	}
	lines = append(lines, m.st.Muted.Render(fmt.Sprintf("  %s", plural(len(rows), "item"))), "", e.input.View())
	for i, s := range e.sugg {
		if i == e.suggIdx {
			lines = append(lines, "    "+m.st.Key.Render(s)+m.st.Muted.Render("  ⇥"))
		} else {
			lines = append(lines, "    "+m.st.Muted.Render(s))
		}
	}
	lines = append(lines, errLine(m, e.err, w)...)
	return strings.Join(lines, "\n")
}

// --- confirm ----------------------------------------------------------------

type confirmModal struct {
	head, body string
	yes        bool
	onYes      func(*Model) tea.Cmd
}

func newConfirm(head, body string, onYes func(*Model) tea.Cmd) *confirmModal {
	return &confirmModal{head: head, body: body, onYes: onYes}
}

func (c *confirmModal) title() string      { return c.head }
func (c *confirmModal) hints() string      { return "y yes · n / esc no · ←→ choose · enter confirm" }
func (c *confirmModal) width(m *Model) int { return 60 }
func (c *confirmModal) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "y", "Y":
		return true, c.onYes(m)
	case "n", "N", "esc", "q":
		return true, nil
	case "left", "right", "h", "l", "tab":
		c.yes = !c.yes
	case "enter":
		if c.yes {
			return true, c.onYes(m)
		}
		return true, nil
	}
	return false, nil
}

func (c *confirmModal) view(m *Model, w, h int) string {
	yes, no := "  Yes  ", "  No  "
	if c.yes {
		yes = m.st.BadgeRed.Render(yes)
		no = m.st.SelectedDim.Render(no)
	} else {
		yes = m.st.SelectedDim.Render(yes)
		no = m.st.Selected.Render(no)
	}
	return m.st.Silver.Render(wrapText(c.body, w)) + "\n\n" + yes + "  " + no
}

// --- recovery ---------------------------------------------------------------

type recoveryOpt struct {
	label string
	do    func(*Model) tea.Cmd
}

type recoveryModal struct {
	job   string
	args  []string
	code  int
	diags []diagnose.Diagnosis
	opts  []recoveryOpt
	idx   int
}

func newRecovery(m *Model, title string, args []string, code int, ds []diagnose.Diagnosis) *recoveryModal {
	r := &recoveryModal{job: title, args: args, code: code, diags: ds}
	seen := map[string]bool{}
	for _, d := range ds {
		if d.ID != "validation" {
			continue
		}
		for _, f := range m.findings {
			k := baseKey(f.Key)
			if f.Level == "red" && k != "" && !seen["k"+k] {
				seen["k"+k] = true
				r.opts = append(r.opts, recoveryOpt{"Fix: edit " + k + " — " + truncate(f.Msg, 50), func(mm *Model) tea.Cmd { return mm.editKey(k) }})
			}
		}
	}
	for _, d := range ds {
		if d.Key != "" && !seen["k"+d.Key] {
			key := d.Key
			seen["k"+key] = true
			r.opts = append(r.opts, recoveryOpt{"Fix: edit " + key, func(mm *Model) tea.Cmd { return mm.editKey(key) }})
		}
	}
	r.opts = append(r.opts,
		recoveryOpt{"Retry", func(mm *Model) tea.Cmd { return mm.startJob(title, args...) }},
		recoveryOpt{"Retry in the terminal (interactive)", func(mm *Model) tea.Cmd { return mm.runForeground(title, args...) }},
		recoveryOpt{"Show the full log", func(mm *Model) tea.Cmd { mm.showLog, mm.focus = true, focusLog; return nil }},
	)
	for _, d := range ds {
		if d.Doc != "" && !seen["d"+d.Doc] {
			doc := d.Doc
			seen["d"+doc] = true
			r.opts = append(r.opts, recoveryOpt{"Read: docs " + doc, func(mm *Model) tea.Cmd { mm.openModal(newDocs(mm, doc)); return nil }})
		}
	}
	r.opts = append(r.opts, recoveryOpt{"Close", func(*Model) tea.Cmd { return nil }})
	return r
}

func (r *recoveryModal) title() string { return fmt.Sprintf("%s failed (exit %d)", r.job, r.code) }
func (r *recoveryModal) hints() string {
	return "↑↓ choose · enter run · 1-9 quick pick · esc close"
}
func (r *recoveryModal) width(m *Model) int { return 84 }
func (r *recoveryModal) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	s := k.String()
	switch s {
	case "esc", "q":
		return true, nil
	case "up", "k":
		if r.idx > 0 {
			r.idx--
		}
	case "down", "j":
		if r.idx < len(r.opts)-1 {
			r.idx++
		}
	case "enter":
		o := r.opts[r.idx]
		m.modal = nil
		return true, o.do(m)
	default:
		if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
			if i := int(s[0] - '1'); i < len(r.opts) {
				m.modal = nil
				return true, r.opts[i].do(m)
			}
		}
	}
	return false, nil
}

func (r *recoveryModal) view(m *Model, w, h int) string {
	var lines []string
	for _, d := range r.diags {
		lines = append(lines, m.st.BadgeRed.Render("✗ "+truncate(d.Title, w-4)))
		lines = append(lines, m.st.Silver.Render(wrapText(d.Why, w-2)))
		if d.Line != "" {
			lines = append(lines, m.st.Muted.Render(truncate("│ "+d.Line, w)))
		}
		for _, f := range d.Fixes {
			lines = append(lines, "  "+m.st.Key.Render("›")+" "+truncate(f, w-4))
		}
		lines = append(lines, "")
	}
	lines = append(lines, m.st.Heading.Render("What now?"))
	for i, o := range r.opts {
		row := fmt.Sprintf(" %d  %s", i+1, o.label)
		if i == r.idx {
			lines = append(lines, m.st.Selected.Render(pad(row, w)))
		} else {
			lines = append(lines, row)
		}
	}
	return strings.Join(lines, "\n")
}

// baseKey maps a finding key to the menu key that edits it
// ("files[1].mode" -> "files", "pacman.repos[0]" -> "pacman.repos").
func baseKey(k string) string {
	if i := strings.IndexByte(k, '['); i > 0 {
		return k[:i]
	}
	if _, ok := engine.Lookup(k); ok {
		return k
	}
	return ""
}
