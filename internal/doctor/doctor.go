// Package doctor runs preflight checks on the build host: tools, the rootless
// sandbox (user namespaces + sub-IDs), firmware for UEFI tests, disk space,
// and the active config. Shared by `szmelc-iso doctor` and the TUI.
package doctor

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/Szmelc-INC/szmelc-iso/internal/build"
	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Status of one check.
type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
	Info Status = "info"
)

// Check is one result.
type Check struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Report is the whole run.
type Report struct {
	Checks []Check `json:"checks"`
	Fails  int     `json:"fails"`
	Warns  int     `json:"warns"`
}

type tool struct {
	bin, pkg, why string
	required      bool
}

var tools = []struct{ bin, pkg, why string }{
	{"qemu-system-x86_64", "qemu-base", "boots images for `test` and `run`"},
	{"podman", "podman", "builds in a container when host tools are missing"},
	{"pkexec", "polkit", "lets `snapshot` read this whole system"},
}

// Run executes every check.
func Run(env paths.Env) Report {
	var r Report
	add := func(c Check) {
		r.Checks = append(r.Checks, c)
		switch c.Status {
		case Fail:
			r.Fails++
		case Warn:
			r.Warns++
		}
	}

	// The tools the active config needs are mandatory; without a config, the
	// catalog shows what this host could build.
	if p := activePlan(env); p != nil {
		for _, t := range p.Tools {
			if path, err := exec.LookPath(t.Name); err == nil {
				add(Check{"tools", t.Name, OK, path, ""})
			} else {
				add(Check{"tools", t.Name, Fail, "not found, needed by this build " + t.Why, "pkexec pacman -S --needed " + t.Pkg})
			}
		}
	}
	for _, d := range distro.All() {
		c := spec.Config{OS: spec.OS{Name: "x", Arch: "x86_64"}, Build: spec.Build{Distro: d.ID, Executor: "host"}}
		p, err := build.Compile(c, build.DefaultDirs("/nonexistent"))
		if err != nil {
			continue
		}
		var names, pkgs []string
		for _, t := range p.Missing() {
			names, pkgs = append(names, t.Name), append(pkgs, t.Pkg)
		}
		if len(names) == 0 {
			add(Check{"can build", d.ID, OK, d.Name, ""})
		} else {
			add(Check{"can build", d.ID, Info, "needs " + strings.Join(names, ", "), "pkexec pacman -S --needed " + strings.Join(pkgs, " ")})
		}
	}
	for _, t := range tools {
		if p, err := exec.LookPath(t.bin); err == nil {
			add(Check{"optional", t.bin, OK, p, ""})
		} else {
			add(Check{"optional", t.bin, Warn, "not found: " + t.why, "pkexec pacman -S --needed " + t.pkg})
		}
	}

	// user namespaces + sub-ids.
	if b, err := os.ReadFile("/proc/sys/kernel/unprivileged_userns_clone"); err == nil && strings.TrimSpace(string(b)) == "0" {
		add(Check{"sandbox", "unprivileged userns", Fail, "kernel.unprivileged_userns_clone = 0", "pkexec sysctl kernel.unprivileged_userns_clone=1"})
	} else if b, err := os.ReadFile("/proc/sys/user/max_user_namespaces"); err == nil && strings.TrimSpace(string(b)) == "0" {
		add(Check{"sandbox", "unprivileged userns", Fail, "user.max_user_namespaces = 0", "pkexec sysctl user.max_user_namespaces=28633"})
	} else {
		add(Check{"sandbox", "unprivileged userns", OK, "enabled", ""})
	}
	if u, err := user.Current(); err == nil {
		for _, f := range []string{"/etc/subuid", "/etc/subgid"} {
			if hasSubID(f, u.Username, u.Uid) {
				add(Check{"sandbox", filepath.Base(f), OK, "range for " + u.Username, ""})
			} else {
				add(Check{"sandbox", filepath.Base(f), Fail, "no range for " + u.Username + " — builds cannot map file owners",
					fmt.Sprintf("pkexec usermod --add-subuids 100000-165535 --add-subgids 100000-165535 %s", u.Username)})
			}
		}
	}

	// test helpers.
	if f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0); err == nil {
		f.Close()
		add(Check{"test", "/dev/kvm", OK, "KVM acceleration available", ""})
	} else {
		add(Check{"test", "/dev/kvm", Warn, "not usable — QEMU tests will be slow", "add yourself to the kvm group"})
	}
	ovmf := ""
	for _, p := range []string{"/usr/share/edk2/x64/OVMF_CODE.4m.fd", "/usr/share/OVMF/OVMF_CODE.4m.fd"} {
		if _, err := os.Stat(p); err == nil {
			ovmf = p
			break
		}
	}
	if ovmf != "" {
		add(Check{"test", "OVMF firmware", OK, ovmf, ""})
	} else {
		add(Check{"test", "OVMF firmware", Warn, "missing — `test --uefi` unavailable", "pkexec pacman -S edk2-ovmf"})
	}

	// disk space where builds happen.
	where := env.Project
	if where == "" {
		where, _ = os.Getwd()
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(where, &st); err == nil {
		free := float64(st.Bavail) * float64(st.Bsize) / (1 << 30)
		switch {
		case free < 5:
			add(Check{"host", "free disk", Fail, fmt.Sprintf("%.1f GiB at %s — a build needs ~5–10 GiB", free, where), "szmelc-iso clean, or WORK=/bigger/disk/work"})
		case free < 12:
			add(Check{"host", "free disk", Warn, fmt.Sprintf("%.1f GiB at %s", free, where), ""})
		default:
			add(Check{"host", "free disk", OK, fmt.Sprintf("%.1f GiB at %s", free, where), ""})
		}
	}

	if env.Config == "" {
		add(Check{"project", "config", Info, "no config found from here", "szmelc-iso init <dir>   (or pass -C <project>)"})
	} else {
		fs, err := engine.Validate(env.Config)
		switch {
		case err != nil:
			add(Check{"project", "config", Fail, err.Error(), "szmelc-iso validate"})
		default:
			reds, yellows := engine.Counts(fs)
			st := OK
			if reds > 0 {
				st = Fail
			} else if yellows > 0 {
				st = Warn
			}
			add(Check{"project", "config", st, fmt.Sprintf("%s — %d red, %d yellow", env.Config, reds, yellows), fixIf(reds+yellows > 0, "szmelc-iso validate")})
		}
		add(Check{"project", "project dir", OK, env.Project, ""})
	}
	return r
}

func fixIf(c bool, s string) string {
	if c {
		return s
	}
	return ""
}

var subRe = regexp.MustCompile(`^([^:]+):\d+:\d+$`)

func hasSubID(file, name, uid string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := subRe.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m != nil && (m[1] == name || m[1] == uid) {
			return true
		}
	}
	return false
}

func activePlan(env paths.Env) *plan.Plan {
	if env.Config == "" {
		return nil
	}
	c, _, err := engine.Load(env.Config)
	if err != nil {
		return nil
	}
	p, err := build.Compile(c, build.DefaultDirs(env.Project))
	if err != nil {
		return nil
	}
	return p
}
