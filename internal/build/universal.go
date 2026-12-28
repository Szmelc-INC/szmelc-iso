package build

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
)

//go:embed live/init
var liveInit string

var q = plan.Quote

// liveModules are loaded by the live initramfs: whatever is needed to reach
// the medium and stack the root, nothing else (udev loads the rest later).
const liveModules = "loop squashfs overlay isofs vfat nls_cp437 nls_iso8859-1 nls_utf8 ext4 " +
	"cdrom sr_mod sd_mod ata_piix ahci ata_generic pata_acpi nvme virtio_pci virtio_mmio virtio_blk virtio_scsi " +
	"usb_storage uas xhci_pci xhci_plat_hcd ehci_pci ohci_pci uhci_hcd sdhci_pci sdhci_acpi mmc_block " +
	"hv_vmbus hv_storvsc vmw_pvscsi mptspi mptsas xen_blkfront usbhid hid_generic atkbd i8042 simpledrm"

// efiName is the removable-media loader name per architecture.
var efiName = map[string]string{"x86_64": "BOOTX64.EFI", "i686": "BOOTIA32.EFI", "aarch64": "BOOTAA64.EFI",
	"riscv64": "BOOTRISCV64.EFI", "loongarch64": "BOOTLOONGARCH64.EFI"}

func (x *ctx) universal() error {
	c := x.c
	if x.d.Family == "nix" {
		return fmt.Errorf("NixOS images are built by the native builder only: set build.builder to auto or native, and outputs to [\"iso\"]")
	}
	if len(c.Pacman.LocalPackages) > 0 && x.d.Family != "pacman" {
		return fmt.Errorf("pacman.local_packages needs a pacman-based distro, not %s", x.d.ID)
	}
	root := x.dirs.Work + "/root"
	bootable := false
	for _, o := range c.Build.Outputs {
		bootable = bootable || o == "iso" || o == "disk"
	}
	kernelLayer := x.kernelLayer()
	want := c.AllPackages()
	if c.Live.Installer {
		want = append(want, installerPackages[x.d.Family]...)
	}
	steps, tools, err := distro.Bootstrap(distro.Request{ID: "base", D: x.d, Release: c.Build.Release, Arch: x.arch, Mirror: c.Build.Mirror,
		Packages: want, Exclude: c.Software.Exclude, Repos: c.AllRepos(), Kernel: bootable && kernelLayer == "",
		Root: root, Stage: x.stage("base"), Cache: x.dirs.Cache, Project: x.dirs.Project})
	if err != nil {
		return err
	}
	x.p.Need(tools...)
	x.p.Add(steps...)
	if err := x.layers(root); err != nil {
		return err
	}
	if err := x.extras(root); err != nil {
		return err
	}
	x.installer(root)
	if err := x.finalize(root); err != nil {
		return err
	}
	return x.outputs(root, bootable)
}

// extras installs snaps and flatpaks with their own native tools.
func (x *ctx) extras(root string) error {
	if s := x.c.Software.Snaps; len(s) > 0 {
		if x.d.Family != "apt" {
			return fmt.Errorf("software.snaps needs an apt-based distro with snapd, not %s", x.d.ID)
		}
		var list strings.Builder
		for _, n := range s {
			fmt.Fprintf(&list, " --snap=%s", q(n))
		}
		// snapd's own seeding: the snaps are downloaded with their store
		// assertions and installed by snapd on first boot.
		x.p.Add(plan.Step{ID: "snaps", Title: "Seed snaps", Where: plan.Chroot, Root: root, Script: `command -v snap >/dev/null || apt-get -qy install snapd
seed=/run/snap-seed; mkdir -p "$seed"
snap known --remote model series=16 model=generic-classic brand-id=generic > "$seed/model"
snap prepare-image --classic --arch "$(dpkg --print-architecture)"` + list.String() + ` "$seed/model" "$seed/image"
mkdir -p /var/lib/snapd/seed
cp -a "$seed/image/var/lib/snapd/seed/." /var/lib/snapd/seed/
ls /var/lib/snapd/seed/snaps
`})
	}
	if f := x.c.Software.Flatpaks; len(f) > 0 {
		x.p.Add(plan.Step{ID: "flatpaks", Title: "Install flatpaks", Where: plan.Chroot, Root: root, Script: flatpakScript(f)})
	}
	return nil
}

func flatpakScript(f []string) string {
	return `command -v flatpak >/dev/null || { echo 'software.flatpaks needs flatpak in the package list' >&2; exit 1; }
flatpak remote-add --system --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
flatpak install --system --noninteractive flathub ` + plan.QuoteAll(f) + "\n"
}

// finalize turns an installed root into a usable live system.
func (x *ctx) finalize(root string) error {
	ov, err := x.overlays()
	if err != nil {
		return err
	}
	if len(ov) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "R=%s\n", q(root))
		for _, f := range ov {
			if f.dir {
				fmt.Fprintf(&b, "mkdir -p \"$R\"%s\ncp -a --no-preserve=ownership %s \"$R\"%s\n", q(f.dst), q(f.src+"/."), q(f.dst+"/"))
				continue
			}
			mode := f.mode
			if mode == "" {
				mode = "0644"
			}
			fmt.Fprintf(&b, "install -D -m %s %s \"$R\"%s\n", mode, q(f.src), q(f.dst))
		}
		x.p.Add(plan.Step{ID: "files", Title: fmt.Sprintf("Copy %d overlay entries", len(ov)), Where: plan.NS, Script: b.String()})
	}

	host := x.c.OS.Hostname
	if host == "" {
		host = x.id
	}
	s := fmt.Sprintf("R=%s\necho %s > \"$R/etc/hostname\"\n", q(root), q(host))
	s += `[ -s "$R/etc/hosts" ] || printf '127.0.0.1 localhost\n::1 localhost\n' > "$R/etc/hosts"
# No identity may be shared between copies of the image.
rm -f "$R"/etc/ssh/ssh_host_*_key "$R"/etc/ssh/ssh_host_*_key.pub "$R/var/lib/dbus/machine-id" "$R/var/lib/systemd/random-seed"
if [ -L "$R/etc/fstab" ] || [ ! -e "$R/etc/fstab" ] || grep -q UNCONFIGURED "$R/etc/fstab"; then : > "$R/etc/fstab"; fi
`
	if !x.keepAccounts {
		s += "# Live media: root logs in on the console without a password (like archiso).\n[ ! -f \"$R/etc/shadow\" ] || sed -i 's/^root:[^:]*:/root::/' \"$R/etc/shadow\"\n"
	}
	switch x.d.Init {
	case distro.Systemd:
		s += ": > \"$R/etc/machine-id\"\nmkdir -p \"$R/etc/systemd/system\"\nln -sfn /dev/null \"$R/etc/systemd/system/systemd-firstboot.service\"\n"
	case distro.OpenRC:
		s += "T=" + x.serial() + "\n" + `grep -q "^$T:" "$R/etc/inittab" || echo "$T::respawn:/sbin/getty -L 115200 $T vt100" >> "$R/etc/inittab"
grep -qx "$T" "$R/etc/securetty" 2>/dev/null || echo "$T" >> "$R/etc/securetty"
[ -e "$R/etc/network/interfaces" ] || { mkdir -p "$R/etc/network"; printf 'auto lo\niface lo inet loopback\n\nauto eth0\niface eth0 inet dhcp\n' > "$R/etc/network/interfaces"; }
rl() { mkdir -p "$R/etc/runlevels/$1"; for s in $2; do [ -e "$R/etc/init.d/$s" ] && ln -sfn "/etc/init.d/$s" "$R/etc/runlevels/$1/$s"; done; return 0; }
rl sysinit "devfs dmesg mdev hwdrivers"
rl boot "modules sysctl hostname bootmisc syslog networking seedrng"
rl shutdown "mount-ro killprocs savecache"
`
	case distro.Runit:
		s += "T=" + x.serial() + "\nmkdir -p \"$R/etc/runit/runsvdir/default\"\n[ -d \"$R/etc/sv/agetty-$T\" ] && ln -sfn \"/etc/sv/agetty-$T\" \"$R/etc/runit/runsvdir/default/\" || true\n"
	}
	x.p.Add(plan.Step{ID: "finalize", Title: "Configure the live system", Where: plan.NS, Script: s})

	if err := x.services(root); err != nil {
		return err
	}
	if err := x.firstBoot(root); err != nil {
		return err
	}
	if h, err := x.hook("customize_airootfs"); err != nil {
		return err
	} else if h != "" {
		st := plan.Step{ID: "hook-customize", Title: "Run the customize_airootfs hook", Where: plan.Chroot, Root: root, Env: map[string]string{"TARGET": "/"}, Script: h}
		if strings.Contains(strings.SplitN(h, "\n", 2)[0], "bash") {
			st.Shell = "/bin/bash"
		}
		x.p.Add(st)
	}
	return x.onBuild(root, plan.NS)
}

func (x *ctx) services(root string) error {
	var b strings.Builder
	for _, s := range x.c.Software.Services {
		switch x.d.Init {
		case distro.Systemd:
			fmt.Fprintf(&b, "systemctl enable %s\n", q(s))
		case distro.OpenRC:
			fmt.Fprintf(&b, "rc-update add %s default\n", q(s))
		case distro.Runit:
			fmt.Fprintf(&b, "[ -d /etc/sv/%[1]s ] || { echo \"no such service: \"%[1]s >&2; exit 1; }\nln -sfn /etc/sv/%[1]s /etc/runit/runsvdir/default/\n", q(s))
		default:
			fmt.Fprintf(&b, "update-rc.d %s defaults\n", q(s))
		}
	}
	if u := x.c.Live.User; u != "" {
		fmt.Fprintf(&b, `u=%s
if ! id "$u" >/dev/null 2>&1; then
  if command -v useradd >/dev/null; then useradd -m -s "$(command -v bash || echo /bin/sh)" "$u"; else adduser -D "$u"; fi
fi
sed -i "s/^$u:[^:]*:/$u::/" /etc/shadow
for g in wheel sudo audio video input plugdev; do
  grep -q "^$g:" /etc/group || continue
  if command -v usermod >/dev/null; then usermod -aG "$g" "$u"; else addgroup "$u" "$g"; fi
done
`, q(u))
	}
	if x.c.Live.Autologin {
		u := x.c.Live.User
		if u == "" {
			u = "root"
		}
		if x.d.Init != distro.Systemd {
			return fmt.Errorf("live.autologin is only implemented for systemd distros, not %s", x.d.ID)
		}
		fmt.Fprintf(&b, "mkdir -p /etc/systemd/system/getty@tty1.service.d\nprintf '[Service]\\nExecStart=\\nExecStart=-/sbin/agetty --noreset --noclear --autologin %%s - ${TERM}\\n' %s > /etc/systemd/system/getty@tty1.service.d/autologin.conf\n", q(u))
	}
	if b.Len() > 0 {
		x.p.Add(plan.Step{ID: "services", Title: "Set up users and services", Where: plan.Chroot, Root: root, Script: b.String()})
	}
	return nil
}

func (x *ctx) firstBoot(root string) error {
	h, err := x.hook("on_first_boot")
	if err != nil || h == "" {
		return err
	}
	f, u := x.stage("first-boot"), x.stage("first-boot.unit")
	st := plan.Step{ID: "first-boot", Title: "Install the on_first_boot hook", Where: plan.NS,
		Files:  []plan.File{{Path: f, Mode: 0o755, Data: firstBootScript(x.p.Env, h)}},
		Script: fmt.Sprintf("R=%s\ninstall -Dm755 %s \"$R/usr/lib/szmelc/first-boot\"\n", q(root), q(f))}
	switch x.d.Init {
	case distro.Systemd:
		st.Files = append(st.Files, plan.File{Path: u, Mode: 0o644, Data: firstBootUnit})
		st.Script += fmt.Sprintf("install -Dm644 %s \"$R/etc/systemd/system/szmelc-first-boot.service\"\nmkdir -p \"$R/etc/systemd/system/multi-user.target.wants\"\nln -sfn ../szmelc-first-boot.service \"$R/etc/systemd/system/multi-user.target.wants/\"\n", q(u))
	case distro.OpenRC:
		st.Script += "mkdir -p \"$R/etc/local.d\" \"$R/etc/runlevels/default\"\nprintf '#!/bin/sh\\n[ -e /var/lib/szmelc/first-boot-done ] || /usr/lib/szmelc/first-boot\\n' > \"$R/etc/local.d/szmelc.start\"\nchmod 755 \"$R/etc/local.d/szmelc.start\"\nln -sfn /etc/init.d/local \"$R/etc/runlevels/default/local\"\n"
	default:
		st.Script += "touch \"$R/etc/rc.local\"; chmod 755 \"$R/etc/rc.local\"\necho '[ -e /var/lib/szmelc/first-boot-done ] || /usr/lib/szmelc/first-boot &' >> \"$R/etc/rc.local\"\n"
	}
	x.p.Add(st)
	return nil
}

// kernelStep extracts kernel + generic initramfs from root into dir.
func (x *ctx) kernelStep(root, dir string) {
	init := x.stage("live-init")
	x.p.Need(plan.Tool{Name: "modprobe", Pkg: "kmod"}, plan.Tool{Name: "cpio", Pkg: "cpio"}, plan.Tool{Name: "zstd", Pkg: "zstd"})
	bb := "cp \"$(command -v busybox)\" \"$I/bin/busybox\"\n"
	if x.arch == hostArch() {
		x.p.Need(plan.Tool{Name: "busybox", Pkg: "busybox", Why: "static shell of the live initramfs"})
	} else {
		a, _ := mustDistro("alpine").ArchName(x.arch)
		x.p.Need(plan.Tool{Name: "apk", Pkg: "apk-tools", Why: "fetches a static busybox for the target architecture"})
		bb = fmt.Sprintf("B=%s; mkdir -p \"$B/etc/apk/keys\"; cp %s \"$B/etc/apk/keys/\"\napk --root \"$B\" --arch %s --initdb --keys-dir \"$B/etc/apk/keys\" -X https://dl-cdn.alpinelinux.org/alpine/latest-stable/main --no-scripts --no-progress add busybox-static\ncp \"$B/bin/busybox.static\" \"$I/bin/busybox\"\n",
			q(x.stage("busybox")), mustDistro("alpine").Keys, a)
	}
	x.p.Add(plan.Step{ID: "kernel", Title: "Build the live initramfs", Where: plan.NS,
		Files: []plan.File{{Path: init, Mode: 0o755, Data: liveInit}},
		Script: fmt.Sprintf(`R=%s; OUT=%s; I=%s
M=$R/usr/lib/modules; [ -d "$M" ] || M=$R/lib/modules
KV=%s
[ -n "$KV" ] && [ -d "$M/$KV" ] || KV=$(ls "$M" 2>/dev/null | sort -V | tail -n1)
[ -n "$KV" ] || { echo "no kernel modules in the root: is a kernel package installed?" >&2; exit 1; }
K=
for k in "$M/$KV/vmlinuz" "$R/boot/vmlinuz-$KV" "$R/boot/vmlinux-$KV" "$R/boot/Image-$KV" "$R"/boot/vmlinuz-* "$R"/boot/vmlinux-*; do
  [ -e "$k" ] || [ -L "$k" ] || continue
  k=$(realpath -m "$k"); [ -f "$k" ] && { K=$k; break; }
done
[ -n "$K" ] || { echo "no kernel image found for $KV" >&2; exit 1; }
rm -rf "$I"; mkdir -p "$I/bin" "$I/modules" "$OUT"
%sinstall -m755 %s "$I/init"
[ -e "$M/$KV/modules.dep" ] || depmod -b "$R" "$KV"
for m in %s; do modprobe -d "$R" -S "$KV" --show-depends "$m" 2>/dev/null || true; done |
  awk '$1=="insmod" && !seen[$2]++ {print $2}' | while read -r f; do
    b=${f##*/}; b=${b%%%%.ko*}.ko
    case $f in *.gz) gzip -dc "$f";; *.xz) xz -dc "$f";; *.zst) zstd -dcq "$f";; *) cat "$f";; esac > "$I/modules/$b"
    echo "$b"
  done > "$I/modules/order"
( cd "$I" && find . -print0 | LC_ALL=C sort -z | cpio --null -o -H newc --quiet --reproducible -R 0:0 ) | zstd -q -10 -T0 > "$OUT/initramfs"
if [ "$(head -c 8 "$K" | tail -c 4 | tr -d '\0')" = zimg ]; then
  # EFI zboot wrapper (arm64, riscv64, loongarch64): boot loaders want the
  # plain Image. Offset, size and compression are in its header.
  off=$(od -An -tu4 -j8 -N4 "$K" | tr -d ' '); len=$(od -An -tu4 -j12 -N4 "$K" | tr -d ' ')
  c=$(dd if="$K" bs=1 skip=24 count=8 status=none | tr -d '\0')
  case $c in gzip) d=(gzip -dc);; zstd*) d=(zstd -dcq);; xzkern|xz) d=(xz -dc);; lzma) d=(xz --format=lzma -dc);; *) echo "unknown zboot compression: $c" >&2; exit 1;; esac
  tail -c +$((off+1)) "$K" | head -c "$len" | "${d[@]}" > "$OUT/vmlinuz"
else
  cp "$K" "$OUT/vmlinuz"
fi
chmod 644 "$OUT/vmlinuz"
echo "kernel $KV, $(wc -l < "$I/modules/order") modules, initramfs $(du -h "$OUT/initramfs" | cut -f1)"
`, q(root), q(dir), q(x.dirs.Work+"/initramfs"), q(x.kernelVersion), bb, q(init), liveModules)})
}

func mustDistro(id string) distro.Distro { d, _ := distro.Get(id, nil); return d }

// serial is the first serial port of the architecture's usual machines.
func (x *ctx) serial() string {
	if x.arch == "aarch64" {
		return "ttyAMA0"
	}
	return "ttyS0"
}

func (x *ctx) cmdline() string {
	cl := append([]string{}, x.d.Cmdline...)
	cl = append(cl, x.c.Live.Cmdline...)
	con := "console=" + x.serial() + ",115200 console=tty0"
	return strings.TrimSpace(con + " " + strings.Join(cl, " "))
}

// squash compresses root into file.
func (x *ctx) squashScript(root, file string) string {
	comp := map[string]string{"zstd": "-comp zstd -Xcompression-level 15", "xz": "-comp xz", "gzip": "-comp gzip", "lz4": "-comp lz4"}[x.c.Build.Compression]
	x.p.Need(plan.Tool{Name: "mksquashfs", Pkg: "squashfs-tools"})
	return fmt.Sprintf("mkdir -p \"$(dirname %[2]s)\"\nmksquashfs %[1]s %[2]s -noappend -b 1M %[3]s -quiet -no-progress -wildcards -e 'proc/*' 'sys/*' 'dev/*' 'run/*' 'tmp/*' 'var/tmp/*'\n", q(root), q(file), comp)
}

func (x *ctx) boots() (bios, uefi bool) {
	for _, b := range x.c.OS.Bootmodes {
		bios = bios || strings.HasPrefix(b, "bios")
		uefi = uefi || strings.HasPrefix(b, "uefi")
	}
	if !bios && !uefi {
		bios, uefi = true, true
	}
	if x.arch != "x86_64" && x.arch != "i686" {
		bios, uefi = false, true
	}
	return
}

func (x *ctx) outputs(root string, bootable bool) error {
	kroot := root
	if l := x.kernelLayer(); l != "" {
		kroot = x.layerRoot(l)
	}
	boot := x.dirs.Work + "/boot"
	if bootable {
		if efiName[x.arch] == "" {
			return fmt.Errorf("no boot loader for %s: only tar, squashfs and oci outputs are possible", x.arch)
		}
		x.kernelStep(kroot, boot)
	}
	var made []string
	for _, o := range x.c.Build.Outputs {
		switch o {
		case "iso":
			made = append(made, x.iso(root, boot))
		case "disk":
			made = append(made, x.disk(root, boot))
		case "squashfs":
			f := x.artifact("squashfs", ".rootfs.squashfs")
			x.p.Add(plan.Step{ID: "squashfs", Title: "Pack the squashfs image", Where: plan.NS, Script: x.squashScript(root, f)})
			made = append(made, f)
		case "tar":
			f := x.artifact("tar", ".rootfs.tar.zst")
			x.p.Add(plan.Step{ID: "tar", Title: "Pack the root tarball", Where: plan.NS, Script: fmt.Sprintf("%s | zstd -q -T0 -10 -f -o %s\n", tarCmd(root), q(f))})
			made = append(made, f)
		case "oci":
			made = append(made, x.oci(root))
		default:
			return fmt.Errorf("unknown output %q (want iso, tar, squashfs, disk or oci)", o)
		}
	}
	x.checksum(made...)
	return nil
}

func tarCmd(root string) string {
	return fmt.Sprintf("tar -C %s --numeric-owner --xattrs --xattrs-include='*' --acls --sort=name --exclude='./proc/*' --exclude='./sys/*' --exclude='./dev/*' --exclude='./run/*' --exclude='./tmp/*' -cf - .", q(root))
}

func (x *ctx) iso(root, boot string) string {
	out := x.artifact("iso", ".iso")
	g := x.dirs.Work + "/iso"
	bios, uefi := x.boots()
	x.p.Need(plan.Tool{Name: "xorriso", Pkg: "libisoburn"}, plan.Tool{Name: "limine", Pkg: "limine"})
	x.p.Add(plan.Step{ID: "iso-root", Title: "Compress the root filesystem", Where: plan.NS, Script: x.squashScript(root, g+"/live/rootfs.squashfs")})
	base := "szmelc.id=" + x.bid + " " + x.cmdline()
	entry := func(name, extra string) string {
		return fmt.Sprintf("/%s\n    protocol: linux\n    path: boot():/boot/vmlinuz\n    module_path: boot():/boot/initramfs\n    cmdline: %s\n\n", name, strings.TrimSpace(base+" "+extra))
	}
	name := strings.NewReplacer("\n", " ", "/", "-").Replace(x.c.OS.Name)
	conf := "timeout: 3\nserial: yes\n\n" + entry(name, "") + entry(name+" (copy to RAM)", "szmelc.toram") + entry("Rescue shell (initramfs)", "szmelc.break")
	cf := x.stage("limine.conf")
	s := fmt.Sprintf("G=%s; L=/usr/share/limine\nmkdir -p \"$G/boot/limine\" \"$G/EFI/BOOT\"\ncp %s %s \"$G/boot/\"\ncp %s \"$G/boot/limine/limine.conf\"\necho %s > \"$G/live/id\"\nrm -f %s\n",
		q(g), q(boot+"/vmlinuz"), q(boot+"/initramfs"), q(cf), q(x.bid), q(out))
	args := "xorriso -as mkisofs -quiet -iso-level 3 -R -r -J -V " + q(x.p.Env["OS_LABEL"])
	if bios {
		s += "cp $L/limine-bios.sys $L/limine-bios-cd.bin \"$G/boot/limine/\"\n"
		args += " -b boot/limine/limine-bios-cd.bin -no-emul-boot -boot-load-size 4 -boot-info-table"
	}
	if uefi {
		s += "cp $L/limine-uefi-cd.bin \"$G/boot/limine/\"\ncp $L/" + efiName[x.arch] + " \"$G/EFI/BOOT/\"\n"
		args += " --efi-boot boot/limine/limine-uefi-cd.bin -efi-boot-part --efi-boot-image --protective-msdos-label"
	}
	s += args + " \"$G\" -o " + q(out) + "\n"
	if bios {
		s += "limine bios-install " + q(out) + "\n"
	}
	x.p.Add(plan.Step{ID: "iso", Title: "Assemble the ISO", Where: plan.NS, Files: []plan.File{{Path: cf, Mode: 0o644, Data: conf}}, Script: s})
	return out
}

// disk builds a GPT image: BIOS boot area + ESP with the kernel + ext4 root.
// Everything is done on plain files, so no loop devices or root are needed.
func (x *ctx) disk(root, boot string) string {
	out := x.artifact("disk", ".img")
	uuid := fmt.Sprintf("%s-%s-4%s-8%s-%s0000", x.bid[:8], x.bid[8:12], x.bid[12:15], x.bid[13:16], x.bid[:8])
	conf := fmt.Sprintf("timeout: 3\nserial: yes\n\n/%s\n    protocol: linux\n    path: boot():/vmlinuz\n    module_path: boot():/initramfs\n    cmdline: szmelc.root=%s rw %s\n",
		strings.NewReplacer("\n", " ", "/", "-").Replace(x.c.OS.Name), uuid, x.cmdline())
	cf := x.stage("limine-disk.conf")
	bios, _ := x.boots()
	x.p.Need(plan.Tool{Name: "sfdisk", Pkg: "util-linux"}, plan.Tool{Name: "mkfs.ext4", Pkg: "e2fsprogs"}, plan.Tool{Name: "mkfs.vfat", Pkg: "dosfstools"},
		plan.Tool{Name: "mcopy", Pkg: "mtools"}, plan.Tool{Name: "limine", Pkg: "limine"})
	s := fmt.Sprintf(`R=%s; OUT=%s; W=%s; L=/usr/share/limine
rm -f "$OUT" "$W/esp.img" "$W/root.img"
truncate -s %s "$OUT"
sfdisk -q "$OUT" <<'PARTS'
label: gpt
start=1MiB, size=1MiB, type=21686148-6449-6E6F-744E-656564454649
start=2MiB, size=512MiB, type=uefi
start=514MiB, type=linux
PARTS
truncate -s 512M "$W/esp.img"; mkfs.vfat -F32 -n SZMELC_ESP "$W/esp.img" >/dev/null
export MTOOLS_SKIP_CHECK=1
mmd -i "$W/esp.img" ::/EFI ::/EFI/BOOT ::/limine
mcopy -i "$W/esp.img" "$L/%s" ::/EFI/BOOT/
mcopy -i "$W/esp.img" %s %s ::/
mcopy -i "$W/esp.img" %s ::/limine/limine.conf
mcopy -i "$W/esp.img" "$L/limine-bios.sys" ::/limine/
total=$(stat -c %%s "$OUT"); rs=$(( total - 514*1048576 - 1048576 ))
rm -rf "$R"/proc/* "$R"/sys/* "$R"/dev/* "$R"/run/* "$R"/tmp/* 2>/dev/null || true
truncate -s $rs "$W/root.img"
mkfs.ext4 -q -F -L szmelc-root -U %s -d "$R" "$W/root.img"
dd if="$W/esp.img" of="$OUT" bs=1M seek=2 conv=notrunc,sparse status=none
dd if="$W/root.img" of="$OUT" bs=1M seek=514 conv=notrunc,sparse status=none
rm -f "$W/esp.img" "$W/root.img"
`, q(root), q(out), q(x.dirs.Work), q(x.c.Build.DiskSize), efiName[x.arch], q(boot+"/vmlinuz"), q(boot+"/initramfs"), q(cf), uuid)
	if bios {
		s += "limine bios-install \"$OUT\" 1\n"
	}
	x.p.Add(plan.Step{ID: "disk", Title: "Assemble the disk image", Where: plan.NS, Files: []plan.File{{Path: cf, Mode: 0o644, Data: conf}}, Script: s})
	return out
}

// oci writes an OCI image layout archive (podman/docker load it directly).
func (x *ctx) oci(root string) string {
	out := x.artifact("oci", ".oci.tar")
	a := map[string]string{"x86_64": "amd64", "aarch64": "arm64", "i686": "386", "armv7": "arm"}[x.arch]
	if a == "" {
		a = x.arch
	}
	x.p.Add(plan.Step{ID: "oci", Title: "Pack the OCI container image", Where: plan.NS, Script: fmt.Sprintf(`D=%s; B=$D/blobs/sha256; rm -rf "$D"; mkdir -p "$B"
%s > "$D/layer.tar"
diff=$(sha256sum "$D/layer.tar" | cut -d' ' -f1)
gzip -n "$D/layer.tar"
put() { local h; h=$(sha256sum "$1" | cut -d' ' -f1); stat -c %%s "$1"; mv "$1" "$B/$h"; echo "$h"; }
{ read -r ls; read -r lh; } < <(put "$D/layer.tar.gz")
printf '{"architecture":"%s","os":"linux","config":{"Cmd":["/bin/sh"],"Env":["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]},"rootfs":{"type":"layers","diff_ids":["sha256:%%s"]}}' "$diff" > "$D/config"
{ read -r cs; read -r ch; } < <(put "$D/config")
printf '{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":"sha256:%%s","size":%%s},"layers":[{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":"sha256:%%s","size":%%s}]}' "$ch" "$cs" "$lh" "$ls" > "$D/manifest"
{ read -r ms; read -r mh; } < <(put "$D/manifest")
printf '{"imageLayoutVersion":"1.0.0"}' > "$D/oci-layout"
printf '{"schemaVersion":2,"manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"sha256:%%s","size":%%s,"annotations":{"org.opencontainers.image.ref.name":"%s:%s"}}]}' "$mh" "$ms" > "$D/index.json"
tar -C "$D" --owner=0 --group=0 --sort=name -cf %s oci-layout index.json blobs
`, q(x.dirs.Work+"/oci"), tarCmd(root), a, x.id, Slug(x.ver), q(out))})
	return out
}
