package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

func input(m *Model, value, placeholder string) textinput.Model {
	t := textinput.New()
	t.Prompt = ""
	t.Placeholder = placeholder
	t.PlaceholderStyle = m.st.Muted
	t.TextStyle = m.st.Silver
	t.CharLimit = 4096
	t.SetValue(value)
	t.CursorEnd()
	t.Focus()
	return t
}

// field draws a text input as a filled box.
func (m *Model) field(t textinput.Model, w int, focus bool) string {
	t.Width = max(4, w-3)
	if !focus {
		t.Blur()
	}
	st := m.st.SelectedDim
	return st.Render(fit(" "+t.View(), w))
}

func (m *Model) current(key string) string {
	v, ok, _ := engine.Get(m.env.Config, key)
	if !ok {
		return ""
	}
	return fmt.Sprint(v)
}

// --- one-line text ---------------------------------------------------------------

type textEd struct {
	ki  engine.KeyInfo
	key string
	in  textinput.Model
	err string
}

func newText(m *Model, ki engine.KeyInfo, key string) *textEd {
	return &textEd{ki: ki, key: key, in: input(m, m.current(key), m.defaultOf(key))}
}
func (e *textEd) title() string { return e.ki.Title }
func (e *textEd) hints() string { return "enter save · empty = default · esc cancel" }
func (e *textEd) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		return true, nil
	case "enter":
		v := strings.TrimSpace(e.in.Value())
		var err error
		switch {
		case v == m.current(e.key):
			return true, nil
		case v == "" && e.ki.Required:
			err = fmt.Errorf("%s is required", e.ki.Title)
		case v == "":
			err = m.apply(edit{"unset", e.key, ""})
		default:
			err = m.apply(edit{"set", e.key, v})
		}
		if err != nil {
			e.err = err.Error()
			return false, nil
		}
		return true, nil
	}
	var cmd tea.Cmd
	e.in, cmd = e.in.Update(k)
	e.err = ""
	if err := engine.CheckValue(e.key, e.in.Value()); err != nil && e.in.Value() != "" {
		e.err = err.Error()
	}
	return false, cmd
}
func (e *textEd) view(m *Model, w, h int) []string {
	out := []string{m.field(e.in, w, true)}
	if e.key == "os.label" {
		out = append(out, m.st.Muted.Render(fmt.Sprintf("%d/11", len(e.in.Value()))))
	}
	if e.err != "" {
		out = append(out, styled(m.st.Red, wrapLines("✗ "+e.err, w))...)
	}
	out = append(append(out, ""), styled(m.st.Silver, wrapLines(e.ki.Help, w))...)
	if e.ki.Example != "" {
		out = append(append(out, ""), styled(m.st.Muted, wrapLines(e.ki.Example, w))...)
	}
	return out
}

// --- single choice -----------------------------------------------------------------

type option struct{ val, label, desc string }

type selectEd struct {
	head  string
	help  string
	opts  []option
	i     int
	now   string
	apply func(m *Model, v string) (tea.Cmd, error)
	err   string
}

func newSelect(m *Model, ki engine.KeyInfo, key string) *selectEd {
	e := &selectEd{head: ki.Title, help: ki.Help, now: m.current(key)}
	if e.now == "" {
		e.now = m.defaultOf(key)
	}
	if key == "build.distro" || strings.HasSuffix(key, "].distro") {
		e.opts = distroOptions(m)
	} else {
		for _, c := range ki.Choices {
			e.opts = append(e.opts, option{val: c, label: c})
		}
	}
	for i, o := range e.opts {
		if o.val == e.now {
			e.i = i
		}
	}
	e.apply = func(m *Model, v string) (tea.Cmd, error) { return nil, m.apply(edit{"set", key, v}) }
	return e
}

func distroOptions(m *Model) []option {
	var out []option
	for _, d := range distro.All() {
		var as []string
		for a := range d.Arches {
			as = append(as, a)
		}
		sort.Strings(as)
		out = append(out, option{d.ID, d.Name, fmt.Sprintf("%s · %s · %s · %s", d.Family, d.Init, d.Releases, strings.Join(as, " "))})
	}
	var ids []string
	for id := range m.conf.Distros {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out = append(out, option{id, id, "defined in this config"})
	}
	return out
}

func (e *selectEd) title() string { return e.head }
func (e *selectEd) hints() string { return "↑↓ choose · enter apply · esc cancel" }
func (e *selectEd) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch s := k.String(); s {
	case "esc", "q":
		return true, nil
	case "up", "k":
		e.i = (e.i + len(e.opts) - 1) % len(e.opts)
	case "down", "j", "tab":
		e.i = (e.i + 1) % len(e.opts)
	case "home":
		e.i = 0
	case "end":
		e.i = len(e.opts) - 1
	case "enter", " ":
		cmd, err := e.apply(m, e.opts[e.i].val)
		if err != nil {
			e.err = err.Error()
			return false, nil
		}
		return true, cmd
	default: // jump by first letter
		for d := 1; d <= len(e.opts); d++ {
			j := (e.i + d) % len(e.opts)
			if len(s) == 1 && strings.HasPrefix(strings.ToLower(e.opts[j].label), s) {
				e.i = j
				break
			}
		}
	}
	return false, nil
}
func (e *selectEd) view(m *Model, w, h int) []string {
	var body []string
	lw := 0
	for _, o := range e.opts {
		lw = max(lw, len([]rune(o.label)))
	}
	for i, o := range e.opts {
		mark := "  "
		if o.val == e.now {
			mark = "● "
		}
		l := fmt.Sprintf(" %s%-*s  %s", mark, lw, o.label, o.desc)
		if i == e.i {
			body = append(body, m.st.Selected.Render(fit(l, w)))
		} else {
			body = append(body, m.st.Silver.Render(fit(l, w)))
		}
	}
	foot := []string{}
	if e.err != "" {
		foot = append(append(foot, ""), styled(m.st.Red, wrapLines("✗ "+e.err, w))...)
	} else if e.help != "" {
		foot = append(append(foot, ""), styled(m.st.Muted, wrapLines(e.help, w))...)
	}
	return append(window(body, e.i, max(3, h-len(foot))), foot...)
}

// --- checkboxes -----------------------------------------------------------------------

type multiEd struct {
	ki  engine.KeyInfo
	key string
	on  map[string]bool
	i   int
	err string
}

func newMulti(m *Model, ki engine.KeyInfo, key string) *multiEd {
	e := &multiEd{ki: ki, key: key, on: map[string]bool{}}
	v, _, _ := engine.Get(m.env.Config, key)
	xs, _ := v.([]any)
	for _, x := range xs {
		s := fmt.Sprint(x)
		if r, ok := ki.Deprecated[s]; ok {
			s = r
		}
		e.on[s] = true
	}
	if len(xs) == 0 && key == "build.outputs" {
		e.on["iso"] = true
	}
	return e
}

var outputHelp = map[string]string{"iso": "live medium for USB sticks, DVDs and VMs", "disk": "raw disk image that boots and keeps changes",
	"tar": "root filesystem as a tarball", "squashfs": "root filesystem as squashfs", "oci": "container image for podman and docker"}

func (e *multiEd) title() string { return e.ki.Title }
func (e *multiEd) hints() string { return "space toggle · enter save · esc cancel" }
func (e *multiEd) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	n := len(e.ki.Choices)
	switch k.String() {
	case "esc", "q":
		return true, nil
	case "up", "k":
		e.i = (e.i + n - 1) % n
	case "down", "j", "tab":
		e.i = (e.i + 1) % n
	case " ", "x":
		c := e.ki.Choices[e.i]
		e.on[c] = !e.on[c]
		e.err = ""
	case "enter":
		var xs []string
		for _, c := range e.ki.Choices {
			if e.on[c] {
				xs = append(xs, c)
			}
		}
		op := edit{"set", e.key, strings.Join(xs, ",")}
		if len(xs) == 0 {
			if m.current(e.key) == "" {
				return true, nil
			}
			op = edit{"unset", e.key, ""}
		}
		if err := m.apply(op); err != nil {
			e.err = err.Error()
			return false, nil
		}
		return true, nil
	}
	return false, nil
}
func (e *multiEd) view(m *Model, w, h int) []string {
	var out []string
	for i, c := range e.ki.Choices {
		box := "[ ]"
		if e.on[c] {
			box = "[✓]"
		}
		l := fmt.Sprintf(" %s %-18s %s", box, c, outputHelp[c])
		if i == e.i {
			out = append(out, m.st.Selected.Render(fit(l, w)))
		} else {
			out = append(out, m.st.Silver.Render(fit(l, w)))
		}
	}
	if e.err != "" {
		out = append(append(out, ""), styled(m.st.Red, wrapLines("✗ "+e.err, w))...)
	}
	return append(append(out, ""), styled(m.st.Muted, wrapLines(e.ki.Help, w))...)
}

// --- lists ---------------------------------------------------------------------------------

type listEd struct {
	ki  engine.KeyInfo
	key string
	in  textinput.Model
	i   int // -1: the input line, else an item
	sug []string
	si  int
	err string
}

func newList(m *Model, ki engine.KeyInfo, key string) *listEd {
	return &listEd{ki: ki, key: key, i: -1, in: input(m, "", "type a name, enter adds it")}
}

func (e *listEd) items(m *Model) []string {
	v, _, _ := engine.Get(m.env.Config, e.key)
	var out []string
	if xs, ok := v.([]any); ok {
		for _, x := range xs {
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

// candidates are the known values for completion.
func (e *listEd) candidates(m *Model) []string {
	switch e.key {
	case "pacman.packages":
		var out []string
		for n := range engine.SyncNames() {
			out = append(out, n)
		}
		sort.Strings(out)
		return out
	case "software.packages":
		if m.conf.Build.Distro == "" || m.conf.Build.Distro == "arch" {
			return (&listEd{key: "pacman.packages"}).candidates(m)
		}
	case "pacman.local_packages":
		var out []string
		ps, _ := filepath.Glob(filepath.Join(m.env.Project, "pkgbuilds", "*", "PKGBUILD"))
		for _, p := range ps {
			out = append(out, filepath.Base(filepath.Dir(p)))
		}
		return out
	}
	return nil
}

func (e *listEd) suggest(m *Model) {
	e.sug, e.si = nil, 0
	q := strings.TrimSpace(e.in.Value())
	if q == "" {
		return
	}
	var pre, sub []string
	for _, c := range e.candidates(m) {
		if strings.HasPrefix(c, q) {
			pre = append(pre, c)
		} else if strings.Contains(c, q) {
			sub = append(sub, c)
		}
	}
	sort.SliceStable(pre, func(i, j int) bool { return len(pre[i]) < len(pre[j]) })
	e.sug = append(pre, sub...)
	if len(e.sug) > 6 {
		e.sug = e.sug[:6]
	}
}

func (e *listEd) title() string { return e.ki.Title }
func (e *listEd) hints() string {
	return "enter add · tab complete · ↑↓ select an item · del remove it · esc done"
}
func (e *listEd) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	its := e.items(m)
	switch k.String() {
	case "esc":
		return true, nil
	case "up":
		e.i = max(-1, e.i-1)
		return false, nil
	case "down":
		e.i = min(len(its)-1, e.i+1)
		return false, nil
	case "delete", "ctrl+d":
		if e.i >= 0 && e.i < len(its) {
			if err := m.apply(edit{"rm", e.key, its[e.i]}); err != nil {
				e.err = err.Error()
			}
			e.i = min(e.i, len(e.items(m))-1)
		}
		return false, nil
	case "tab":
		if len(e.sug) > 0 {
			e.in.SetValue(e.sug[e.si%len(e.sug)])
			e.in.CursorEnd()
			e.si++
		}
		return false, nil
	case "enter":
		v := strings.TrimSpace(e.in.Value())
		if v == "" {
			return e.i < 0, nil
		}
		if err := m.apply(edit{"add", e.key, v}); err != nil {
			e.err = err.Error()
			return false, nil
		}
		e.in.SetValue("")
		e.sug, e.err, e.i = nil, "", -1
		return false, nil
	}
	var cmd tea.Cmd
	e.in, cmd = e.in.Update(k)
	e.i, e.err = -1, ""
	e.suggest(m)
	return false, cmd
}
func (e *listEd) view(m *Model, w, h int) []string {
	out := []string{m.field(e.in, w, e.i < 0)}
	if len(e.sug) > 0 {
		out = append(out, m.st.Muted.Render(fit(" tab: "+strings.Join(e.sug, "  "), w)))
	} else {
		out = append(out, "")
	}
	if e.err != "" {
		out = append(out, styled(m.st.Red, wrapLines("✗ "+e.err, w))...)
	}
	its := e.items(m)
	var body []string
	for i, x := range its {
		l := "   " + x
		if i == e.i {
			body = append(body, m.st.Selected.Render(fit(l, w)))
		} else {
			body = append(body, m.st.Silver.Render(fit(l, w)))
		}
	}
	if len(its) == 0 {
		body = []string{m.st.Muted.Render("   (empty)")}
	}
	foot := append([]string{""}, styled(m.st.Muted, wrapLines(e.ki.Help, w))...)
	out = append(out, m.st.Heading.Render(fmt.Sprintf(" %d in the list", len(its))))
	return append(append(out, window(body, max(0, e.i), max(3, h-len(out)-len(foot)))...), foot...)
}

// --- yes / no -----------------------------------------------------------------------------------

type confirmBox struct {
	head, body string
	yes        func(m *Model) tea.Cmd
	i          int
}

func confirm(head, body string, yes func(m *Model) tea.Cmd) *confirmBox {
	return &confirmBox{head: head, body: body, yes: yes}
}
func (c *confirmBox) title() string { return c.head }
func (c *confirmBox) hints() string { return "y yes · n no" }
func (c *confirmBox) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "y", "Y":
		return true, c.yes(m)
	case "n", "N", "esc", "q":
		return true, nil
	case "left", "right", "tab", "h", "l":
		c.i = 1 - c.i
	case "enter":
		if c.i == 1 {
			return true, c.yes(m)
		}
		return true, nil
	}
	return false, nil
}
func (c *confirmBox) view(m *Model, w, h int) []string {
	out := styled(m.st.Silver, wrapLines(c.body, w))
	no, yes := m.st.Selected.Render("  No  "), m.st.SelectedDim.Render("  Yes  ")
	if c.i == 1 {
		no, yes = m.st.SelectedDim.Render("  No  "), m.st.BadgeRed.Render(" Yes ")
	}
	return append(out, "", no+"  "+yes)
}

// --- a menu of actions ----------------------------------------------------------------------------

func menu(head string, opts []option, run func(m *Model, v string) tea.Cmd) *selectEd {
	return &selectEd{head: head, opts: opts, apply: func(m *Model, v string) (tea.Cmd, error) { return run(m, v), nil }}
}

func imageMenu(p string) *selectEd {
	opts := []option{{"uefi", "Boot test, UEFI", "headless; proves it reaches a login prompt"}, {"bios", "Boot test, BIOS", "the same with legacy firmware"},
		{"win", "Open in a window", "use the system in QEMU"}, {"del", "Delete this image", "asks first"}}
	return menu(filepath.Base(p), opts, func(m *Model, v string) tea.Cmd {
		switch v {
		case "uefi", "bios":
			return m.startTest(v == "uefi", p)
		case "win":
			return m.startCLI("window", "run", "--uefi", p)
		}
		m.push(confirm("Delete "+filepath.Base(p)+"?", "The file is removed from out/. This cannot be undone.", func(m *Model) tea.Cmd {
			if err := os.Remove(p); err != nil {
				m.fail("%v", err)
			} else {
				os.Remove(p + ".sha256")
				m.say("deleted %s", filepath.Base(p))
			}
			m.scanImages()
			m.clamp()
			return nil
		}))
		return nil
	})
}
