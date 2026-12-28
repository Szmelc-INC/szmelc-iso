// Package spec holds the typed shape of a szmelc config. It is pure data: the
// engine decodes into it (and derives "unknown key" errors from it), the
// builder compiles it into a plan.
package spec

// Config is the whole document.
type Config struct {
	OS       OS                `toml:"os"`
	Build    Build             `toml:"build"`
	Pacman   Pacman            `toml:"pacman"`
	Software Software          `toml:"software"`
	Live     Live              `toml:"live"`
	Nix      Nix               `toml:"nix"`
	Files    []File            `toml:"files"`
	Layers   []Layer           `toml:"layers"`
	Hooks    map[string]string `toml:"hooks"`
	Distros  map[string]Custom `toml:"distros"`
}

// OS is the identity of the image.
type OS struct {
	Name      string   `toml:"name"`
	Label     string   `toml:"label"`
	Edition   string   `toml:"edition"`
	Version   string   `toml:"version"`
	Hostname  string   `toml:"hostname"`
	Arch      string   `toml:"arch"`
	Bootmodes []string `toml:"bootmodes"`
}

// Build selects the base system and what comes out.
type Build struct {
	Distro      string   `toml:"distro"`
	Release     string   `toml:"release"`
	Mirror      string   `toml:"mirror"`
	Builder     string   `toml:"builder"`
	Executor    string   `toml:"executor"`
	Outputs     []string `toml:"outputs"`
	Compression string   `toml:"compression"`
	DiskSize    string   `toml:"disk_size"`
}

// Repo is an extra package repository. Which fields matter depends on the
// package manager; see docs/repos.
type Repo struct {
	Name       string   `toml:"name"`
	Server     string   `toml:"server"`
	Suite      string   `toml:"suite"`
	Components []string `toml:"components"`
	Key        string   `toml:"key"`
	Sig        string   `toml:"sig"`
}

// Pacman is the original Arch-only section, still the natural spelling there.
type Pacman struct {
	Repos         []Repo   `toml:"repos"`
	Packages      []string `toml:"packages"`
	LocalPackages []string `toml:"local_packages"`
}

// Software is the distro-neutral package section.
type Software struct {
	Packages []string `toml:"packages"`
	Exclude  []string `toml:"exclude"`
	Repos    []Repo   `toml:"repos"`
	Services []string `toml:"services"`
	Snaps    []string `toml:"snaps"`
	Flatpaks []string `toml:"flatpaks"`
}

// Live tunes the running live system.
type Live struct {
	User      string   `toml:"user"`
	Autologin bool     `toml:"autologin"`
	Installer bool     `toml:"installer"`
	Cmdline   []string `toml:"cmdline"`
}

// Nix is extra input for the NixOS backend.
type Nix struct {
	Modules []string `toml:"modules"`
}

// File maps an overlay file or directory into the image.
type File struct {
	Src  string `toml:"src"`
	Dst  string `toml:"dst"`
	Mode string `toml:"mode"`
}

// Layer is another system grafted onto the base one.
type Layer struct {
	Name     string   `toml:"name"`
	Distro   string   `toml:"distro"`
	Release  string   `toml:"release"`
	Mirror   string   `toml:"mirror"`
	Mode     string   `toml:"mode"`
	Packages []string `toml:"packages"`
	Repos    []Repo   `toml:"repos"`
	Paths    []string `toml:"paths"`
	Conflict string   `toml:"conflict"`
	Expose   []string `toml:"expose"`
}

// Custom teaches the builder a distribution it does not know: every command
// is a shell template run with ROOT, ARCH, RELEASE, MIRROR, PACKAGES, STAGE
// and CACHE exported.
type Custom struct {
	Tools     []string `toml:"tools"`
	Release   string   `toml:"release"`
	Mirror    string   `toml:"mirror"`
	Init      string   `toml:"init"`
	Packages  []string `toml:"packages"`
	Kernel    []string `toml:"kernel"`
	Bootstrap string   `toml:"bootstrap"`
	Install   string   `toml:"install"`
}

// Outputs, builders and other closed vocabularies.
var (
	Outputs       = []string{"iso", "disk", "oci", "tar", "squashfs"}
	Builders      = []string{"auto", "native", "universal"}
	Executors     = []string{"auto", "host", "podman"}
	Compressions  = []string{"zstd", "xz", "gzip", "lz4"}
	LayerModes    = []string{"kernel", "merge", "strata"}
	ConflictRules = []string{"keep", "replace", "fail"}
	Sigs          = []string{"required", "optional", "never"}
	Arches        = []string{"x86_64", "aarch64", "riscv64", "loongarch64", "i686", "armv7"}
)

// Defaults fills in every unset field that has a default.
func (c *Config) Defaults() {
	def := func(p *string, v string) {
		if *p == "" {
			*p = v
		}
	}
	def(&c.OS.Arch, "x86_64")
	def(&c.Build.Distro, "arch")
	def(&c.Build.Builder, "auto")
	def(&c.Build.Executor, "auto")
	def(&c.Build.Compression, "zstd")
	def(&c.Build.DiskSize, "8G")
	if len(c.Build.Outputs) == 0 {
		c.Build.Outputs = []string{"iso"}
	}
	for i := range c.Layers {
		def(&c.Layers[i].Mode, "strata")
		def(&c.Layers[i].Conflict, "fail")
	}
}

// AllPackages is [pacman] plus [software], in that order, without duplicates.
func (c *Config) AllPackages() []string {
	return Uniq(append(append([]string{}, c.Pacman.Packages...), c.Software.Packages...))
}

// AllRepos is [pacman] plus [software] repositories.
func (c *Config) AllRepos() []Repo {
	return append(append([]Repo{}, c.Pacman.Repos...), c.Software.Repos...)
}

// Uniq drops empty and repeated strings, keeping the first occurrence.
func Uniq(xs []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
