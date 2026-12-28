package build

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
)

// installDir is the directory on the ISO that holds the image. mkarchiso
// accepts [a-z0-9] only, at most 30 characters.
func installDir(id string) string {
	d := strings.ReplaceAll(id, "-", "")
	if len(d) > 30 {
		d = d[:30]
	}
	if d == "" {
		d = "arch"
	}
	return d
}

// archiso drives mkarchiso: releng profile + the parts the config owns.
func (x *ctx) archiso() error {
	c, prof := x.c, x.dirs.Work+"/profile"
	air := prof + "/airootfs"
	base := os.Getenv("ARCHISO_BASE")
	if base == "" {
		base = "/usr/share/archiso/configs/releng"
	}
	if len(c.Software.Snaps) > 0 {
		return fmt.Errorf("software.snaps needs an apt-based distro with snapd, not arch")
	}
	if c.Live.Installer {
		return fmt.Errorf("live.installer needs the universal builder: set build.builder to auto")
	}
	x.p.Need(plan.Tool{Name: "mkarchiso", Pkg: "archiso"}, plan.Tool{Name: "pacman", Pkg: "pacman"})
	ov, err := x.overlays()
	if err != nil {
		return err
	}
	localRepo := ""
	if len(c.Pacman.LocalPackages) > 0 {
		localRepo = x.dirs.Work + "/localrepo"
		if err := x.localPackages(localRepo); err != nil {
			return err
		}
	}

	bm := c.OS.Bootmodes
	if len(bm) == 0 {
		bm = []string{"bios.syslinux", "uefi.systemd-boot"}
	}
	pkgs := append(c.AllPackages(), c.Pacman.LocalPackages...)
	pkgs = append(pkgs, "mkinitcpio", "mkinitcpio-archiso")
	for _, b := range bm {
		switch {
		case strings.Contains(b, "syslinux"):
			pkgs = append(pkgs, "syslinux")
		case strings.Contains(b, "grub"):
			pkgs = append(pkgs, "grub")
		}
	}
	drop := map[string]bool{}
	for _, e := range c.Software.Exclude {
		drop[e] = true
	}
	var list strings.Builder
	seen := map[string]bool{}
	for _, p := range pkgs {
		if !seen[p] && !drop[p] {
			list.WriteString(p + "\n")
		}
		seen[p] = true
	}

	perms, copies, err := archisoOverlay(ov, air)
	if err != nil {
		return err
	}
	files := []plan.File{{Path: prof + "/packages." + x.arch, Mode: 0o644, Data: list.String()}}
	script := fmt.Sprintf("P=%s\n[ -d %s ] || { echo 'archiso base profile not found: '%s >&2; exit 1; }\n", q(prof), q(base), q(base))
	// The base profile goes underneath what was already written above it.
	script += fmt.Sprintf("cp -a --update=none %s/. \"$P/\"\n%s", q(base), copies)

	fb, err := x.hook("on_first_boot")
	if err != nil {
		return err
	}
	if fb != "" {
		files = append(files,
			plan.File{Path: air + "/usr/lib/szmelc/first-boot", Mode: 0o755, Data: firstBootScript(x.p.Env, fb)},
			plan.File{Path: air + "/etc/systemd/system/szmelc-first-boot.service", Mode: 0o644, Data: firstBootUnit})
		script += "mkdir -p \"$P/airootfs/etc/systemd/system/multi-user.target.wants\"\nln -sfn ../szmelc-first-boot.service \"$P/airootfs/etc/systemd/system/multi-user.target.wants/\"\n"
		perms = append(perms, [2]string{"/usr/lib/szmelc/first-boot", "0:0:755"})
	}
	if h := c.OS.Hostname; h != "" {
		files = append(files, plan.File{Path: air + "/etc/hostname", Mode: 0o644, Data: h + "\n"})
	}

	// customize_airootfs: services and users first, then the user's hook.
	x.services("/") // records a chroot step we fold into the script below
	var custom string
	if n := len(x.p.Steps); n > 0 && x.p.Steps[n-1].ID == "services" {
		custom = x.p.Steps[n-1].Script
		x.p.Steps = x.p.Steps[:n-1]
	}
	h, err := x.hook("customize_airootfs")
	if err != nil {
		return err
	}
	if fl := c.Software.Flatpaks; len(fl) > 0 {
		custom += flatpakScript(fl)
	}
	if custom+h != "" {
		var b strings.Builder
		b.WriteString("#!/usr/bin/env bash\nset -euo pipefail\n")
		for _, k := range []string{"OS_NAME", "OS_LABEL", "OS_EDITION", "OS_ARCH", "OS_VERSION", "OS_DISTRO"} {
			fmt.Fprintf(&b, "export %s=%s\n", k, q(x.p.Env[k]))
		}
		b.WriteString("export TARGET=/\n" + custom + h + "\n")
		files = append(files, plan.File{Path: air + "/root/customize_airootfs.sh", Mode: 0o755, Data: b.String()})
	}

	// pacman.conf: the stock one plus the config's repositories.
	extra := distro.PacmanRepos(c.AllRepos())
	if localRepo != "" {
		extra += "[szmelc-local]\nSigLevel = Optional TrustAll\nServer = file://" + localRepo + "\n"
	}
	if extra != "" {
		f := x.stage("pacman-extra.conf")
		files = append(files, plan.File{Path: f, Mode: 0o644, Data: "\n# --- added by szmelc-iso ---\n" + extra})
		script += fmt.Sprintf("cat %s >> \"$P/pacman.conf\"\n", q(f))
	}
	// Rootless pacman cannot write the host's cache and would fall back to
	// /tmp, where parallel builds collide. Ours persists; the host's is read.
	cache := x.dirs.Cache + "/pacman"
	script += fmt.Sprintf("mkdir -p %s\nsed -i '/^#\\?CacheDir/d' \"$P/pacman.conf\"\nc=%s\nawk -v c=\"$c\" '{print} /^\\[options\\]/{print \"CacheDir = \" c; print \"CacheDir = /var/cache/pacman/pkg/\"}' \"$P/pacman.conf\" > \"$P/pacman.conf.new\"\nmv \"$P/pacman.conf.new\" \"$P/pacman.conf\"\n", q(cache), q(cache+"/"))
	if m := strings.TrimSuffix(c.Build.Mirror, "/"); m != "" {
		script += fmt.Sprintf("m=%s\nawk -v m=\"$m\" '/^Include *= *\\/etc\\/pacman.d\\/mirrorlist/{print \"Server = \" m \"/$repo/os/$arch\"; next} {print}' \"$P/pacman.conf\" > \"$P/pacman.conf.new\"\nmv \"$P/pacman.conf.new\" \"$P/pacman.conf\"\n", q(m))
	}
	files = append(files, plan.File{Path: prof + "/profiledef.sh", Mode: 0o644, Data: x.profiledef(bm, perms)})

	// Serial console next to the graphical one, so boots can be watched
	// headless, plus the user's kernel arguments.
	add := strings.TrimSpace("console=ttyS0,115200 console=tty0 " + strings.Join(c.Live.Cmdline, " "))
	script += fmt.Sprintf(`add=%s
esc=$(printf '%%s' "$add" | sed 's/[&|\\]/\\&/g')
for f in "$P"/efiboot/loader/entries/*.conf; do [ -f "$f" ] && sed -i "s|^\(options .*\)|\1 $esc|" "$f"; done
for f in "$P"/syslinux/archiso_sys*.cfg; do [ -f "$f" ] && sed -i "s|^\(APPEND .*archisobasedir=.*\)|\1 $esc|" "$f"; done
for f in "$P"/grub/grub.cfg "$P"/grub/loopback.cfg; do [ -f "$f" ] && sed -i "s|^\([[:space:]]*linux .*vmlinuz-linux.*\)|\1 $esc|" "$f"; done
rm -rf "$P/airootfs/etc/systemd/system/getty@tty1.service.d.bak"
`, q(add))
	x.p.Add(plan.Step{ID: "profile", Title: "Assemble the archiso profile", Where: plan.Host, Files: files, Script: script})
	if err := x.onBuild(air, plan.Host); err != nil {
		return err
	}
	iso := x.artifact("iso", ".iso")
	x.p.Add(plan.Step{ID: "mkarchiso", Title: "Build the ISO with mkarchiso", Where: plan.Host,
		Script: fmt.Sprintf("mkarchiso -v -w %s -o %s %s\n", q(x.dirs.Work+"/mkarchiso"), q(x.dirs.Out), q(prof))})
	x.checksum(iso)
	return nil
}

// archisoOverlay maps [[files]] onto archiso's airootfs/ + file_permissions.
// mkarchiso drops modes when it copies airootfs/, so every executable below a
// mapped directory needs its own permission entry.
func archisoOverlay(ov []overlay, air string) (perms [][2]string, script string, err error) {
	var b strings.Builder
	for _, f := range ov {
		to := air + f.dst
		if !f.dir {
			mode := f.mode
			if mode == "" {
				mode = "0644"
			}
			fmt.Fprintf(&b, "install -D -m %s %s %s\n", mode, q(f.src), q(to))
			perms = append(perms, [2]string{f.dst, "0:0:" + mode})
			continue
		}
		fmt.Fprintf(&b, "mkdir -p %[2]s\ncp -a %[1]s/. %[2]s/\n", q(f.src), q(to))
		err = filepath.WalkDir(f.src, func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return err
			}
			fi, err := e.Info()
			if err != nil {
				return err
			}
			if fi.Mode().Perm() != 0o644 {
				rel, _ := filepath.Rel(f.src, p)
				perms = append(perms, [2]string{filepath.Join(f.dst, rel), fmt.Sprintf("0:0:%o", fi.Mode().Perm())})
			}
			return nil
		})
		if err != nil {
			return nil, "", err
		}
	}
	return perms, b.String(), nil
}

func (x *ctx) profiledef(bootmodes []string, perms [][2]string) string {
	comp := map[string]string{
		"zstd": "'-comp' 'zstd' '-Xcompression-level' '15' '-b' '1M'",
		"xz":   "'-comp' 'xz' '-Xbcj' 'x86' '-b' '1M' '-Xdict-size' '1M'",
		"gzip": "'-comp' 'gzip' '-b' '1M'", "lz4": "'-comp' 'lz4' '-b' '1M'"}[x.c.Build.Compression]
	all := append([][2]string{{"/etc/shadow", "0:0:400"}, {"/root", "0:0:750"}, {"/root/.automated_script.sh", "0:0:755"},
		{"/root/.gnupg", "0:0:700"}, {"/usr/local/bin/choose-mirror", "0:0:755"}, {"/usr/local/bin/Installation_guide", "0:0:755"},
		{"/usr/local/bin/livecd-sound", "0:0:755"}}, perms...)
	var fp strings.Builder
	for _, p := range all {
		fmt.Fprintf(&fp, "  [%s]=%s\n", q(p[0]), q(p[1]))
	}
	n := strings.ReplaceAll(x.c.OS.Name, "\n", " ")
	return fmt.Sprintf(`#!/usr/bin/env bash
# shellcheck disable=SC2034
# Generated by szmelc-iso; edit the config instead.
iso_name=%s
iso_label=%s
iso_publisher=%s
iso_application=%s
iso_version=%s
install_dir=%s
buildmodes=('iso')
bootmodes=(%s)
arch=%s
pacman_conf="pacman.conf"
airootfs_image_type="squashfs"
airootfs_image_tool_options=(%s)
bootstrap_tarball_compression=('zstd' '-c' '-T0' '--auto-threads=logical' '--long' '-19')
file_permissions=(
%s)
`, q(x.id), q(x.p.Env["OS_LABEL"]), q(n), q(n+" live medium"), q(x.ver), q(installDir(x.id)), plan.QuoteAll(bootmodes), q(x.arch), comp, fp.String())
}

// localPackages builds pkgbuilds/<name>/ into a throw-away repository. The
// sources are copied first, so the project tree stays clean.
func (x *ctx) localPackages(repo string) error {
	x.p.Need(plan.Tool{Name: "makepkg", Pkg: "pacman"}, plan.Tool{Name: "repo-add", Pkg: "pacman"})
	var b strings.Builder
	fmt.Fprintf(&b, "[ \"$(id -u)\" != 0 ] || { echo 'makepkg refuses to run as root: build as a normal user' >&2; exit 1; }\nREPO=%s; B=%s\nmkdir -p \"$REPO\" \"$B\"\n", q(repo), q(x.dirs.Work+"/makepkg"))
	for _, n := range x.c.Pacman.LocalPackages {
		dir := filepath.Join(x.dirs.Project, "pkgbuilds", n)
		if n != filepath.Base(n) || n == ".." {
			return fmt.Errorf("local package %q must be a plain directory name", n)
		}
		if _, err := os.Stat(dir + "/PKGBUILD"); err != nil {
			return fmt.Errorf("local package %q: %w", n, err)
		}
		fmt.Fprintf(&b, "echo \"local package: \"%[1]s\nrm -rf \"$B/\"%[1]s; cp -a %[2]s \"$B/\"%[1]s\n( cd \"$B/\"%[1]s && PKGDEST=\"$REPO\" PKGEXT=.pkg.tar.zst makepkg -Cf --noconfirm --skippgpcheck ) || { echo \"makepkg failed for \"%[1]s\": are its makedepends installed on this host?\" >&2; exit 1; }\n", q(n), q(dir))
	}
	b.WriteString("repo-add -q \"$REPO/szmelc-local.db.tar.gz\" \"$REPO\"/*.pkg.tar.zst\n")
	x.p.Add(plan.Step{ID: "local-packages", Title: "Build local packages with makepkg", Where: plan.Host, Script: b.String()})
	return nil
}
