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
	"sort"
	"strings"
	"text/template"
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
	{"minimal", "Minimal", "Just base + linux + firmware. Nothing to remove; add what you need."},
	{"desktop", "Desktop (Xfce)", "Graphical live ISO: Xorg, Xfce, LightDM, PipeWire, Firefox and a 'live' sudo user."},
}

// Options are the wizard's answers.
type Options struct {
	Dir      string
	Template string
	Name     string
	Label    string
	Edition  string
	Force    bool // allow a non-empty directory (existing files are never overwritten)
}

type data struct{ Name, Label, Edition, Slug string }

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
	if o.Template == "" {
		o.Template = "base"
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
	d := data{Name: o.Name, Label: o.Label, Edition: o.Edition, Slug: Slug(o.Name)}

	var written []string
	for _, root := range []string{"templates/common", "templates/" + o.Template} {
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
