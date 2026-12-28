// Package distro knows how to build a root filesystem for each supported
// distribution with that distribution's own package manager, running natively
// on the build host inside a private user namespace.
//
// A distribution is data (Distro); the few things that differ between package
// managers live in one Manager per family. Adding a distro to a known family
// is one table entry; a config can add one too ([distros.<id>]).
package distro

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Init systems the finaliser can configure.
const (
	Systemd = "systemd"
	OpenRC  = "openrc"
	Runit   = "runit"
	SysV    = "sysvinit"
)

// Distro describes one distribution.
type Distro struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Family   string            `json:"family"`   // package manager
	Release  string            `json:"release"`  // default release
	Releases string            `json:"releases"` // human hint
	Mirror   string            `json:"mirror"`
	Init     string            `json:"init"`
	Arches   map[string]string `json:"arches"` // canonical arch -> the distro's name for it
	Base     []string          `json:"base"`   // always installed
	Kernel   []string          `json:"kernel"` // installed when the config names no kernel
	KernelRe string            `json:"-"`      // package prefixes that count as "names a kernel"
	Keys     string            `json:"-"`      // host path (glob) of the signing keys
	Repos    []spec.Repo       `json:"-"`      // default repos ({mirror} {release} {arch} expanded)
	Cmdline  []string          `json:"-"`      // extra kernel arguments
	Note     string            `json:"note,omitempty"`
	Custom   *spec.Custom      `json:"-"`
}

// Request is what a bootstrap needs to know.
type Request struct {
	ID       string // unique step prefix, e.g. "base" or "layer-debian"
	D        Distro
	Release  string
	Arch     string // canonical
	Mirror   string
	Packages []string
	Exclude  []string
	Repos    []spec.Repo
	Kernel   bool   // make sure a kernel is installed
	Root     string // target directory
	Stage    string // scratch directory for generated files
	Cache    string // persistent download cache
	Project  string // resolves repo key paths
}

// Manager builds roots for one package-manager family.
type Manager interface {
	// Bootstrap returns the steps that turn an empty Root into an installed
	// system, and the host tools they use.
	Bootstrap(r Request) ([]plan.Step, []plan.Tool, error)
}

var managers = map[string]Manager{
	"apk": apk{}, "dnf": dnf{}, "zypper": zypper{}, "apt": apt{},
	"pacman": pacman{}, "xbps": xbps{}, "custom": custom{},
}

// Get returns the distro with that id, looking at the config's own
// definitions first.
func Get(id string, extra map[string]spec.Custom) (Distro, error) {
	if c, ok := extra[id]; ok {
		return fromCustom(id, c), nil
	}
	for _, d := range catalog {
		if d.ID == id {
			return d, nil
		}
	}
	ids := IDs()
	for k := range extra {
		ids = append(ids, k)
	}
	return Distro{}, fmt.Errorf("unknown distro %q (known: %s; or define [distros.%s])", id, strings.Join(ids, ", "), id)
}

// All returns the built-in catalog in display order.
func All() []Distro { return append([]Distro(nil), catalog...) }

// IDs lists the built-in distro ids in display order.
func IDs() []string {
	out := make([]string, len(catalog))
	for i, d := range catalog {
		out[i] = d.ID
	}
	return out
}

// ArchName translates a canonical arch, or explains what is supported.
func (d Distro) ArchName(arch string) (string, error) {
	if n, ok := d.Arches[arch]; ok {
		return n, nil
	}
	if d.Family == "custom" {
		return arch, nil
	}
	var have []string
	for a := range d.Arches {
		have = append(have, a)
	}
	sort.Strings(have)
	return "", fmt.Errorf("%s has no %s port (available: %s)", d.Name, arch, strings.Join(have, ", "))
}

// Bootstrap builds r.Root with the distro's native package manager.
func Bootstrap(r Request) ([]plan.Step, []plan.Tool, error) {
	m, ok := managers[r.D.Family]
	if !ok {
		return nil, nil, fmt.Errorf("%s cannot be installed into a plain root directory", r.D.Name)
	}
	if r.Release == "" {
		r.Release = r.D.Release
	}
	if r.Mirror == "" {
		r.Mirror = r.D.Mirror
	}
	r.Mirror = strings.TrimSuffix(r.Mirror, "/")
	return m.Bootstrap(r)
}

// packages is base + requested + a kernel if one is needed and none is named.
func (r Request) packages() []string {
	ps := append(append([]string{}, r.D.Base...), r.Packages...)
	if r.Kernel && !r.namesKernel() {
		ps = append(ps, r.D.Kernel...)
	}
	drop := map[string]bool{}
	for _, x := range r.Exclude {
		drop[x] = true
	}
	out := ps[:0]
	for _, p := range spec.Uniq(ps) {
		if !drop[p] {
			out = append(out, p)
		}
	}
	return out
}

func (r Request) namesKernel() bool {
	for _, p := range r.Packages {
		for _, k := range strings.Fields(r.D.KernelRe) {
			if p == k || strings.HasPrefix(p, k+"-") && !strings.HasPrefix(p, "linux-firmware") && !strings.HasSuffix(p, "-headers") {
				return true
			}
		}
	}
	return false
}

func (r Request) expand(s string) string {
	a, _ := r.D.ArchName(r.Arch)
	return strings.NewReplacer("{mirror}", r.Mirror, "{release}", r.Release, "{arch}", a).Replace(s)
}

// keyPath resolves a repo key: absolute, or relative to the project.
func (r Request) keyPath(k string) string {
	if k == "" || strings.HasPrefix(k, "/") {
		return k
	}
	return r.Project + "/" + k
}

func (r Request) step(id, title string, w plan.Where, script string, files ...plan.File) plan.Step {
	s := plan.Step{ID: r.ID + "-" + id, Title: title, Where: w, Script: script, Files: files}
	if w == plan.Chroot {
		s.Root = r.Root
	}
	return s
}

var both = map[string]string{"x86_64": "x86_64", "aarch64": "aarch64"}
