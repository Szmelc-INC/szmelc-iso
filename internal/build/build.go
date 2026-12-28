// Package build compiles a config into a plan.
//
// Three builders exist. "native" hands the whole image to the distribution's
// own tool (mkarchiso for Arch, isoImage for NixOS). "universal" installs a
// root with the distro's package manager and turns it into any output format
// with a distro-neutral live initramfs and Limine. "auto" picks native where
// it covers everything the config asks for, universal otherwise.
package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Dirs are the absolute locations a build uses.
type Dirs struct {
	Project string // overlay/, hooks/, pkgbuilds/
	Work    string // scratch, removed at the start of every build
	Out     string // finished images
	Cache   string // package downloads, survives builds
}

// DefaultDirs lays the directories out under a project.
func DefaultDirs(project string) Dirs {
	env := func(k, d string) string {
		if v := os.Getenv(k); v != "" {
			if a, err := filepath.Abs(v); err == nil {
				return a
			}
		}
		return d
	}
	return Dirs{Project: project, Work: env("WORK", project+"/work"), Out: env("OUT", project+"/out"), Cache: env("BUILD_CACHE", project+"/.build-cache")}
}

// ctx is the state shared by the compilers.
type ctx struct {
	c    spec.Config
	d    distro.Distro
	dirs Dirs
	id   string // slug of the OS name
	ver  string
	bid  string // build id: finds the live medium at boot
	arch string
	p    *plan.Plan

	keepAccounts  bool   // snapshot clone: leave passwords alone
	kernelVersion string // preferred kernel; empty means the newest
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug lower-cases s and joins its alphanumeric runs with dashes.
func Slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func now() time.Time {
	if e, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil {
		return time.Unix(e, 0).UTC()
	}
	return time.Now()
}

// UsesNative reports whether the config will be built by the distro's own
// image tool.
func UsesNative(c spec.Config) bool {
	c.Defaults()
	if c.Build.Distro != "arch" && c.Build.Distro != "nixos" {
		return false
	}
	switch c.Build.Builder {
	case "native":
		return true
	case "universal":
		return false
	}
	return !c.Live.Installer && len(c.Layers) == 0 && len(c.Build.Outputs) == 1 && c.Build.Outputs[0] == "iso" && c.OS.Arch == "x86_64" ||
		c.Build.Distro == "nixos"
}

// Compile turns a config into a plan without touching the system.
func Compile(c spec.Config, dirs Dirs) (*plan.Plan, error) {
	c.Defaults()
	d, err := distro.Get(c.Build.Distro, c.Distros)
	if err != nil {
		return nil, err
	}
	id := Slug(c.OS.Name)
	if id == "" {
		id = "szmelc"
	}
	raw, _ := json.Marshal(c)
	t := now()
	sum := sha256.Sum256(append(raw, []byte(t.Format(time.RFC3339))...))
	ver := c.OS.Version
	if ver == "" {
		ver = t.Format("2006.01.02")
	}
	x := &ctx{c: c, d: d, dirs: dirs, id: id, ver: ver, bid: hex.EncodeToString(sum[:8]), arch: c.OS.Arch,
		p: &plan.Plan{Title: fmt.Sprintf("%s %s (%s, %s)", c.OS.Name, ver, d.Name, c.OS.Arch), Distro: d.ID, Arch: c.OS.Arch, Lock: LockFile(dirs),
			Env: map[string]string{"OS_NAME": c.OS.Name, "OS_LABEL": x11(c.OS.Label, c.OS.Name), "OS_EDITION": c.OS.Edition,
				"OS_ARCH": c.OS.Arch, "OS_VERSION": ver, "OS_ID": id, "OS_DISTRO": d.ID,
				"SOURCE_DATE_EPOCH": strconv.FormatInt(t.Unix(), 10)}}}
	if d.Family != "custom" {
		if _, err := d.ArchName(x.arch); err != nil {
			return nil, err
		}
	}
	if len(c.Nix.Modules) > 0 && d.Family != "nix" {
		return nil, fmt.Errorf("nix.modules only applies to nixos, not %s", d.ID)
	}
	if r := c.Build.Release; r != "" && r != d.Release && (d.Release == "rolling" || d.Release == "current" || d.Release == "tumbleweed") {
		return nil, fmt.Errorf("%s has no release %q, it is rolling; pin a state with build.mirror (a dated snapshot mirror)", d.Name, r)
	}
	x.p.Need(plan.Tool{Name: "unshare", Pkg: "util-linux"})
	x.p.Add(prepareStep(dirs))
	switch {
	case UsesNative(c) && d.ID == "arch":
		err = x.archiso()
	case UsesNative(c) && d.ID == "nixos":
		err = x.nixos()
	default:
		err = x.universal()
	}
	if err != nil {
		return nil, err
	}
	if x.arch != hostArch() && d.Family != "nix" {
		x.p.Notes = append(x.p.Notes, "foreign architecture: the host needs qemu-user binfmt handlers (Arch: qemu-user-static-binfmt)")
		x.p.Steps = append([]plan.Step{x.binfmtCheck()}, x.p.Steps...)
	}
	if err := x.p.Check(); err != nil {
		return nil, err
	}
	_, perr := exec.LookPath("podman")
	if c.Build.Executor == "podman" || c.Build.Executor == "auto" && len(x.p.Missing()) > 0 && perr == nil {
		w, err := plan.Containerize(x.p, dirs.Work+"/stage", []string{dirs.Project, dirs.Work, dirs.Out, dirs.Cache})
		if err != nil {
			if c.Build.Executor == "podman" {
				return nil, err
			}
			return x.p, nil // the caller reports the missing tools
		}
		return w, nil
	}
	return x.p, nil
}

// LockFile is held while something uses the scratch directory.
func LockFile(d Dirs) string { return d.Cache + "/lock" }

// Marker names the file that proves a scratch directory is ours to delete.
const Marker = ".szmelc-iso-work"

// prepareStep empties the scratch directory. It never deletes a directory
// this program did not create: WORK, or the directory of a snapshot, may well
// contain somebody's files. (base._make_*: mkarchiso state left by version 1.)
func prepareStep(d Dirs) plan.Step {
	return plan.Step{ID: "prepare", Title: "Start from a clean work directory", Where: plan.NS, Script: fmt.Sprintf(`W=%s
if [ -e "$W" ] && [ ! -e "$W/%s" ] && [ -n "$(ls -A "$W")" ] && ! compgen -G "$W/base._make_*" >/dev/null; then
  echo "$W exists and was not created by szmelc-iso; move it away or set WORK=/another/dir" >&2; exit 1
fi
rm -rf --one-file-system "$W"
mkdir -p "$W" %s %s
: > "$W/%s"
mkdir "$W/stage"
`, plan.Quote(d.Work), Marker, plan.Quote(d.Out), plan.Quote(d.Cache), Marker)}
}

func x11(label, name string) string {
	if label != "" {
		return label
	}
	l := strings.ToUpper(strings.ReplaceAll(Slug(name), "-", "_"))
	if len(l) > 11 {
		l = strings.TrimRight(l[:11], "_")
	}
	if l == "" {
		l = "SZMELC"
	}
	return l
}

func (x *ctx) stage(p string) string { return x.dirs.Work + "/stage/" + p }
func (x *ctx) artifact(kind, ext string) string {
	p := fmt.Sprintf("%s/%s-%s-%s%s", x.dirs.Out, x.id, x.ver, x.arch, ext)
	x.p.Artifacts = append(x.p.Artifacts, plan.Artifact{Kind: kind, Path: p})
	return p
}

func (x *ctx) binfmtCheck() plan.Step {
	a := map[string]string{"armv7": "arm", "i686": "i386"}
	n := x.arch
	if v, ok := a[n]; ok {
		n = v
	}
	return plan.Step{ID: "binfmt", Title: "Check that this host can run " + x.arch + " programs", Where: plan.Host, Script: fmt.Sprintf(
		"n=%s\n[ \"$n\" = i386 ] && [ \"$(uname -m)\" = x86_64 ] && exit 0\ngrep -qs enabled /proc/sys/fs/binfmt_misc/qemu-$n || { echo \"no binfmt handler for $n: install qemu-user-static-binfmt and restart systemd-binfmt\" >&2; exit 1; }\n", n)}
}

func hostArch() string {
	if b, err := os.ReadFile("/proc/sys/kernel/arch"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "x86_64"
}

// hook returns a hook's body: inline text, or the contents of the file it names.
func (x *ctx) hook(name string) (string, error) {
	v := x.c.Hooks[name]
	t := strings.TrimSpace(v)
	if t == "" {
		return "", nil
	}
	if strings.Contains(t, "\n") || !strings.HasSuffix(t, ".sh") || strings.ContainsAny(t, " \t|&;$()") {
		return v, nil
	}
	p := t
	if !filepath.IsAbs(p) {
		p = filepath.Join(x.dirs.Project, p)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("hooks.%s: %w", name, err)
	}
	return string(b), nil
}

// overlay is one [[files]] entry, checked.
type overlay struct {
	src, dst string
	mode     string
	dir      bool
}

func (x *ctx) overlays() ([]overlay, error) {
	var out []overlay
	for i, f := range x.c.Files {
		src := filepath.Join(x.dirs.Project, "overlay", f.Src)
		if rel, err := filepath.Rel(filepath.Join(x.dirs.Project, "overlay"), src); err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("files[%d]: src %q leaves overlay/", i, f.Src)
		}
		fi, err := os.Stat(src)
		if err != nil {
			return nil, fmt.Errorf("files[%d]: %w", i, err)
		}
		if !strings.HasPrefix(f.Dst, "/") {
			return nil, fmt.Errorf("files[%d]: dst %q must be absolute", i, f.Dst)
		}
		out = append(out, overlay{src: src, dst: filepath.Clean(f.Dst), mode: f.Mode, dir: fi.IsDir()})
	}
	return out, nil
}

// onBuild adds the host-side hook that runs before the image is assembled.
func (x *ctx) onBuild(target string, w plan.Where) error {
	h, err := x.hook("on_build")
	if err != nil || h == "" {
		return err
	}
	x.p.Add(plan.Step{ID: "hook-on-build", Title: "Run the on_build hook", Where: w,
		Env: map[string]string{"TARGET": target, "PROJECT": x.dirs.Project}, Script: h})
	return nil
}

func (x *ctx) checksum(paths ...string) {
	var b strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&b, "( cd %s && sha256sum %s > %s )\n", plan.Quote(filepath.Dir(p)), plan.Quote(filepath.Base(p)), plan.Quote(filepath.Base(p)+".sha256"))
	}
	fmt.Fprintf(&b, "ls -lh %s\n", plan.QuoteAll(paths))
	x.p.Add(plan.Step{ID: "checksum", Title: "Write checksums", Where: plan.Host, Script: b.String()})
}

const firstBootUnit = `[Unit]
Description=szmelc-iso first-boot hook
After=network.target
ConditionPathExists=!/var/lib/szmelc/first-boot-done

[Service]
Type=oneshot
ExecStart=/usr/lib/szmelc/first-boot
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
`

// firstBootScript wraps the on_first_boot hook. It reports on the console so
// `szmelc-iso test` can prove the hook really ran.
func firstBootScript(env map[string]string, body string) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# Generated by szmelc-iso (hooks.on_first_boot).\n")
	for _, k := range []string{"OS_NAME", "OS_LABEL", "OS_EDITION", "OS_ARCH", "OS_VERSION", "OS_DISTRO"} {
		fmt.Fprintf(&b, "export %s=%s\n", k, plan.Quote(env[k]))
	}
	b.WriteString("export TARGET=/\nmkdir -p /var/lib/szmelc\n" +
		"# Report on every kernel console: /dev/console is only the last one.\n" +
		"say() { for t in $(cat /sys/class/tty/console/active 2>/dev/null || echo console); do echo \"szmelc: $*\" > \"/dev/$t\"; done; }\n" +
		"(\nset -e\n" + strings.TrimRight(body, "\n") + "\n)\nrc=$?\n" +
		"if [ $rc = 0 ]; then touch /var/lib/szmelc/first-boot-done; say 'first-boot hook done'\n" +
		"else say \"first-boot hook FAILED ($rc)\"; fi\nexit $rc\n")
	return b.String()
}
