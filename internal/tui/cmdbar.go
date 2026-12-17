package tui

// The command bar: `/` (or `:`) focuses it. What you type is a szmelc-iso
// command line ("/build --test", "/config add pacman.packages htop") with a
// few shortcuts ("/set …" = "/config set …") and TUI-only verbs (help, docs,
// log, edit, new, open, quit). Tab completes commands, config keys, allowed
// values, package names and docs topics; ↑↓ pick a suggestion or walk the
// history. A leading "!" runs the command in the terminal instead of the log.

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/docs"
	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/shellx"
)

type suggestion struct {
	text string // replaces the token being completed
	desc string
}

type cmdSpec struct {
	name, args, desc string
	tui              bool // handled inside the TUI
}

var commandSpecs = []cmdSpec{
	{"build", "[--test] [--fs|--iso]", "build the ISO (streams into the log)", false},
	{"test", "[--uefi] [--timeout N]", "boot the newest ISO in QEMU", false},
	{"validate", "", "run the validator", false},
	{"profile", "", "assemble profile/ without building", false},
	{"clean", "[--dist]", "remove build scratch (--dist: also out/)", false},
	{"set", "<key> <value>", "set a config value (= config set)", false},
	{"add", "<key> <value…>", "append to a list (= config add)", false},
	{"rm", "<key> <value…>", "remove from a list (= config rm)", false},
	{"unset", "<key>", "remove a key (= config unset)", false},
	{"get", "<key>", "print a value into the log", false},
	{"config", "<get|set|add|rm|unset|keys|show|path> …", "the full config command", false},
	{"info", "", "project summary", true},
	{"doctor", "", "host checks", true},
	{"edit", "[key]", "open the editor for a key (no key: the config file)", true},
	{"docs", "[topic]", "open the manual", true},
	{"help", "", "keys and commands", true},
	{"log", "", "show / hide the log pane", true},
	{"clear", "", "clear the log", true},
	{"reload", "", "re-read the config", true},
	{"new", "", "create a new project", true},
	{"open", "<dir|config>", "switch project", true},
	{"make", "<target> [VAR=…]", "run a toolkit make target", false},
	{"squash", "<dir> [out.sfs]", "pack a directory into squashfs", false},
	{"unsquash", "<img> [dest]", "unpack a squashfs", false},
	{"fold", "<img> [subpath]", "lift files from a squashfs into overlay/", false},
	{"quit", "", "leave szmelc-iso", true},
}

var shortcutVerbs = map[string]bool{"set": true, "add": true, "rm": true, "unset": true, "get": true}

func (m Model) onCmdKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		if len(m.sugg) > 0 && m.suggIdx >= 0 {
			m.sugg, m.suggIdx = nil, -1
			return m, nil
		}
		m.cmd.Blur()
		m.cmd.SetValue("")
		m.sugg = nil
		m.focus = focusMenu
		return m, nil
	case "tab":
		m.acceptSuggestion()
		return m, nil
	case "up":
		if len(m.sugg) > 0 {
			if m.suggIdx > 0 {
				m.suggIdx--
			}
			return m, nil
		}
		return m.historyStep(1), nil
	case "down":
		if len(m.sugg) > 0 {
			if m.suggIdx < len(m.sugg)-1 {
				m.suggIdx++
			}
			return m, nil
		}
		return m.historyStep(-1), nil
	case "enter":
		if len(m.sugg) > 0 && m.suggIdx > 0 {
			m.acceptSuggestion()
			return m, nil
		}
		line := strings.TrimSpace(m.cmd.Value())
		m.cmd.SetValue("")
		m.sugg = nil
		m.cmd.Blur()
		m.focus = focusMenu
		if line == "" || line == "/" || line == ":" {
			return m, nil
		}
		m.history = append(m.history, line)
		m.histIdx = -1
		return m.execLine(line)
	}
	var c tea.Cmd
	m.cmd, c = m.cmd.Update(k)
	m.refreshSuggestions()
	return m, c
}

func (m Model) historyStep(d int) Model {
	if len(m.history) == 0 {
		return m
	}
	if m.histIdx < 0 {
		m.histIdx = len(m.history)
	}
	m.histIdx -= d
	if m.histIdx < 0 {
		m.histIdx = 0
	}
	if m.histIdx >= len(m.history) {
		m.histIdx = -1
		m.cmd.SetValue("/")
	} else {
		m.cmd.SetValue(m.history[m.histIdx])
	}
	m.cmd.CursorEnd()
	return m
}

// execLine runs one command-bar line.
func (m Model) execLine(line string) (tea.Model, tea.Cmd) {
	line = strings.TrimLeft(line, "/:")
	fg := false
	if strings.HasPrefix(line, "!") {
		fg, line = true, strings.TrimPrefix(line, "!")
	}
	args := shellx.SplitArgs(line)
	if len(args) == 0 {
		return m, nil
	}
	verb := args[0]
	if a, ok := m.set.Aliases[verb]; ok && !isKnownVerb(verb) {
		args = append(shellx.SplitArgs(a), args[1:]...)
		verb = args[0]
	}
	switch verb {
	case "q", "quit", "exit":
		if m.job != nil {
			m.setStatus(false, "a job is running — ctrl+c to cancel it first")
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	case "help", "?", "keys":
		m.openModal(newHelp(&m))
		return m, nil
	case "docs", "doc", "man", "guide":
		t := ""
		if len(args) > 1 {
			t = args[1]
		}
		m.openModal(newDocs(&m, t))
		return m, nil
	case "log":
		m.showLog = !m.showLog
		return m, nil
	case "clear":
		m.log, m.logOff = nil, 0
		return m, nil
	case "reload":
		m.reload()
		m.setStatus(true, "reloaded")
		return m, nil
	case "new", "init":
		m.openModal(newWizard(&m))
		return m, nil
	case "open":
		md := newOpenProject(&m)
		if len(args) > 1 {
			md.input.SetValue(args[1])
		}
		m.openModal(md)
		return m, nil
	case "info", "status", "i":
		if m.env.Config == "" {
			break
		}
		m.openModal(newInfo(&m))
		return m, nil
	case "doctor", "dr":
		return m, m.openDoctor()
	case "edit":
		if len(args) > 1 {
			return m, m.editKey(args[1])
		}
		return m, m.editFile(m.firstSource(), 0, "config")
	case "tui", "ui":
		m.setStatus(true, "you are already in the TUI")
		return m, nil
	}
	if shortcutVerbs[verb] {
		args = append([]string{"config"}, args...)
	}
	// Config edits run in-process through the same engine.Edit the CLI uses:
	// instant, and the menu updates immediately.
	if len(args) >= 3 && args[0] == "config" && (args[1] == "set" || args[1] == "add" || args[1] == "rm" || args[1] == "unset") && !fg {
		if m.env.Config == "" {
			m.setStatus(false, "no project open")
			return m, nil
		}
		op, key := args[1], args[2]
		m.logf('c', "$ szmelc-iso %s", strings.Join(args, " "))
		switch op {
		case "set":
			_ = m.apply(op, key, strings.Join(args[3:], " "))
		case "unset":
			_ = m.apply(op, key, "")
		default:
			if len(args) < 4 {
				m.setStatus(false, "usage: %s %s <value…>", op, key)
				return m, nil
			}
			for _, v := range args[3:] {
				if m.apply(op, key, v) != nil {
					break
				}
			}
		}
		return m, nil
	}
	if m.env.Config == "" && verb != "doctor" && verb != "docs" && verb != "config" {
		m.setStatus(false, "no project open — /new or /open first")
		return m, nil
	}
	if fg {
		return m, m.runForeground(verb, args...)
	}
	return m, m.startJob(strings.Join(args, " "), args...)
}

func isKnownVerb(v string) bool {
	for _, c := range commandSpecs {
		if c.name == v {
			return true
		}
	}
	return false
}

// --- completion -------------------------------------------------------------

// refreshSuggestions recomputes the popup from the current input.
func (m *Model) refreshSuggestions() {
	m.sugg, m.suggIdx = m.complete(m.cmd.Value()), 0
	if len(m.sugg) == 0 {
		m.suggIdx = -1
	}
}

func (m *Model) acceptSuggestion() {
	if len(m.sugg) == 0 || m.suggIdx < 0 {
		return
	}
	s := m.sugg[m.suggIdx]
	v := m.cmd.Value()
	i := strings.LastIndexAny(v, " /:")
	prefix := v[:i+1]
	m.cmd.SetValue(prefix + s.text + " ")
	m.cmd.CursorEnd()
	m.refreshSuggestions()
}

const maxSugg = 8

func (m *Model) complete(v string) []suggestion {
	if !strings.HasPrefix(v, "/") && !strings.HasPrefix(v, ":") {
		return nil
	}
	body := strings.TrimLeft(v, "/:!")
	toks := shellx.SplitArgs(body)
	trailing := strings.HasSuffix(body, " ")
	cur := ""
	if !trailing && len(toks) > 0 {
		cur, toks = toks[len(toks)-1], toks[:len(toks)-1]
	}
	var cands []suggestion
	switch {
	case len(toks) == 0:
		for _, c := range commandSpecs {
			cands = append(cands, suggestion{c.name, strings.TrimSpace(c.args + "  " + c.desc)})
		}
		for _, a := range m.set.AliasNames() {
			cands = append(cands, suggestion{a, "alias → " + m.set.Aliases[a]})
		}
	default:
		verb := toks[0]
		rest := toks[1:]
		if verb == "config" && len(rest) > 0 {
			verb, rest = rest[0], rest[1:]
		} else if verb == "config" {
			for _, s := range []string{"get", "set", "add", "rm", "unset", "keys", "show", "path", "merge", "split"} {
				cands = append(cands, suggestion{s, ""})
			}
			break
		}
		switch verb {
		case "set", "add", "rm", "unset", "get", "edit", "keys":
			if len(rest) == 0 {
				for _, k := range engine.Keys() {
					if !strings.Contains(k.Key, "[]") {
						cands = append(cands, suggestion{k.Key, k.Title})
					}
				}
			} else {
				cands = m.valueCands(verb, rest[0], cur)
			}
		case "docs", "doc", "man":
			if len(rest) == 0 {
				for _, t := range docs.Topics() {
					cands = append(cands, suggestion{t.ID, t.Title})
				}
			}
		case "make":
			if len(rest) == 0 {
				if acts, err := parseActions(m.env.Share + "/Makefile"); err == nil {
					for _, a := range acts {
						cands = append(cands, suggestion{a.Name, a.Desc})
					}
				}
			}
		case "build":
			cands = []suggestion{{"--test", "boot it afterwards"}, {"--fs", "rootfs only"}, {"--iso", "repack only"}, {"--uefi", "with --test: UEFI"}}
		case "test":
			cands = []suggestion{{"--uefi", "UEFI firmware"}, {"--timeout", "seconds"}, {"--iso", "a specific ISO"}}
		case "clean":
			cands = []suggestion{{"--dist", "also out/ and caches"}}
		}
	}
	return filterCands(cands, cur)
}

func (m *Model) valueCands(verb, key, cur string) []suggestion {
	ki, ok := engine.Lookup(key)
	if !ok {
		return nil
	}
	var out []suggestion
	switch {
	case verb == "rm" || verb == "unset":
		if v, ok := m.value(key); ok {
			for _, s := range strList(v) {
				out = append(out, suggestion{s, "current"})
			}
		}
		if key == "pacman.repos" {
			for _, r := range m.repos() {
				out = append(out, suggestion{r.Name, r.Server})
			}
		}
		if key == "files" {
			for _, f := range m.files() {
				out = append(out, suggestion{f.Src, f.Dst})
			}
		}
	case len(ki.Choices) > 0:
		for _, c := range ki.Choices {
			out = append(out, suggestion{c, ""})
		}
	case key == "pacman.packages" && len(cur) >= 2:
		var names []string
		for n := range engine.SyncNames() {
			if strings.HasPrefix(n, cur) {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			out = append(out, suggestion{n, "repo"})
			if len(out) >= 50 {
				break
			}
		}
	case key == "pacman.local_packages":
		for _, n := range m.pkgbuildDirs() {
			out = append(out, suggestion{n, "pkgbuilds/" + n})
		}
	case key == "files" && verb == "add":
		for _, f := range m.unmappedOverlay() {
			out = append(out, suggestion{f, "unmapped overlay file"})
		}
	}
	return out
}

func filterCands(cands []suggestion, cur string) []suggestion {
	var pre, sub []suggestion
	lc := strings.ToLower(cur)
	for _, c := range cands {
		l := strings.ToLower(c.text)
		switch {
		case strings.HasPrefix(l, lc):
			pre = append(pre, c)
		case lc != "" && strings.Contains(l, lc):
			sub = append(sub, c)
		}
	}
	out := append(pre, sub...)
	if len(out) == 1 && out[0].text == cur {
		return nil // already complete
	}
	if len(out) > maxSugg {
		out = out[:maxSugg]
	}
	return out
}

func splitArgs(s string) []string { return shellx.SplitArgs(s) }

func editorLineArgs(editor, path string, line int) []string {
	return shellx.EditorLineArgs(editor, path, line)
}
