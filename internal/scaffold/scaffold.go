// Package scaffold creates new projects (`szmelc-iso init`, and the TUI's
// new-project wizard) from embedded templates.
package scaffold

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"text/template"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

//go:embed all:templates
var tplFS embed.FS

// Template describes one starter.
type Template struct {
	Name, Title, Desc string
}

// Templates lists the starters, in menu order.
var Templates = []Template{
	{"base", "Base", "CLI live system: networking, a local package, overlay files and all three hooks. The best starting point."},
	{"minimal", "Minimal", "Only what boots and gets online. Works for every distribution."},
	{"hybrid", "Hybrid", "A mutant: Debian userland on Arch's kernel, with Alpine and Fedora living in /strata."},
	{"desktop", "Desktop (Xfce)", "Graphical live ISO: Xorg, Xfce, LightDM, PipeWire, Firefox and a 'live' sudo user."},
}

// Options are the wizard's answers.
type Options struct {
	Dir      string
	Template string
	Name     string
	Label    string
	Edition  string
	Distro   string // default arch
	Release  string
	Outputs  []string
	Force    bool // allow a non-empty directory (existing files are never overwritten)
}

type data struct {
	Name, Label, Edition, Slug, Distro, DistroName, Release, Outputs string
	Packages, Services                                               string
}

// starter is what a minimal system of each family needs to get online.
var starter = map[string][2][]string{
	"apk":    {{"linux-lts", "dhcpcd", "openssh", "nano"}, {"sshd"}},
	"dnf":    {{"nano", "sudo", "openssh-server"}, {"NetworkManager"}},
	"zypper": {{"nano", "sudo"}, {"NetworkManager"}},
	"apt":    {{"network-manager", "nano", "sudo"}, {"NetworkManager"}},
	"nix":    {{"nano", "git"}, {"openssh"}},
	"xbps":   {{"NetworkManager", "dbus", "nano"}, {"dbus", "NetworkManager"}},
}

func tomlList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = fmt.Sprintf("%q", x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Slug lower-cases and dashes a name ("Szmelc OS" -> "szmelc-os").
func Slug(s string) string {
	s = strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		s = "custom"
	}
	return s
}

// DefaultLabel derives an ISO label (<= 11 chars, A-Z0-9_).
func DefaultLabel(name string) string {
	l := strings.ToUpper(regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(name, "_"))
	l = strings.Trim(l, "_")
	if len(l) > 11 {
		l = l[:11]
	}
	if l == "" {
		l = "CUSTOM"
	}
	return l
}

// Find returns the template by name.
func Find(name string) (Template, bool) {
	for _, t := range Templates {
		if t.Name == name {
			return t, true
		}
	}
	return Template{}, false
}

// Create writes a new project and returns the files written (relative).
func Create(o Options) ([]string, error) {
	if o.Distro == "" {
		o.Distro = "arch"
	}
	d0, err := distro.Get(o.Distro, nil)
	if err != nil {
		return nil, err
	}
	if o.Template == "" {
		o.Template = "minimal"
		if o.Distro == "arch" {
			o.Template = "base"
		}
	}
	if o.Distro != "arch" && (o.Template == "base" || o.Template == "desktop") {
		return nil, fmt.Errorf("the %s template is made for Arch; use --template minimal with --distro %s", o.Template, o.Distro)
	}
	if len(o.Outputs) == 0 {
		o.Outputs = []string{"iso"}
	}
	for _, x := range o.Outputs {
		if !slices.Contains(spec.Outputs, x) {
			return nil, fmt.Errorf("unknown output %q (want %s)", x, strings.Join(spec.Outputs, ", "))
		}
	}
	src := o.Template
	if o.Template == "minimal" && o.Distro != "arch" {
		src = "generic"
	}
	if _, ok := Find(o.Template); !ok {
		return nil, fmt.Errorf("unknown template %q (have: %s)", o.Template, names())
	}
	if strings.TrimSpace(o.Name) == "" {
		return nil, fmt.Errorf("a project needs a name")
	}
	if o.Label == "" {
		o.Label = DefaultLabel(o.Name)
	}
	if len(o.Label) > 11 {
		return nil, fmt.Errorf("label %q is longer than 11 characters", o.Label)
	}
	if o.Edition == "" {
		o.Edition = o.Template
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return nil, err
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 && !o.Force {
		return nil, fmt.Errorf("%s is not empty (use --force to add a project into it; existing files are kept)", dir)
	}
	d := data{Name: o.Name, Label: o.Label, Edition: o.Edition, Slug: Slug(o.Name),
		Distro: o.Distro, DistroName: d0.Name, Release: o.Release, Outputs: tomlList(o.Outputs),
		Packages: tomlList(starter[d0.Family][0]), Services: tomlList(starter[d0.Family][1])}

	var written []string
	for _, root := range []string{"templates/common", "templates/" + src} {
		err := fs.WalkDir(tplFS, root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			rel := strings.TrimPrefix(p, root+"/")
			rel = strings.ReplaceAll(rel, "__slug__", d.Slug)
			body, err := tplFS.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.HasSuffix(rel, ".tmpl") {
				rel = strings.TrimSuffix(rel, ".tmpl")
				t, err := template.New(rel).Parse(string(body))
				if err != nil {
					return fmt.Errorf("template %s: %w", p, err)
				}
				var buf bytes.Buffer
				if err := t.Execute(&buf, d); err != nil {
					return err
				}
				body = buf.Bytes()
			}
			if filepath.Base(rel) == ".keep" {
				return os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o755)
			}
			dst := filepath.Join(dir, rel)
			if _, err := os.Stat(dst); err == nil {
				return nil // never overwrite
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if strings.HasSuffix(rel, ".sh") || strings.Contains(rel, "/bin/") {
				mode = 0o755
			}
			if err := os.WriteFile(dst, body, mode); err != nil {
				return err
			}
			written = append(written, rel)
			return nil
		})
		if err != nil {
			return written, err
		}
	}
	for _, sub := range []string{"overlay", "pkgbuilds", "hooks"} {
		_ = os.MkdirAll(filepath.Join(dir, sub), 0o755)
	}
	sort.Strings(written)
	return written, nil
}

func names() string {
	var n []string
	for _, t := range Templates {
		n = append(n, t.Name)
	}
	return strings.Join(n, ", ")
}
