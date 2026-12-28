package build

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Snapshot modes.
const (
	// SnapshotReset produces an image that is safe to hand to other people:
	// no accounts, homes, credentials, network secrets, logs or machine ids.
	SnapshotReset = "reset"
	// SnapshotClone keeps accounts and homes: a personal backup or migration
	// image. It contains secrets and is written with mode 0600.
	SnapshotClone = "clone"
)

// SnapshotOptions describe a remaster of an installed system.
type SnapshotOptions struct {
	Root        string // system to capture, default "/"
	Mode        string
	Name        string
	Label       string
	Arch        string
	Outputs     []string
	Compression string
	DiskSize    string
	Exclude     []string // extra rsync patterns, anchored at the root
	LiveUser    string   // reset mode: create this passwordless user
	Cmdline     []string
	Installer   bool // ship szmelcinstall
}

// Never part of an image, whatever the mode.
var excludeAlways = []string{
	"/proc/*", "/sys/*", "/dev/*", "/run/*", "/tmp/*", "/var/tmp/*", "/mnt/*", "/media/*", "/lost+found",
	"/swapfile", "/swap.img", "/swap/*", "/.snapshots", "/var/lib/systemd/coredump/*", "/var/lib/machines/*",
	"/var/cache/pacman/pkg/*", "/var/cache/apt/archives/*.deb", "/var/cache/dnf/*", "/var/cache/libdnf5/*",
	"/var/cache/zypp/*", "/var/cache/apk/*", "/var/cache/xbps/*", "/var/lib/docker/*", "/var/lib/containers/storage/*",
	"/var/lib/libvirt/images/*", "/var/lib/lxcfs/*", "/home/*/.cache/*", "/root/.cache/*", "/home/*/.local/share/Trash/*",
	"/boot/efi/*", "/efi/*", "/boot/loader/entries/*", "/boot/grub/grub.cfg", "/etc/crypttab", "/etc/mtab", "*.gvfs",
}

// Everything that identifies a person, a network or this particular machine.
var excludeReset = []string{
	"/home/*", "/root/.*", "/root/*", "/srv/*", "/etc/ssh/ssh_host_*", "/etc/hostid", "/etc/adjtime",
	"/etc/NetworkManager/system-connections/*", "/etc/wpa_supplicant/*.conf", "/etc/netctl/*", "/etc/netplan/*",
	"/var/lib/iwd/*", "/var/lib/NetworkManager/*", "/var/lib/dhcp/*", "/var/lib/dhcpcd/*", "/var/lib/bluetooth/*",
	"/etc/wireguard/*", "/etc/openvpn/*", "/etc/ipsec.secrets", "/etc/ipsec.d/private/*", "/etc/swanctl/private/*",
	"/etc/ppp/*-secrets", "/var/lib/tailscale/*", "/var/lib/zerotier-one/*", "/etc/letsencrypt/*", "/etc/ssl/private/*",
	"/etc/pki/tls/private/*", "/etc/krb5.keytab", "/var/lib/samba/private/*", "/etc/samba/smbpasswd", "/var/lib/sss/db/*",
	"/etc/pacman.d/gnupg/private-keys-v1.d/*", "/etc/pacman.d/gnupg/secring.gpg", "/etc/pacman.d/gnupg/openpgp-revocs.d/*",
	"/etc/docker/key.json", "/var/lib/AccountsService/users/*", "/var/lib/AccountsService/icons/*", "/var/spool/cron/*", "/var/spool/mail/*",
	"/var/mail/*", "/var/spool/cups/*", "/etc/cups/subscriptions.conf*", "/etc/cups/ssl/*", "/var/lib/sudo/*", "/var/db/sudo/*",
	"/var/log/**", "/var/lib/systemd/random-seed", "/var/lib/systemd/credential.secret", "/var/lib/systemd/home/*", "/var/lib/systemd/timers/*",
	"/var/lib/mysql/*", "/var/lib/mariadb/*", "/var/lib/postgres/*", "/var/lib/postgresql/*", "/var/lib/redis/*", "/var/lib/mongodb/*",
	"/etc/shadow-", "/etc/passwd-", "/etc/group-", "/etc/gshadow-", "/etc/subuid-", "/etc/subgid-", "/etc/credstore/*", "/etc/credstore.encrypted/*",
}

// resetAccounts removes every human account and every password hash.
const resetAccounts = `[ -f "$R/etc/passwd" ] || { echo "no /etc/passwd in the snapshot" >&2; exit 1; }
users=$(awk -F: '$3>=1000 && $3<65000 {print $1}' "$R/etc/passwd")
for f in passwd shadow subuid subgid; do
  [ -f "$R/etc/$f" ] || continue
  awk -F: -v OFS=: -v U="$users" 'BEGIN{n=split(U,a,"\n"); for(i=1;i<=n;i++) d[a[i]]=1} !($1 in d)' "$R/etc/$f" > "$R/etc/$f.new"
  cat "$R/etc/$f.new" > "$R/etc/$f"; rm -f "$R/etc/$f.new"
done
for f in group gshadow; do
  [ -f "$R/etc/$f" ] || continue
  # Drop the users' own groups and their membership in every other group.
  awk -F: -v OFS=: -v U="$users" 'BEGIN{n=split(U,a,"\n"); for(i=1;i<=n;i++) d[a[i]]=1}
    ($1 in d){next} {for(c=3;c<=4;c++){ if(FILENAME ~ /group$/ && FILENAME !~ /gshadow$/ && c==3) continue
      m=split($c,b,","); s=""; for(i=1;i<=m;i++) if(!(b[i] in d) && b[i]!="") s=s (s==""?"":",") b[i]; $c=s}} 1' "$R/etc/$f" > "$R/etc/$f.new"
  cat "$R/etc/$f.new" > "$R/etc/$f"; rm -f "$R/etc/$f.new"
done
[ -f "$R/etc/shadow" ] && sed -i -E 's/^([^:]+):[^:!*]+[^:]*:/\1:!:/' "$R/etc/shadow"
[ -f "$R/etc/gshadow" ] && sed -i -E 's/^([^:]+):[^:!*]+[^:]*:/\1:!:/' "$R/etc/gshadow"
# Configuration that logs one of the removed users in, or grants them rights.
for u in $users; do
  for f in "$R"/etc/sudoers.d/* "$R"/etc/doas.d/* "$R"/etc/systemd/system/getty@*.service.d/*.conf "$R"/etc/sddm.conf "$R"/etc/sddm.conf.d/* "$R"/etc/gdm/custom.conf "$R"/etc/gdm3/*.conf "$R"/etc/lightdm/lightdm.conf "$R"/etc/lightdm/lightdm.conf.d/* "$R"/etc/greetd/config.toml; do
    [ -f "$f" ] && grep -qwF -- "$u" "$f" && { echo "removed ${f#"$R"} (mentions $u)"; rm -f "$f"; }
  done
done
if grep -rlE '^[^:#]+:\$[0-9a-z]+\$' "$R/etc/shadow" "$R/etc/gshadow" 2>/dev/null; then echo "a password hash survived the reset" >&2; exit 1; fi
echo "removed accounts: $(echo $users | wc -w)"
`

// osRelease reads ID, ID_LIKE and NAME of a root.
func osRelease(root string) map[string]string {
	out := map[string]string{}
	for _, p := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		f, err := os.Open(filepath.Join(root, p))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if k, v, ok := strings.Cut(sc.Text(), "="); ok {
				if u, err := strconv.Unquote(v); err == nil {
					v = u
				}
				out[k] = strings.Trim(v, `'"`)
			}
		}
		f.Close()
		break
	}
	return out
}

// detect finds the catalog entry closest to an installed system.
func detect(root string) distro.Distro {
	osr := osRelease(root)
	alias := map[string]string{"rhel": "almalinux", "suse": "opensuse", "opensuse-tumbleweed": "opensuse", "opensuse-leap": "opensuse"}
	d := distro.Distro{ID: osr["ID"], Name: osr["NAME"], Family: "installed"}
	for _, id := range append([]string{osr["ID"]}, strings.Fields(osr["ID_LIKE"])...) {
		if a, ok := alias[id]; ok {
			id = a
		}
		if k, err := distro.Get(id, nil); err == nil {
			d.Init, d.Cmdline = k.Init, k.Cmdline
			break
		}
	}
	if d.Name == "" {
		d.Name = "unknown Linux"
	}
	exists := func(p string) bool { _, err := os.Lstat(filepath.Join(root, p)); return err == nil }
	switch {
	case exists("usr/lib/systemd/systemd") || exists("lib/systemd/systemd"):
		d.Init = distro.Systemd
	case exists("sbin/openrc") || exists("usr/sbin/openrc"):
		d.Init = distro.OpenRC
	case exists("usr/bin/runit-init") || exists("sbin/runit-init"):
		d.Init = distro.Runit
	case d.Init == "":
		d.Init = distro.SysV
	}
	return d
}

// CompileSnapshot plans an image of an installed system.
func CompileSnapshot(o SnapshotOptions, dirs Dirs) (*plan.Plan, error) {
	if o.Root == "" {
		o.Root = "/"
	}
	root, err := filepath.Abs(o.Root)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(root); err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	switch o.Mode {
	case "":
		o.Mode = SnapshotReset
	case SnapshotReset, SnapshotClone:
	default:
		return nil, fmt.Errorf("unknown snapshot mode %q (want reset or clone)", o.Mode)
	}
	d := detect(root)
	c := spec.Config{OS: spec.OS{Name: o.Name, Label: o.Label, Arch: o.Arch},
		Build: spec.Build{Distro: d.ID, Outputs: o.Outputs, Compression: o.Compression, DiskSize: o.DiskSize},
		Live:  spec.Live{Cmdline: o.Cmdline, Installer: o.Installer}}
	if o.Mode == SnapshotReset {
		c.Live.User = o.LiveUser
	} else if o.LiveUser != "" {
		return nil, fmt.Errorf("a live user only makes sense in reset mode; clone keeps the existing accounts")
	}
	if c.OS.Name == "" {
		c.OS.Name = d.Name + " snapshot"
	}
	if c.OS.Arch == "" {
		c.OS.Arch = hostArch()
	}
	if c.OS.Hostname == "" && o.Mode == SnapshotClone {
		if b, err := os.ReadFile(filepath.Join(root, "etc/hostname")); err == nil {
			c.OS.Hostname = strings.TrimSpace(string(b))
		}
	}
	c.Defaults()
	t := now()
	sum := sha256.Sum256([]byte(root + t.String()))
	x := &ctx{c: c, d: d, dirs: dirs, id: Slug(c.OS.Name), ver: t.Format("2006.01.02"), bid: hex.EncodeToString(sum[:8]), arch: c.OS.Arch,
		keepAccounts: o.Mode == SnapshotClone,
		p: &plan.Plan{Title: fmt.Sprintf("Snapshot of %s (%s, %s mode)", root, d.Name, o.Mode), Distro: d.ID, Arch: c.OS.Arch, Lock: LockFile(dirs),
			Env: map[string]string{"OS_NAME": c.OS.Name, "OS_LABEL": x11(c.OS.Label, c.OS.Name), "OS_ARCH": c.OS.Arch, "OS_DISTRO": d.ID,
				"SOURCE_DATE_EPOCH": strconv.FormatInt(t.Unix(), 10)}}}
	if root == "/" && os.Geteuid() != 0 {
		x.p.Notes = append(x.p.Notes, "capturing / needs root: files only root can read would be missing")
	}
	if o.Mode == SnapshotClone {
		x.p.Notes = append(x.p.Notes, "clone mode: the image contains your accounts, homes, keys and passwords — do not share it")
	}
	if root == "/" {
		// Boot the kernel that is known to work on this machine.
		if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			x.kernelVersion = strings.TrimSpace(string(b))
		}
	}

	ex := append([]string{}, excludeAlways...)
	if o.Mode == SnapshotReset {
		ex = append(ex, excludeReset...)
	}
	for _, e := range o.Exclude {
		if !strings.HasPrefix(e, "/") && !strings.HasPrefix(e, "*") {
			return nil, fmt.Errorf("exclude pattern %q must start with / (anchored at the captured root) or *", e)
		}
		ex = append(ex, e)
	}
	// The build's own directories must not end up inside the image.
	for _, p := range []string{dirs.Work, dirs.Out, dirs.Cache} {
		if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
			ex = append(ex, "/"+rel)
		}
	}
	exf := x.stage("exclude")
	dst := dirs.Work + "/root"
	x.p.Need(plan.Tool{Name: "unshare", Pkg: "util-linux"}, plan.Tool{Name: "rsync", Pkg: "rsync"}, plan.Tool{Name: "findmnt", Pkg: "util-linux"})
	x.p.Add(
		prepareStep(dirs),
		plan.Step{ID: "copy", Title: "Copy the system (" + o.Mode + " mode)", Where: plan.NS,
			Files: []plan.File{{Path: exf, Mode: 0o644, Data: strings.Join(ex, "\n") + "\n"}},
			Script: fmt.Sprintf(`SRC=%s; R=%s; EX=%s
mkdir -p "$R"
# Only local filesystems below the source are part of the system: other
# mounts (network shares, removable media, bind mounts of data) are skipped.
paths=("$SRC")
while read -r t fs; do
  case $t in "$SRC") continue;; esac
  rel=/${t#"$SRC"}; rel=/${rel##/}
  case $rel in /boot|/usr|/usr/*|/var|/var/*|/opt|/etc|/nix|/home|/root|/srv) ;; *) continue;; esac
  case $fs in ext[234]|btrfs|xfs|f2fs|zfs|bcachefs|jfs|vfat) paths+=("$t");; esac
done < <(findmnt -rn -o TARGET,FSTYPE -R "$SRC" 2>/dev/null || true)
need=$(rsync -anxAXH --stats --exclude-from="$EX" "$SRC/" "$R/" 2>/dev/null | awk -F: '/^Total file size/{gsub(/[^0-9]/,"",$2); print $2}')
have=$(df -B1 --output=avail "$R" | tail -n1)
echo "to copy: $(numfmt --to=iec "${need:-0}"), free: $(numfmt --to=iec "$have")"
[ "${need:-0}" -lt "$have" ] || { echo "not enough free space in $(dirname "$R") for the copy" >&2; exit 1; }
for p in "${paths[@]}"; do
  rel=${p#"$SRC"}; rel=/${rel#/}
  mkdir -p "$R$rel"
  # Patterns are anchored at the captured root, so filter through its path.
  rc=0
  if [ "$rel" = / ]; then rsync -axAXH --numeric-ids --exclude-from="$EX" "$SRC/" "$R/" || rc=$?
  else ( cd "$SRC" && rsync -axAXHR --numeric-ids --exclude-from="$EX" ".$rel/" "$R/" ) || rc=$?; fi
  # 24: a file vanished while copying, normal on a running system.
  [ $rc = 0 ] || [ $rc = 24 ] || { echo "rsync failed with $rc on $p" >&2; exit $rc; }
done
mkdir -p "$R"/{proc,sys,dev,run,tmp,var/tmp,mnt,root,home}; chmod 1777 "$R/tmp" "$R/var/tmp"; chmod 700 "$R/root"
`, q(strings.TrimSuffix(root, "/")+map[bool]string{true: "/", false: ""}[root == "/"]), q(dst), q(exf))})
	if o.Mode == SnapshotReset {
		x.p.Add(plan.Step{ID: "reset", Title: "Remove accounts and secrets", Where: plan.NS, Script: fmt.Sprintf("R=%s\n", q(dst)) + resetAccounts})
	}
	x.p.Add(plan.Step{ID: "detach", Title: "Detach from this machine's disks", Where: plan.NS,
		Script: fmt.Sprintf("R=%s\n: > \"$R/etc/fstab\"\nrm -f \"$R/etc/crypttab\"\n", q(dst))})
	x.installer(dst)
	if err := x.finalize(dst); err != nil {
		return nil, err
	}
	bootable := false
	for _, k := range c.Build.Outputs {
		bootable = bootable || k == "iso" || k == "disk"
	}
	if err := x.outputs(dst, bootable); err != nil {
		return nil, err
	}
	s := ""
	for _, a := range x.p.Artifacts {
		if o.Mode == SnapshotClone {
			s += "chmod 600 " + q(a.Path) + "\n"
		}
		if u := os.Getenv("PKEXEC_UID"); u != "" && os.Geteuid() == 0 {
			if _, err := strconv.Atoi(u); err == nil {
				s += "chown " + u + " " + q(a.Path) + " " + q(a.Path+".sha256") + "\n"
			}
		}
	}
	s += "rm -rf --one-file-system " + q(dst) + "\n"
	x.p.Add(plan.Step{ID: "handover", Title: "Clean up", Where: plan.NS, Script: s})
	return x.p, x.p.Check()
}
