package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/docs"
	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/shellx"
)

// row is one line of a page's list.
type row struct {
	header bool
	label  string
	value  string
	key    string                 // config key, for settings and entries
	detail string                 // text for the right-hand pane
	level  string                 // "", "yellow", "red", "ok"
	run    func(m *Model) tea.Cmd // enter; nil = edit key
	remove []edit                 // d
}

func head(s string) row { return row{header: true, label: s} }

// setting builds the row of a registry key from the merged config.
func (m *Model) setting(key string) row {
	ki, _ := engine.Lookup(key)
	r := row{label: ki.Title, key: key, level: m.level(key)}
	v, ok, _ := engine.Get(m.env.Config, key)
	if !ok {
		r.value = "–"
		if d := m.defaultOf(key); d != "" {
			r.value = "– (" + d + ")"
		}
		return r
	}
	switch t := v.(type) {
	case []any:
		var xs []string
		for _, e := range t {
			xs = append(xs, fmt.Sprint(e))
		}
		r.value = strings.Join(xs, ", ")
		if len(xs) > 3 {
			r.value = fmt.Sprintf("%d: %s", len(xs), r.value)
		}
	default:
		r.value = strings.ReplaceAll(fmt.Sprint(t), "\n", " ⏎ ")
	}
	r.remove = []edit{{"unset", key, ""}}
	return r
}

func (m *Model) defaultOf(key string) string {
	c := m.conf
	c.Defaults()
	switch key {
	case "build.distro":
		return c.Build.Distro
	case "build.release":
		if d, err := distro.Get(c.Build.Distro, c.Distros); err == nil {
			return d.Release
		}
	case "build.outputs":
		return strings.Join(c.Build.Outputs, ", ")
	case "build.builder", "build.executor":
		return "auto"
	case "build.compression":
		return c.Build.Compression
	case "build.disk_size":
		return c.Build.DiskSize
	case "os.version":
		return "today's date"
	case "os.bootmodes":
		return "BIOS and UEFI"
	case "live.autologin", "live.installer":
		return "false"
	}
	return ""
}

func (m *Model) level(key string) string {
	l := ""
	for _, f := range m.findings {
		if f.Key == key || strings.HasPrefix(f.Key, key+".") || strings.HasPrefix(f.Key, key+"[") {
			if f.Level == "red" {
				return "red"
			}
			l = "yellow"
		}
	}
	return l
}

func (m *Model) settings(keys ...string) []row {
	var out []row
	for _, k := range keys {
		out = append(out, m.setting(k))
	}
	return out
}

// rows is the visible list of the current page.
func (m *Model) rows() []row {
	var rs []row
	switch {
	case !m.hasProject() && m.page != pgDocs:
		rs = m.welcomeRows()
	case m.page == pgDocs:
		rs = m.docRows()
	case m.loadErr != nil:
		rs = []row{head("The config cannot be read"), {label: "Open it in the editor", value: "enter", level: "red", detail: m.loadErr.Error(),
			run: func(m *Model) tea.Cmd { return m.editor(m.firstFile(), 0, nil) }}}
	default:
		switch m.page {
		case pgOverview:
			rs = m.overviewRows()
		case pgSystem:
			rs = m.systemRows()
		case pgSoftware:
			rs = m.softwareRows()
		case pgFiles:
			rs = m.fileRows()
		case pgLayers:
			rs = m.layerRows()
		case pgBuild:
			rs = m.buildRows()
		}
	}
	if m.filter == "" {
		return rs
	}
	var out []row
	f := strings.ToLower(m.filter)
	for _, r := range rs {
		if !r.header && strings.Contains(strings.ToLower(r.label+" "+r.key+" "+r.value), f) {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) welcomeRows() []row {
	return []row{
		head("Welcome"),
		{label: "New project", value: "c", detail: "Pick a distribution, a name and the outputs; szmelc-iso writes a small, commented config you can build at once.\n\nWorks for Arch, NixOS, Alpine, Fedora, AlmaLinux, Rocky, CentOS Stream, Debian, Ubuntu, openSUSE, Void, and hybrids of them.",
			run: func(m *Model) tea.Cmd { m.push(newWizard(m)); return nil }},
		{label: "Open a project", value: "o", detail: "Open a directory that holds a szmelc.toml or config.d/.", run: func(m *Model) tea.Cmd { m.push(newOpen(m)); return nil }},
		{label: "Snapshot an installed system", detail: "Turn this machine (or a mounted root) into a bootable image.\n\nreset: shareable, without accounts or secrets.\nclone: a personal copy with everything.",
			run: func(m *Model) tea.Cmd { m.push(newSnapshot(m)); return nil }},
		{label: "Read the manual", value: "7", detail: "The whole manual is built in, see the Docs tab.", run: func(m *Model) tea.Cmd { m.goPage(pgDocs); return nil }},
		{label: "Quit", value: "q", run: func(m *Model) tea.Cmd { m.quit(); return nil }},
	}
}

func (m *Model) overviewRows() []row {
	var rs []row
	reds, yellows := engine.Counts(m.findings)
	if reds == 0 && m.planErr == nil {
		rs = append(rs, head("Status"), row{label: "Ready to build", level: "ok", value: "b", detail: m.summary(), run: (*Model).startBuild})
	}
	if reds+yellows > 0 || m.planErr != nil {
		title := "Warnings"
		if reds > 0 || m.planErr != nil {
			title = "Problems"
		}
		rs = append(rs, head(title))
		if m.planErr != nil {
			rs = append(rs, row{label: m.planErr.Error(), level: "red", detail: m.planErr.Error(), run: func(m *Model) tea.Cmd { m.goPage(pgSystem); return nil }})
		}
		for _, lvl := range []string{"red", "yellow"} {
			for _, f := range m.findings {
				if f.Level != lvl {
					continue
				}
				f := f
				rs = append(rs, row{label: f.Msg, level: f.Level, detail: f.Msg + "\n\nkey: " + f.Key + "\n\nenter goes to the setting.",
					run: func(m *Model) tea.Cmd { return m.gotoKey(f.Key) }})
			}
		}
	}
	if m.plan != nil {
		if miss := m.plan.Missing(); len(miss) > 0 {
			var names, pkgs []string
			for _, t := range miss {
				names, pkgs = append(names, t.Name), append(pkgs, t.Pkg)
			}
			cmd := append([]string{"pkexec", "pacman", "-S", "--needed"}, pkgs...)
			r := row{label: "Missing host tools: " + strings.Join(names, ", "), level: "red", detail: "This build needs programs that are not installed:\n\n  " + strings.Join(names, "\n  ") + "\n\nenter runs:\n  " + strings.Join(cmd, " ")}
			r.run = func(m *Model) tea.Cmd { return m.exec("install", exec.Command(cmd[0], cmd[1:]...), nil) }
			rs = append(rs, r)
		}
	}
	rs = append(rs, head("Images"))
	if len(m.images) == 0 {
		rs = append(rs, row{label: "none yet", detail: "Finished images appear here. Press b to build.", run: (*Model).startBuild})
	}
	for _, p := range m.images {
		p := p
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		boots := strings.HasSuffix(p, ".iso") || strings.HasSuffix(p, ".img")
		d := p + "\n\n" + human(fi.Size()) + ", " + fi.ModTime().Format("2006-01-02 15:04")
		if boots {
			d += "\n\nenter: boot test (BIOS or UEFI) or open it in a window."
		}
		r := row{label: filepath.Base(p), value: human(fi.Size()), detail: d, run: func(m *Model) tea.Cmd { return nil }}
		if boots {
			r.run = func(m *Model) tea.Cmd { m.push(imageMenu(p)); return nil }
		}
		rs = append(rs, r)
	}
	rs = append(rs, head("Project"),
		row{label: "Open another project", value: "o", run: func(m *Model) tea.Cmd { m.push(newOpen(m)); return nil }, detail: m.env.Project},
		row{label: "New project", value: "c", run: func(m *Model) tea.Cmd { m.push(newWizard(m)); return nil }, detail: "Create another project next to this one."},
		row{label: "Snapshot an installed system", run: func(m *Model) tea.Cmd { m.push(newSnapshot(m)); return nil }, detail: "Turn this machine or a mounted root into a bootable image."},
		row{label: "Edit the config as text", value: "e", run: func(m *Model) tea.Cmd { return m.editor(m.firstFile(), 0, nil) }, detail: m.firstFile()},
		row{label: "Clean build scratch", run: func(m *Model) tea.Cmd {
			m.push(confirm("Remove work/?", "Images in out/ and downloaded packages stay.", func(m *Model) tea.Cmd { return m.startCLI("clean", "clean") }))
			return nil
		}, detail: "Removes work/. Images and the package cache are kept."})
	return rs
}

// summary describes the image in words.
func (m *Model) summary() string {
	c := m.conf
	c.Defaults()
	d, _ := distro.Get(c.Build.Distro, c.Distros)
	rel := c.Build.Release
	if rel == "" {
		rel = d.Release
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", c.OS.Name)
	line := func(k, v string) { fmt.Fprintf(&b, "%-10s %s\n", k, v) }
	line("base", d.Name+" "+rel)
	line("arch", c.OS.Arch)
	line("outputs", strings.Join(c.Build.Outputs, ", "))
	line("packages", fmt.Sprintf("%d named + the base set", len(c.AllPackages())))
	for _, l := range c.Layers {
		line("layer", l.Name+" ("+l.Distro+", "+l.Mode+")")
	}
	line("files", fmt.Sprint(len(c.Files)))
	if m.plan != nil {
		line("steps", fmt.Sprint(len(m.plan.Steps)))
	}
	b.WriteString("\n" + m.env.Project)
	return b.String()
}

func (m *Model) systemRows() []row {
	rs := append([]row{head("Identity")}, m.settings("os.name", "os.version", "os.edition", "os.label", "os.hostname")...)
	rs = append(rs, head("Base"))
	rs = append(rs, m.settings("build.distro", "build.release", "os.arch", "build.mirror")...)
	rs = append(rs, head("Image"))
	rs = append(rs, m.settings("build.outputs", "build.compression", "build.disk_size", "os.bootmodes", "build.builder", "build.executor")...)
	rs = append(rs, head("Live session"))
	return append(rs, m.settings("live.user", "live.autologin", "live.installer", "live.cmdline")...)
}

func (m *Model) softwareRows() []row {
	arch := m.conf.Build.Distro == "" || m.conf.Build.Distro == "arch"
	rs := []row{head("Packages")}
	if arch {
		rs = append(rs, m.settings("pacman.packages", "pacman.local_packages")...)
	}
	if !arch || len(m.conf.Software.Packages) > 0 {
		rs = append(rs, m.setting("software.packages"))
	}
	rs = append(rs, m.settings("software.exclude", "software.services")...)
	if m.conf.Build.Distro == "nixos" {
		return append(rs, m.setting("nix.modules"))
	}
	rs = append(rs, m.setting("software.flatpaks"))
	if d, err := distro.Get(m.conf.Build.Distro, m.conf.Distros); err == nil && d.Family == "apt" {
		rs = append(rs, m.setting("software.snaps"))
	}
	rs = append(rs, head("Repositories"))
	for _, sec := range []string{"pacman", "software"} {
		list := m.conf.Software.Repos
		if sec == "pacman" {
			list = m.conf.Pacman.Repos
		}
		key := sec + ".repos"
		for i, r := range list {
			r := r
			sig := r.Sig
			if sig == "" {
				sig = "required"
			}
			rs = append(rs, row{label: r.Name, value: r.Server, key: fmt.Sprintf("%s[%d]", key, i), level: m.level(fmt.Sprintf("%s[%d]", key, i)),
				detail: fmt.Sprintf("server      %s\nsuite       %s\ncomponents  %s\nkey         %s\nsignatures  %s", r.Server, dash(r.Suite), dash(strings.Join(r.Components, " ")), dash(r.Key), sig),
				run:    func(m *Model) tea.Cmd { m.push(newRepo(m, key, &r)); return nil }, remove: []edit{{"rm", key, r.Name}}})
		}
	}
	key := "software.repos"
	if arch {
		key = "pacman.repos"
	}
	return append(rs, row{label: "+ add a repository", value: "a", detail: "Name, server and signing key of an additional repository, in the distribution's own terms.",
		run: func(m *Model) tea.Cmd { m.push(newRepo(m, key, nil)); return nil }})
}

func dash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

var hookHelp = []struct{ name, when string }{
	{"customize_airootfs", "inside the new root, after packages and files"},
	{"on_build", "on this host, just before the image is packed"},
	{"on_first_boot", "once, in the booted system"},
}

func (m *Model) fileRows() []row {
	rs := []row{head("Files from overlay/")}
	for i, f := range m.conf.Files {
		i, f := i, f
		id := fmt.Sprintf("files[%d]", i)
		rs = append(rs, row{label: f.Src, value: "→ " + f.Dst, key: id, level: m.level(id),
			detail: fmt.Sprintf("from  overlay/%s\nto    %s\nmode  %s", f.Src, f.Dst, dash(f.Mode)),
			run:    func(m *Model) tea.Cmd { m.push(newFile(m, i, &f)); return nil }, remove: []edit{{"unset", id, ""}}})
	}
	rs = append(rs, row{label: "+ map a file or directory", value: "a", detail: "Files live in overlay/ of the project:\n" + m.env.Project + "/overlay",
		run: func(m *Model) tea.Cmd { m.push(newFile(m, -1, nil)); return nil }}, head("Hooks"))
	seen := map[string]bool{}
	hook := func(name, when string) {
		key := "hooks." + name
		r := m.setting(key)
		r.label, r.detail = name, "Runs "+when+".\n\n"+dash(m.conf.Hooks[name])+"\n\nenter opens it in your editor."
		r.run = func(m *Model) tea.Cmd { return m.editHook(name) }
		rs = append(rs, r)
		seen[name] = true
	}
	for _, h := range hookHelp {
		hook(h.name, h.when)
	}
	var other []string
	for n := range m.conf.Hooks {
		if !seen[n] {
			other = append(other, n)
		}
	}
	sort.Strings(other)
	for _, n := range other {
		hook(n, "never: this is not a stage szmelc-iso knows")
	}
	return rs
}

func (m *Model) layerRows() []row {
	rs := []row{head("Base")}
	c := m.conf
	c.Defaults()
	d, _ := distro.Get(c.Build.Distro, c.Distros)
	rs = append(rs, row{label: d.Name, value: "the system you log in to", detail: "The base distribution is set on the System tab.", run: func(m *Model) tea.Cmd { return m.gotoKey("build.distro") }}, head("Grafted systems"))
	for i, l := range c.Layers {
		i, l := i, l
		id := fmt.Sprintf("layers[%d]", i)
		what := map[string]string{"kernel": "its kernel boots the image", "strata": "lives in /strata/" + l.Name, "merge": "files copied into the base"}[l.Mode]
		rs = append(rs, row{label: l.Name, value: l.Distro + ", " + what, key: id, level: m.level(id),
			detail: fmt.Sprintf("distro    %s %s\nmode      %s\npackages  %s\nexposes   %s\npaths     %s\nconflict  %s", l.Distro, l.Release, l.Mode, dash(strings.Join(l.Packages, " ")), dash(strings.Join(l.Expose, " ")), dash(strings.Join(l.Paths, " ")), l.Conflict),
			run:    func(m *Model) tea.Cmd { m.push(newLayer(m, i, &l)); return nil }, remove: []edit{{"unset", id, ""}}})
	}
	return append(rs, row{label: "+ graft another distribution", value: "a",
		detail: "Build a hybrid. A layer is a complete second system, installed by its own package manager:\n\nkernel  boot this distribution's kernel\nstrata  keep it whole in /strata/<name> and call chosen commands from the base\nmerge   copy chosen paths into the base",
		run:    func(m *Model) tea.Cmd { m.push(newLayer(m, -1, nil)); return nil }})
}

func (m *Model) docRows() []row {
	var rs []row
	group := ""
	for _, t := range docs.Topics() {
		if t.Group != group {
			group = t.Group
			rs = append(rs, head(group))
		}
		t := t
		rs = append(rs, row{label: t.Title, key: "doc:" + t.ID, run: func(m *Model) tea.Cmd { m.scroll(m.bodyH() - 4); return nil }})
	}
	return rs
}

// --- cursor -------------------------------------------------------------------

func (m *Model) clamp() {
	rs := m.rows()
	c := max(0, min(m.cur[m.page], len(rs)-1))
	for c < len(rs)-1 && rs[c].header {
		c++
	}
	for c > 0 && c < len(rs) && rs[c].header {
		c--
	}
	m.cur[m.page] = c
	h := max(1, m.listH()-2)
	if c < m.off[m.page]+1 {
		m.off[m.page] = max(0, c-1) // keep the section header visible
	}
	if c >= m.off[m.page]+h {
		m.off[m.page] = c - h + 1
	}
	m.off[m.page] = max(0, min(m.off[m.page], len(rs)-h))
}

func (m *Model) move(d int) {
	rs := m.rows()
	for i := m.cur[m.page] + d; i >= 0 && i < len(rs); i += d {
		if !rs[i].header {
			m.cur[m.page], m.detOff = i, 0
			break
		}
	}
	m.clamp()
}

func (m *Model) jump(i int) {
	m.cur[m.page], m.detOff = i, 0
	if m.page == pgBuild && i > 0 {
		m.logOff = 0
	}
	m.clamp()
}

func (m *Model) row() (row, bool) {
	rs := m.rows()
	i := m.cur[m.page]
	if i < 0 || i >= len(rs) || rs[i].header {
		return row{}, false
	}
	return rs[i], true
}

// --- actions on rows ------------------------------------------------------------

func (m *Model) activate() tea.Cmd {
	r, ok := m.row()
	if !ok {
		return nil
	}
	if r.run != nil {
		return r.run(m)
	}
	if r.key != "" {
		return m.editKey(r.key)
	}
	return nil
}

func (m *Model) editKey(key string) tea.Cmd {
	ki, ok := engine.Lookup(key)
	if !ok {
		return nil
	}
	switch ki.Kind {
	case engine.KindEnum, engine.KindBool:
		m.push(newSelect(m, ki, key))
	case engine.KindMulti:
		m.push(newMulti(m, ki, key))
	case engine.KindList:
		m.push(newList(m, ki, key))
	case engine.KindText:
		return m.editHook(strings.TrimPrefix(key, "hooks."))
	case engine.KindString:
		m.push(newText(m, ki, key))
	default:
		return m.openAtRow()
	}
	return nil
}

func (m *Model) removeRow() tea.Cmd {
	r, ok := m.row()
	if !ok || r.remove == nil {
		m.fail("nothing to remove here")
		return nil
	}
	if err := m.apply(r.remove...); err != nil {
		m.fail("%v", err)
	} else {
		m.toast += "  ·  u undoes"
	}
	return nil
}

func (m *Model) addHere() tea.Cmd {
	for i, r := range m.rows() {
		if strings.HasPrefix(r.label, "+ ") {
			m.cur[m.page] = i
			m.clamp()
			return r.run(m)
		}
	}
	return m.activate()
}

// gotoKey shows the row of a config key, on whatever page it lives.
func (m *Model) gotoKey(key string) tea.Cmd {
	best, bp, bi := 0, m.page, -1
	old := m.page
	for _, p := range []page{pgSystem, pgSoftware, pgFiles, pgLayers} {
		m.page, m.filter = p, ""
		for i, r := range m.rows() {
			if r.key != "" && len(r.key) > best && (r.key == key || strings.HasPrefix(key, r.key+".") || strings.HasPrefix(key, r.key+"[")) {
				best, bp, bi = len(r.key), p, i
			}
		}
	}
	m.page = old
	if bi < 0 {
		return m.editor(m.firstFile(), 0, nil)
	}
	m.page, m.cur[bp], m.detOff = bp, bi, 0
	m.clamp()
	return nil
}

func (m *Model) nextProblem(d int) {
	type at struct {
		p page
		i int
	}
	var all []at
	pos, old := -1, m.page
	for _, p := range []page{pgSystem, pgSoftware, pgFiles, pgLayers} {
		m.page = p
		for i, r := range m.rows() {
			if r.level == "red" || r.level == "yellow" {
				if p == old && i == m.cur[p] {
					pos = len(all)
				}
				all = append(all, at{p, i})
			}
		}
	}
	m.page = old
	if len(all) == 0 {
		m.say("no problems")
		return
	}
	if pos < 0 && d < 0 {
		pos = 0
	}
	x := all[((pos+d)%len(all)+len(all))%len(all)]
	m.page, m.cur[x.p], m.detOff = x.p, x.i, 0
	m.clamp()
}

// --- external programs ------------------------------------------------------------

func (m *Model) exec(what string, c *exec.Cmd, after func(*Model) error) tea.Cmd {
	return tea.ExecProcess(c, func(err error) tea.Msg { return execDone{what, err, after} })
}

func (m *Model) editor(path string, line int, after func(*Model) error) tea.Cmd {
	if path == "" {
		return nil
	}
	parts := shellx.SplitArgs(m.set.EditorCmd())
	if len(parts) == 0 {
		parts = []string{"nano"}
	}
	snap := map[string][]byte{}
	if m.hasProject() {
		snap = m.snapshot()
	}
	return m.exec("editor", exec.Command(parts[0], append(parts[1:], shellx.EditorLineArgs(parts[0], path, line)...)...), func(m *Model) error {
		for f, b := range snap {
			if n, err := os.ReadFile(f); err == nil && string(n) != string(b) {
				m.undo = append(m.undo, snap)
				break
			}
		}
		if after != nil {
			return after(m)
		}
		return nil
	})
}

func (m *Model) firstFile() string {
	if fi, err := os.Stat(m.env.Config); err == nil && fi.IsDir() {
		if fs, _ := filepath.Glob(filepath.Join(m.env.Config, "*.toml")); len(fs) > 0 {
			return fs[0]
		}
	}
	return m.env.Config
}

func (m *Model) openAtRow() tea.Cmd {
	r, _ := m.row()
	it := m.loc[r.key]
	if it.File == "" {
		it.File = m.firstFile()
	}
	return m.editor(it.File, it.Line, nil)
}

// editHook opens a hook: the script it names, or its inline body through a
// temporary file.
func (m *Model) editHook(name string) tea.Cmd {
	key, body := "hooks."+name, m.conf.Hooks[name]
	if engine.LooksLikePath(body) {
		p := body
		if !filepath.IsAbs(p) {
			p = filepath.Join(m.env.Project, p)
		}
		return m.editor(p, 0, nil)
	}
	f, err := os.CreateTemp("", "szmelc-"+name+"-*.sh")
	if err != nil {
		m.fail("%v", err)
		return nil
	}
	_, _ = f.WriteString(body)
	f.Close()
	return m.editor(f.Name(), 0, func(m *Model) error {
		defer os.Remove(f.Name())
		b, err := os.ReadFile(f.Name())
		if err != nil || string(b) == body {
			return err
		}
		if strings.TrimSpace(string(b)) == "" {
			if body == "" {
				return nil
			}
			return m.apply(edit{"unset", key, ""})
		}
		return m.apply(edit{"set", key, string(b)})
	})
}
