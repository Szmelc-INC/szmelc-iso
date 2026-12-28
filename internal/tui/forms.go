package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
	"github.com/Szmelc-INC/szmelc-iso/internal/scaffold"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// formField is a text input, or a choice when opts is set.
type formField struct {
	id, label, help string
	in              textinput.Model
	opts            []string
	oi              int
	show            func(f *form) bool // nil = always
}

func (f *formField) value() string {
	if f.opts != nil {
		return f.opts[f.oi]
	}
	return strings.TrimSpace(f.in.Value())
}

// form is a modal with several fields and one submit action.
type form struct {
	head   string
	fields []*formField
	i      int
	err    string
	submit func(m *Model, f *form) (tea.Cmd, error)
}

func (f *form) text(m *Model, id, label, val, placeholder, help string) *form {
	f.fields = append(f.fields, &formField{id: id, label: label, help: help, in: input(m, val, placeholder)})
	return f
}
func (f *form) choice(id, label, val, help string, opts ...string) *form {
	x := &formField{id: id, label: label, help: help, opts: opts}
	for i, o := range opts {
		if o == val {
			x.oi = i
		}
	}
	f.fields = append(f.fields, x)
	return f
}
func (f *form) when(cond func(f *form) bool) *form {
	f.fields[len(f.fields)-1].show = cond
	return f
}
func (f *form) get(id string) string {
	for _, x := range f.fields {
		if x.id == id {
			if x.show != nil && !x.show(f) {
				return ""
			}
			return x.value()
		}
	}
	return ""
}
func (f *form) visible(i int) bool { return f.fields[i].show == nil || f.fields[i].show(f) }
func (f *form) step(d int) {
	for n := 0; n < len(f.fields); n++ {
		f.i = (f.i + d + len(f.fields)) % len(f.fields)
		if f.visible(f.i) {
			return
		}
	}
}

func (f *form) title() string { return f.head }
func (f *form) hints() string {
	if f.fields[f.i].opts != nil {
		return "←→ change · ↑↓ field · enter save · esc cancel"
	}
	return "↑↓ field · enter save · esc cancel"
}
func (f *form) update(m *Model, k tea.KeyMsg) (bool, tea.Cmd) {
	x := f.fields[f.i]
	switch k.String() {
	case "esc":
		return true, nil
	case "up", "shift+tab":
		f.step(-1)
		return false, nil
	case "down", "tab":
		f.step(1)
		return false, nil
	case "enter":
		cmd, err := f.submit(m, f)
		if err != nil {
			f.err = err.Error()
			return false, nil
		}
		return true, cmd
	}
	f.err = ""
	if x.opts != nil {
		switch k.String() {
		case "left", "h":
			x.oi = (x.oi + len(x.opts) - 1) % len(x.opts)
		case "right", "l", " ":
			x.oi = (x.oi + 1) % len(x.opts)
		}
		return false, nil
	}
	var cmd tea.Cmd
	x.in, cmd = x.in.Update(k)
	return false, cmd
}
func (f *form) view(m *Model, w, h int) []string {
	lw := 0
	for _, x := range f.fields {
		lw = max(lw, len([]rune(x.label)))
	}
	var body []string
	at := 0
	for i, x := range f.fields {
		if !f.visible(i) {
			continue
		}
		st := m.st.Silver
		if i == f.i {
			st, at = m.st.Heading, len(body)
		}
		label := st.Render(fmt.Sprintf(" %-*s  ", lw, x.label))
		vw := w - lw - 3
		if x.opts != nil {
			v := " ‹ " + x.value() + " ›"
			if i == f.i {
				body = append(body, label+m.st.Selected.Render(fit(v, vw)))
			} else {
				body = append(body, label+m.st.SelectedDim.Render(fit(v, vw)))
			}
			continue
		}
		body = append(body, label+m.field(x.in, vw, i == f.i))
	}
	foot := []string{""}
	if f.err != "" {
		foot = append(foot, styled(m.st.Red, wrapLines("✗ "+f.err, w))...)
	}
	foot = append(foot, styled(m.st.Muted, wrapLines(f.fields[f.i].help, w))...)
	return append(window(body, at, max(3, h-len(foot))), foot...)
}

// join renders "k=v" words for the engine's one-line entry syntax.
func join(kv ...string) (string, error) {
	var out []string
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		if v == "" {
			continue
		}
		if strings.ContainsAny(v, " \t") {
			return "", fmt.Errorf("%s must not contain spaces", kv[i])
		}
		out = append(out, kv[i]+"="+v)
	}
	return strings.Join(out, " "), nil
}

func plus(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' }), "+")
}

func newRepo(m *Model, key string, old *spec.Repo) *form {
	r := spec.Repo{}
	f := &form{head: "Add a repository"}
	if old != nil {
		r, f.head = *old, "Repository "+old.Name
	}
	apt := m.conf.Build.Distro == "debian" || m.conf.Build.Distro == "ubuntu"
	isApt := func(*form) bool { return apt }
	f.text(m, "name", "name", r.Name, "myrepo", "Letters, digits, _ and -.")
	f.text(m, "server", "server", r.Server, "https://…", "Package URL. For pacman, $arch and $repo are expanded; elsewhere {arch} and {release}.")
	f.text(m, "suite", "suite", r.Suite, "the release", "APT suite, e.g. trixie.").when(isApt)
	f.text(m, "components", "components", strings.Join(r.Components, " "), "main", "APT components, separated by spaces.").when(isApt)
	f.text(m, "key", "signing key", r.Key, "keys/myrepo.asc", "Public key file, relative to the project. pacman uses the host's keyring instead.")
	sig := r.Sig
	if sig == "" {
		sig = "required"
	}
	f.choice("sig", "signatures", sig, "required is the safe choice. never accepts unsigned packages from anyone who controls the server.", spec.Sigs...)
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		if f.get("name") == "" || f.get("server") == "" {
			return nil, fmt.Errorf("name and server are needed")
		}
		s := f.get("sig")
		if s == "required" {
			s = ""
		}
		rest, err := join("suite", f.get("suite"), "components", plus(f.get("components")), "key", f.get("key"), "sig", s)
		if err != nil {
			return nil, err
		}
		es := []edit{{"add", key, strings.TrimSpace(f.get("name") + "=" + f.get("server") + " " + rest)}}
		if old != nil {
			es = append([]edit{{"rm", key, old.Name}}, es...)
		}
		return nil, m.apply(es...)
	}
	return f
}

func newFile(m *Model, i int, old *spec.File) *form {
	x := spec.File{Mode: "0644"}
	f := &form{head: "Map a file or directory"}
	if old != nil {
		x, f.head = *old, "Mapped file"
	}
	f.text(m, "src", "from overlay/", x.Src, "etc/motd", "A file or a whole directory below "+filepath.Join(m.env.Project, "overlay")+"."+unmapped(m))
	f.text(m, "dst", "to", x.Dst, "/etc/motd", "Absolute path in the image. Empty: the same path as in overlay/.")
	f.text(m, "mode", "mode", x.Mode, "0644", "Octal permissions of a file, e.g. 0755 for programs. Directories keep their own modes.")
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		if old == nil {
			v, err := join("src", f.get("src"), "dst", f.get("dst"), "mode", f.get("mode"))
			if err != nil {
				return nil, err
			}
			return nil, m.apply(edit{"add", "files", v})
		}
		dst := f.get("dst")
		if dst == "" {
			dst = "/" + strings.TrimPrefix(f.get("src"), "/")
		}
		id := fmt.Sprintf("files[%d].", i)
		es := []edit{{"set", id + "src", f.get("src")}, {"set", id + "dst", dst}}
		if f.get("mode") != "" {
			es = append(es, edit{"set", id + "mode", f.get("mode")})
		}
		return nil, m.apply(es...)
	}
	return f
}

// unmapped lists overlay files the config does not ship yet.
func unmapped(m *Model) string {
	root := filepath.Join(m.env.Project, "overlay")
	var out []string
	_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		for _, f := range m.conf.Files {
			if f.Src == rel || strings.HasPrefix(rel, strings.TrimSuffix(f.Src, "/")+"/") {
				return nil
			}
		}
		if len(out) < 5 {
			out = append(out, rel)
		}
		return nil
	})
	if len(out) == 0 {
		return ""
	}
	return " Not mapped yet: " + strings.Join(out, ", ") + "."
}

func newLayer(m *Model, i int, old *spec.Layer) *form {
	l := spec.Layer{Distro: "alpine", Mode: "strata", Conflict: "fail"}
	f := &form{head: "Graft another distribution"}
	if old != nil {
		l, f.head = *old, "Layer "+old.Name
	}
	var ids []string
	for _, o := range distroOptions(m) {
		if o.val != "nixos" {
			ids = append(ids, o.val)
		}
	}
	mode := func(want string) func(*form) bool { return func(f *form) bool { return f.get("mode") == want } }
	f.choice("distro", "distribution", l.Distro, "Installed by its own package manager into a root of its own.", ids...)
	f.text(m, "name", "name", l.Name, "defaults to the distribution", "Lower-case letters, digits and dashes.")
	f.choice("mode", "how", l.Mode, "strata: the whole system lives in /strata/<name>. kernel: the image boots this distribution's kernel. merge: chosen paths are copied into the base.", "strata", "kernel", "merge")
	f.text(m, "release", "release", l.Release, "the current one", "Release of that distribution.")
	f.text(m, "packages", "packages", strings.Join(l.Packages, " "), "", "Extra packages for this layer, separated by spaces.")
	f.text(m, "expose", "commands", strings.Join(l.Expose, " "), "apk", "Commands of this system that should be callable from the base.").when(mode("strata"))
	f.text(m, "paths", "paths", strings.Join(l.Paths, " "), "/usr/bin/tool", "Absolute paths to copy into the base.").when(mode("merge"))
	f.choice("conflict", "existing files", l.Conflict, "fail stops the build when both systems have a file; keep leaves the base's; replace takes the layer's.", "fail", "keep", "replace").when(mode("merge"))
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		name := f.get("name")
		if name == "" {
			name = f.get("distro")
		}
		if f.get("mode") == "merge" && f.get("paths") == "" {
			return nil, fmt.Errorf("merge needs at least one path")
		}
		if old == nil {
			v, err := join("distro", f.get("distro"), "mode", f.get("mode"), "release", f.get("release"), "packages", plus(f.get("packages")),
				"expose", plus(f.get("expose")), "paths", plus(f.get("paths")), "conflict", f.get("conflict"))
			if err != nil {
				return nil, err
			}
			return nil, m.apply(edit{"add", "layers", name + " " + v})
		}
		id := fmt.Sprintf("layers[%d].", i)
		var es []edit
		put := func(k, was, now string) {
			switch {
			case was == now:
			case now == "":
				es = append(es, edit{"unset", id + k, ""})
			default:
				es = append(es, edit{"set", id + k, now})
			}
		}
		put("name", l.Name, name)
		put("distro", l.Distro, f.get("distro"))
		put("release", l.Release, f.get("release"))
		put("packages", strings.Join(l.Packages, " "), strings.ReplaceAll(plus(f.get("packages")), "+", " "))
		if f.get("mode") != l.Mode {
			es = append(es, edit{"set", id + "mode", f.get("mode")})
		}
		if f.get("mode") == "strata" {
			put("expose", strings.Join(l.Expose, " "), strings.ReplaceAll(plus(f.get("expose")), "+", " "))
		}
		if f.get("mode") == "merge" {
			put("paths", strings.Join(l.Paths, " "), strings.ReplaceAll(plus(f.get("paths")), "+", " "))
			if f.get("conflict") != l.Conflict {
				es = append(es, edit{"set", id + "conflict", f.get("conflict")})
			}
		}
		return nil, m.apply(es...)
	}
	return f
}

// openProject switches the UI to another config.
func (m *Model) openProject(dir string) error {
	dir = paths.ExpandHome(dir)
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cfg, ok := engine.FindConfig(abs)
	if !ok {
		if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
			return fmt.Errorf("no szmelc.toml or config.d/ in %s", abs)
		}
		cfg = abs
	}
	os.Unsetenv("SZMELC_PROJECT")
	m.env.Config, m.env.Project = cfg, engine.ProjectDir(cfg)
	m.undo, m.log, m.logOff, m.cur, m.off = nil, nil, 0, [nPages]int{}, [nPages]int{}
	m.reload()
	m.goPage(pgOverview)
	m.say("opened %s", m.env.Project)
	return nil
}

func newOpen(m *Model) *form {
	wd, _ := os.Getwd()
	f := &form{head: "Open a project"}
	f.text(m, "dir", "directory", wd, "~/iso/my-distro", "A directory with szmelc.toml or config.d/, or a config file.")
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		if m.job != nil && !m.job.finished() {
			return nil, fmt.Errorf("%s is still running", m.job.title)
		}
		return nil, m.openProject(f.get("dir"))
	}
	return f
}

func newWizard(m *Model) *form {
	var ids []string
	for _, o := range distroOptions(&Model{}) {
		ids = append(ids, o.val)
	}
	arch := func(f *form) bool { return f.get("distro") == "arch" }
	notNix := func(f *form) bool { return f.get("distro") != "nixos" }
	f := &form{head: "New project"}
	f.text(m, "name", "name", "", "Szmelc OS", "Name of the system you are making.")
	f.choice("distro", "distribution", "arch", "The base system. Everything can be changed later, including grafting other distributions onto it.", ids...)
	f.text(m, "release", "release", "", "the current one", "e.g. trixie, 45, latest-stable.")
	f.choice("template", "start from", "base", "base: a tour of every feature. minimal: only what boots. desktop: Xfce. hybrid: Debian on Arch's kernel with Alpine and Fedora inside.", "base", "minimal", "desktop", "hybrid").when(arch)
	f.choice("outputs", "produce", "iso", "iso: live medium. disk: bootable disk image. oci: container.", "iso", "iso,disk", "iso,disk,oci", "tar", "oci").when(notNix)
	f.text(m, "dir", "directory", "", "./<name>", "Created if needed; must be empty.")
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		if m.job != nil && !m.job.finished() {
			return nil, fmt.Errorf("%s is still running", m.job.title)
		}
		name := f.get("name")
		if name == "" {
			return nil, fmt.Errorf("the project needs a name")
		}
		dir := f.get("dir")
		if dir == "" {
			dir = scaffold.Slug(name)
		}
		dir = paths.ExpandHome(dir)
		o := scaffold.Options{Dir: dir, Name: name, Distro: f.get("distro"), Release: f.get("release"), Template: f.get("template")}
		if s := f.get("outputs"); s != "" {
			o.Outputs = strings.Split(s, ",")
		}
		if _, err := scaffold.Create(o); err != nil {
			return nil, err
		}
		if err := m.openProject(dir); err != nil {
			return nil, err
		}
		m.say("created %s — press b to build it", m.env.Project)
		return nil, nil
	}
	return f
}

func newSnapshot(m *Model) *form {
	reset := func(f *form) bool { return f.get("mode") == "reset" }
	f := &form{head: "Snapshot an installed system"}
	f.text(m, "root", "system", "/", "/", "Root directory to capture: / for this machine, or a mounted system. It is only read.")
	f.choice("mode", "mode", "reset", "reset: shareable, no accounts, homes, keys, network secrets or logs. clone: a personal copy that contains all of them.", "reset", "clone")
	f.text(m, "user", "live user", "live", "", "Passwordless user to create in the image.").when(reset)
	f.choice("output", "produce", "iso", "iso: live medium. disk: bootable disk image.", "iso", "disk", "iso,disk", "tar")
	wd, _ := os.Getwd()
	f.text(m, "dir", "write to", wd, "", "work/ and out/ are created here. Needs about as much free space as the system uses.")
	f.submit = func(m *Model, f *form) (tea.Cmd, error) {
		args := []string{"snapshot", "--root", f.get("root"), "--mode", f.get("mode"), "--output", f.get("output"), "--dir", paths.ExpandHome(f.get("dir"))}
		if u := f.get("user"); u != "" {
			args = append(args, "--user", u)
		}
		// pkexec may need the terminal, so this runs in the foreground.
		return m.exec("snapshot", exec.Command(m.env.Bin, args...), nil), nil
	}
	return f
}
