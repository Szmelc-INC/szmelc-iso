package tui

// The installer-style menu: what is on it, what each row shows on the right,
// and what Enter does.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/internal/engine"
)

type itemKind int

const (
	itemHeader itemKind = iota
	itemConfig
	itemAction
	itemFn
)

type menuItem struct {
	kind    itemKind
	label   string
	key     string   // itemConfig: dotted config key
	args    []string // itemAction: szmelc-iso CLI arguments
	desc    string   // itemAction / itemFn: preview text
	confirm string   // itemAction: ask first (destructive)
	fn      func(*Model) tea.Cmd
}

func header(s string) menuItem { return menuItem{kind: itemHeader, label: s} }
func cfgItem(label, key string) menuItem {
	return menuItem{kind: itemConfig, label: label, key: key}
}
func action(label, desc string, args ...string) menuItem {
	return menuItem{kind: itemAction, label: label, desc: desc, args: args}
}
func fnItem(label, desc string, fn func(*Model) tea.Cmd) menuItem {
	return menuItem{kind: itemFn, label: label, desc: desc, fn: fn}
}

func mainItems() []menuItem {
	clean := action("Clean", "Remove build scratch: work/ and profile/ (built ISOs in out/ are kept).", "clean")
	clean.confirm = "Remove work/ and profile/?"
	dist := action("Clean everything", "Remove work/, profile/, out/ (your built ISOs!) and the local package cache.", "clean", "--dist")
	dist.confirm = "Remove work/, profile/, out/ and .build-cache/ — including every built ISO?"
	return []menuItem{
		header("Identity"),
		cfgItem("Name", "os.name"),
		cfgItem("ISO label", "os.label"),
		cfgItem("Edition", "os.edition"),
		cfgItem("Architecture", "os.arch"),
		cfgItem("Boot modes", "os.bootmodes"),
		header("Software"),
		cfgItem("Packages", "pacman.packages"),
		cfgItem("Local packages", "pacman.local_packages"),
		cfgItem("Repositories", "pacman.repos"),
		header("Files & hooks"),
		cfgItem("Overlay files", "files"),
		cfgItem("Hook: customize rootfs", "hooks.customize_airootfs"),
		cfgItem("Hook: on build", "hooks.on_build"),
		cfgItem("Hook: first boot", "hooks.on_first_boot"),
		header("Build"),
		action("Validate", "Run every static check. Red findings block the build; yellow ones are worth a look.", "validate"),
		action("Build ISO", "validate → assemble the archiso profile → build local packages → on_build hook → mkarchiso (rootless). Output streams into the log; on failure you get a diagnosis and a recovery menu.", "build"),
		action("Build & test", "Build, then boot the ISO headless in QEMU and wait for a login prompt.", "build", "--test"),
		action("Test in QEMU (BIOS)", "Boot the newest ISO in out/ with legacy BIOS firmware; passes when a login prompt appears on the serial console.", "test"),
		action("Test in QEMU (UEFI)", "Boot the newest ISO with OVMF (UEFI) firmware. Needs edk2-ovmf.", "test", "--uefi"),
		action("Assemble profile", "Generate profile/ (what mkarchiso receives) without building — handy to inspect or debug.", "profile"),
		clean, dist,
		header("Project"),
		fnItem("Project info", "Identity, counts, paths, built ISOs.", func(m *Model) tea.Cmd { m.openModal(newInfo(m)); return nil }),
		fnItem("Doctor (host checks)", "Check tools, the rootless sandbox, firmware and disk space — with the fix for each problem.", func(m *Model) tea.Cmd { return m.openDoctor() }),
		fnItem("Open config in editor", "Open the config file in your editor (settings: editor, else $VISUAL/$EDITOR, else nano).", func(m *Model) tea.Cmd { return m.editFile(m.firstSource(), 0, "config") }),
		fnItem("Open another project…", "Switch to another project directory or config file.", func(m *Model) tea.Cmd { m.openModal(newOpenProject(m)); return nil }),
		fnItem("New project…", "Create a new project from a template (base, minimal, desktop), then switch to it.", func(m *Model) tea.Cmd { m.openModal(newWizard(m)); return nil }),
		header("Help"),
		fnItem("Docs & guides", "The full manual: quickstart, config reference, recipes, troubleshooting. Also F1.", func(m *Model) tea.Cmd { m.openModal(newDocs(m, "")); return nil }),
		fnItem("Keys & commands", "Every keybinding and command-bar command. Also ?.", func(m *Model) tea.Cmd { m.openModal(newHelp(m)); return nil }),
		fnItem("Quit", "Leave szmelc-iso. Also q.", func(m *Model) tea.Cmd { m.quitting = true; return tea.Quit }),
	}
}

func welcomeItems() []menuItem {
	return []menuItem{
		header("Get started"),
		fnItem("New project…", "Create a project from a template: you pick a directory, a name and a starter; szmelc-iso writes szmelc.toml, overlay/, pkgbuilds/ and hooks/, then opens it here.", func(m *Model) tea.Cmd { m.openModal(newWizard(m)); return nil }),
		fnItem("Open a project…", "Point szmelc-iso at an existing project directory or a szmelc.toml / config.d/.", func(m *Model) tea.Cmd { m.openModal(newOpenProject(m)); return nil }),
		header("Learn"),
		fnItem("Quickstart", "From nothing to a booting ISO in five commands.", func(m *Model) tea.Cmd { m.openModal(newDocs(m, "quickstart")); return nil }),
		fnItem("Docs & guides", "The full manual. Also F1.", func(m *Model) tea.Cmd { m.openModal(newDocs(m, "")); return nil }),
		fnItem("Doctor (host checks)", "Is this machine ready to build ISOs? Tools, rootless sandbox, firmware, disk.", func(m *Model) tea.Cmd { return m.openDoctor() }),
		fnItem("Keys & commands", "Keybindings and command-bar commands. Also ?.", func(m *Model) tea.Cmd { m.openModal(newHelp(m)); return nil }),
		fnItem("Quit", "Leave szmelc-iso.", func(m *Model) tea.Cmd { m.quitting = true; return tea.Quit }),
	}
}

// --- values -----------------------------------------------------------------

func (m *Model) value(key string) (any, bool) {
	if m.cfg == nil {
		return nil, false
	}
	v, ok, _ := engineGet(m.cfg, key)
	return v, ok
}

func engineGet(cfg map[string]any, key string) (any, bool, error) {
	cur := any(cfg)
	for _, p := range strings.Split(key, ".") {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, false, nil
		}
		cur, ok = mm[p]
		if !ok {
			return nil, false, nil
		}
	}
	return cur, true, nil
}

func strList(v any) []string {
	var out []string
	if a, ok := v.([]any); ok {
		for _, e := range a {
			out = append(out, fmt.Sprint(e))
		}
	}
	return out
}

type fileEntry struct{ Src, Dst, Mode string }

func (m *Model) files() []fileEntry {
	v, _ := m.value("files")
	var out []fileEntry
	if a, ok := v.([]any); ok {
		for _, e := range a {
			if t, ok := e.(map[string]any); ok {
				out = append(out, fileEntry{fmt.Sprint(t["src"]), fmt.Sprint(t["dst"]), fmt.Sprint(t["mode"])})
			}
		}
	}
	return out
}

func (m *Model) repos() []engine.Repo {
	v, _ := m.value("pacman.repos")
	var out []engine.Repo
	if a, ok := v.([]any); ok {
		for _, e := range a {
			if t, ok := e.(map[string]any); ok {
				out = append(out, engine.Repo{Name: fmt.Sprint(t["name"]), Server: fmt.Sprint(t["server"])})
			}
		}
	}
	return out
}

// summary is the one-line value shown right of a menu label.
func (m *Model) summary(it menuItem) string {
	switch it.kind {
	case itemAction:
		return "szmelc-iso " + strings.Join(it.args, " ")
	case itemFn, itemHeader:
		return ""
	}
	v, ok := m.value(it.key)
	if !ok {
		if ki, _ := engine.Lookup(it.key); ki.Required {
			return "required — not set"
		}
		return "—"
	}
	switch it.key {
	case "pacman.packages":
		return plural(len(strList(v)), "package")
	case "pacman.local_packages":
		l := strList(v)
		if len(l) == 0 {
			return "none"
		}
		return strings.Join(l, ", ")
	case "pacman.repos":
		rs := m.repos()
		if len(rs) == 0 {
			return "none"
		}
		var n []string
		for _, r := range rs {
			n = append(n, r.Name)
		}
		return strings.Join(n, ", ")
	case "files":
		return plural(len(m.files()), "mapping")
	case "os.bootmodes":
		return strings.Join(strList(v), ", ")
	}
	if strings.HasPrefix(it.key, "hooks.") {
		s := fmt.Sprint(v)
		if engine.LooksLikePath(s) {
			return "file " + s
		}
		return fmt.Sprintf("inline, %s", plural(strings.Count(strings.TrimRight(s, "\n"), "\n")+1, "line"))
	}
	return fmt.Sprint(v)
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// --- activation -------------------------------------------------------------

func (m Model) activate() (tea.Model, tea.Cmd) {
	if len(m.items) == 0 {
		return m, nil
	}
	it := m.items[m.cursor]
	switch it.kind {
	case itemFn:
		c := it.fn(&m)
		return m, c
	case itemAction:
		if it.confirm != "" && m.set.ConfirmOn() {
			args := it.args
			label := it.label
			m.openModal(newConfirm(it.label, it.confirm, func(mm *Model) tea.Cmd { return mm.startJob(label, args...) }))
			return m, nil
		}
		return m.startCLI(it.label, it.args...)
	case itemConfig:
		c := m.editKey(it.key)
		return m, c
	}
	return m, nil
}

// editKey opens the editor that fits the key's kind.
func (m *Model) editKey(key string) tea.Cmd {
	if m.env.Config == "" {
		return nil
	}
	ki, ok := engine.Lookup(key)
	if !ok {
		m.setStatus(false, "no editor for %s", key)
		return nil
	}
	switch ki.Kind {
	case engine.KindString:
		m.openModal(newTextEditor(m, ki))
	case engine.KindEnum:
		m.openModal(newSelectEditor(m, ki))
	case engine.KindMulti:
		m.openModal(newMultiEditor(m, ki))
	case engine.KindList:
		m.openModal(newListEditor(m, ki))
	case engine.KindRepos:
		m.openModal(newReposEditor(m, ki))
	case engine.KindFiles:
		m.openModal(newFilesEditor(m, ki))
	case engine.KindText:
		return m.editHook(key)
	}
	return nil
}

func (m Model) startCLI(title string, args ...string) (tea.Model, tea.Cmd) {
	if m.env.Config == "" {
		m.setStatus(false, "no project open — create or open one first")
		return m, nil
	}
	c := m.startJob(title, args...)
	return m, c
}

// apply runs one engine edit and reports it; returns the error for editors
// that want to show it inline.
func (m *Model) apply(op, key, val string) error {
	msg, err := engine.Edit(m.env.Config, op, key, val)
	if err != nil {
		m.setStatus(false, "%v", err)
		return err
	}
	m.logf('o', "✓ %s", msg)
	m.reload()
	m.setStatus(true, "%s", msg)
	return nil
}

func (m Model) resetItem() (tea.Model, tea.Cmd) {
	it := m.items[m.cursor]
	if it.kind != itemConfig {
		return m, nil
	}
	if _, ok := m.value(it.key); !ok {
		m.setStatus(false, "%s is not set", it.key)
		return m, nil
	}
	key := it.key
	m.openModal(newConfirm("Remove "+key+"?", "Delete "+key+" from the config (every file that sets it). Comments elsewhere are kept.",
		func(mm *Model) tea.Cmd { _ = mm.apply("unset", key, ""); return nil }))
	return m, nil
}

// --- external editor --------------------------------------------------------

type execDoneMsg struct {
	what string
	err  error
}

type editorDoneMsg struct {
	key, tmp, before string
	err              error
}

func (m *Model) editorCmd(path string, line int) *exec.Cmd {
	parts := splitArgs(m.set.EditorCmd())
	if len(parts) == 0 {
		parts = []string{"nano"}
	}
	args := append(parts[1:], editorLineArgs(parts[0], path, line)...)
	return exec.Command(parts[0], args...)
}

func (m *Model) editFile(path string, line int, what string) tea.Cmd {
	if path == "" {
		m.setStatus(false, "nothing to open")
		return nil
	}
	return tea.ExecProcess(m.editorCmd(path, line), func(err error) tea.Msg { return execDoneMsg{what, err} })
}

func (m *Model) firstSource() string {
	if m.out != nil && len(m.out.Sources) > 0 {
		return m.out.Sources[len(m.out.Sources)-1]
	}
	return m.env.Config
}

// location returns the file and line that set key.
func (m *Model) location(key string) (string, int) {
	if m.out == nil {
		return "", 0
	}
	for _, it := range m.out.Items {
		if it.ID == key {
			return it.File, it.Line
		}
	}
	// sections: the first item under it
	for _, it := range m.out.Items {
		if strings.HasPrefix(it.ID, key+".") || strings.HasPrefix(it.ID, key+"[") {
			return it.File, it.Line
		}
	}
	return "", 0
}

func (m Model) openInEditor() (tea.Model, tea.Cmd) {
	it := m.items[m.cursor]
	if it.kind != itemConfig {
		c := m.editFile(m.firstSource(), 0, "config")
		return m, c
	}
	f, l := m.location(it.key)
	if f == "" {
		f, l = m.firstSource(), 0
		m.setStatus(false, "%s is not set yet — opening the config (or press enter to add it)", it.key)
	}
	c := m.editFile(f, l, it.key)
	return m, c
}

// editHook edits a hook: a file hook opens the script itself, an inline one
// round-trips through a temp file and is written back with engine.Edit.
func (m *Model) editHook(key string) tea.Cmd {
	v, ok := m.value(key)
	s := ""
	if ok {
		s = fmt.Sprint(v)
	}
	if ok && engine.LooksLikePath(s) {
		p := s
		if !filepath.IsAbs(p) {
			p = filepath.Join(m.env.Project, s)
		}
		if _, err := os.Stat(p); err != nil {
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, []byte("#!/usr/bin/env bash\nset -euo pipefail\n\n"), 0o755)
		}
		return m.editFile(p, 0, key)
	}
	f, err := os.CreateTemp("", "szmelc-hook-*.sh")
	if err != nil {
		m.setStatus(false, "%v", err)
		return nil
	}
	body := s
	if body == "" {
		ki, _ := engine.Lookup(key)
		body = "# " + ki.Title + "\n# " + strings.ReplaceAll(wrapText(ki.Help, 74), "\n", "\n# ") + "\n# Save and quit to store it in the config; leave only comments to cancel.\n\n"
	}
	f.WriteString(body)
	f.Close()
	tmp := f.Name()
	return tea.ExecProcess(m.editorCmd(tmp, 0), func(err error) tea.Msg {
		return editorDoneMsg{key: key, tmp: tmp, before: body, err: err}
	})
}

func (m Model) onEditorDone(msg editorDoneMsg) (tea.Model, tea.Cmd) {
	defer os.Remove(msg.tmp)
	if msg.err != nil {
		m.setStatus(false, "editor: %v", msg.err)
		return m, nil
	}
	b, err := os.ReadFile(msg.tmp)
	if err != nil {
		m.setStatus(false, "%v", err)
		return m, nil
	}
	after := string(b)
	if after == msg.before || onlyComments(after) {
		m.setStatus(true, "%s unchanged", msg.key)
		return m, nil
	}
	_ = m.apply("set", msg.key, strings.TrimRight(after, "\n"))
	return m, nil
}

func onlyComments(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "#") {
			return false
		}
	}
	return true
}

func (m Model) onExecDone(msg execDoneMsg) (tea.Model, tea.Cmd) {
	m.reload()
	if msg.err != nil {
		m.setStatus(false, "%s: %v", msg.what, msg.err)
	} else {
		m.setStatus(true, "back from the editor (%s) — reloaded", msg.what)
	}
	return m, nil
}

// --- overlay suggestions ----------------------------------------------------

// unmappedOverlay lists files under overlay/ that no [[files]] entry maps.
func (m *Model) unmappedOverlay() []string {
	root := filepath.Join(m.env.Project, "overlay")
	mapped := map[string]bool{}
	for _, f := range m.files() {
		mapped[f.Src] = true
	}
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".keep" {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if !mapped[rel] {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// pkgbuildDirs lists pkgbuilds/<name>/ directories with a PKGBUILD.
func (m *Model) pkgbuildDirs() []string {
	ms, _ := filepath.Glob(filepath.Join(m.env.Project, "pkgbuilds", "*", "PKGBUILD"))
	var out []string
	for _, p := range ms {
		out = append(out, filepath.Base(filepath.Dir(p)))
	}
	sort.Strings(out)
	return out
}

func wrapText(s string, w int) string {
	var out, line []string
	n := 0
	for _, word := range strings.Fields(s) {
		if n+len(word)+1 > w && n > 0 {
			out = append(out, strings.Join(line, " "))
			line, n = nil, 0
		}
		line = append(line, word)
		n += len(word) + 1
	}
	if len(line) > 0 {
		out = append(out, strings.Join(line, " "))
	}
	return strings.Join(out, "\n")
}
