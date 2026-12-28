// Package info gathers the project status shown by `szmelc-iso info` and the
// TUI's header/status screen: identity, counts, paths with sizes, last ISO.
package info

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
)

// ISO is a built image.
type ISO struct {
	Path  string    `json:"path"`
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

// Dir is a path with its size (-1 if absent).
type Dir struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Info is the status snapshot.
type Info struct {
	Config        string   `json:"config"`
	Sources       []string `json:"sources"`
	Project       string   `json:"project"`
	Name          string   `json:"name"`
	Label         string   `json:"label"`
	Edition       string   `json:"edition"`
	Arch          string   `json:"arch"`
	Distro        string   `json:"distro"`
	Release       string   `json:"release"`
	Outputs       []string `json:"outputs"`
	Layers        int      `json:"layers"`
	Bootmodes     []string `json:"bootmodes"`
	Packages      int      `json:"packages"`
	LocalPackages int      `json:"localPackages"`
	Files         int      `json:"files"`
	Hooks         []string `json:"hooks"`
	Reds          int      `json:"reds"`
	Yellows       int      `json:"yellows"`
	Work          Dir      `json:"work"`
	Out           Dir      `json:"out"`
	Cache         Dir      `json:"cache"`
	ISOs          []ISO    `json:"images"`
	Error         string   `json:"error,omitempty"`
}

// Gather builds an Info. withSizes walks work/ (slow on a big tree).
func Gather(env paths.Env, withSizes bool) Info {
	in := Info{Config: env.Config, Project: env.Project}
	if env.Config == "" {
		return in
	}
	cfg, srcs, err := engine.Resolve(env.Config)
	if err != nil {
		in.Error = err.Error()
		return in
	}
	in.Sources = srcs
	str := func(k string) string {
		if v, ok := lookup(cfg, k).(string); ok {
			return v
		}
		return ""
	}
	in.Name, in.Label, in.Edition, in.Arch = str("os.name"), str("os.label"), str("os.edition"), str("os.arch")
	in.Bootmodes = strs(lookup(cfg, "os.bootmodes"))
	if c, _, err := engine.Load(env.Config); err == nil {
		c.Defaults()
		in.Distro, in.Release, in.Outputs, in.Layers = c.Build.Distro, c.Build.Release, c.Build.Outputs, len(c.Layers)
		in.Packages = len(c.AllPackages())
	}
	in.LocalPackages = len(strs(lookup(cfg, "pacman.local_packages")))
	if f, ok := lookup(cfg, "files").([]any); ok {
		in.Files = len(f)
	}
	if h, ok := lookup(cfg, "hooks").(map[string]any); ok {
		for k := range h {
			in.Hooks = append(in.Hooks, k)
		}
		sort.Strings(in.Hooks)
	}
	if fs, err := engine.Validate(env.Config); err == nil {
		in.Reds, in.Yellows = engine.Counts(fs)
	}
	dir := func(name string) Dir {
		p := filepath.Join(env.Project, name)
		d := Dir{Path: p, Size: -1}
		if _, err := os.Stat(p); err == nil {
			d.Size = 0
			if withSizes {
				d.Size = du(p)
			}
		}
		return d
	}
	in.Work, in.Out, in.Cache = dir("work"), dir("out"), dir(".build-cache")
	var isos []string
	for _, pat := range []string{"*.iso", "*.img", "*.rootfs.tar.zst", "*.rootfs.squashfs", "*.oci.tar"} {
		m, _ := filepath.Glob(filepath.Join(env.Project, "out", pat))
		isos = append(isos, m...)
	}
	for _, p := range isos {
		if fi, err := os.Stat(p); err == nil {
			in.ISOs = append(in.ISOs, ISO{p, fi.Size(), fi.ModTime()})
		}
	}
	sort.Slice(in.ISOs, func(i, j int) bool { return in.ISOs[i].MTime.After(in.ISOs[j].MTime) })
	if in.Out.Size == 0 && withSizes {
		in.Out.Size = du(in.Out.Path)
	}
	return in
}

func lookup(m map[string]any, dotted string) any {
	v, _, _ := getPath(m, dotted)
	return v
}

func getPath(m map[string]any, dotted string) (any, bool, error) {
	cur := any(m)
	for _, p := range splitDots(dotted) {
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

func splitDots(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func strs(v any) []string {
	var out []string
	if a, ok := v.([]any); ok {
		for _, e := range a {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// du sums regular file sizes, skipping what it cannot read (a rootless
// mkarchiso leaves work/ owned by mapped sub-uids).
func du(root string) int64 {
	var n int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
