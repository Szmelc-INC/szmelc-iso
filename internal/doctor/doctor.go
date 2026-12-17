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
	"strconv"
	"strings"
	"syscall"

	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/paths"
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

var tools = []tool{
	{"mkarchiso", "archiso", "builds the ISO", true},
	{"make", "make", "drives the build pipeline", true},
	{"bash", "bash", "runs lib/*.sh", true},
	{"unshare", "util-linux", "rootless build sandbox", true},
	{"pacman", "pacman", "package manager", true},
	{"makepkg", "pacman", "builds local packages", false},
	{"repo-add", "pacman", "indexes the local package repo", false},
	{"mksquashfs", "squashfs-tools", "squash / fold helpers", false},
	{"unsquashfs", "squashfs-tools", "unsquash / fold helpers", false},
	{"qemu-system-x86_64", "qemu-base", "`test`: boots the ISO", false},
	{"git", "git", "version info in builds", false},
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

	for _, t := range tools {
		p, err := exec.LookPath(t.bin)
		switch {
		case err == nil:
			add(Check{"tools", t.bin, OK, p, ""})
		case t.required:
			add(Check{"tools", t.bin, Fail, "not found — " + t.why, "pkexec pacman -S --needed " + t.pkg})
		default:
			add(Check{"tools", t.bin, Warn, "not found — needed for " + t.why, "pkexec pacman -S --needed " + t.pkg})
		}
	}

	// archiso version: rootless builds need >= 89.
	if out, err := exec.Command("pacman", "-Q", "archiso").Output(); err == nil {
		f := strings.Fields(string(out))
		if len(f) == 2 {
			v, _ := strconv.Atoi(strings.SplitN(f[1], "-", 2)[0])
			if v >= 89 {
				add(Check{"sandbox", "archiso version", OK, f[1] + " (rootless capable)", ""})
			} else {
				add(Check{"sandbox", "archiso version", Fail, f[1] + " — rootless builds need >= 89", "pkexec pacman -Syu archiso"})
			}
		}
	}
	base := os.Getenv("ARCHISO_BASE")
	if base == "" {
		base = "/usr/share/archiso/configs/releng"
	}
	if _, err := os.Stat(filepath.Join(base, "profiledef.sh")); err == nil {
		add(Check{"sandbox", "releng profile", OK, base, ""})
	} else {
		add(Check{"sandbox", "releng profile", Fail, base + " missing", "pkexec pacman -S archiso"})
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
				add(Check{"sandbox", filepath.Base(f), Fail, "no range for " + u.Username + " — rootless mkarchiso cannot map IDs",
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

	// toolkit + config.
	if env.Share != "" {
		add(Check{"project", "toolkit", OK, env.Share, ""})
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
