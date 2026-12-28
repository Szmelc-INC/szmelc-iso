package build

import (
	_ "embed"
	"fmt"

	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
)

//go:embed live/szmelcinstall
var installerScript string

// installerPackages are the programs szmelcinstall uses, per package manager.
var installerPackages = map[string][]string{
	"pacman": {"util-linux", "e2fsprogs", "dosfstools"},
	"apk":    {"sfdisk", "e2fsprogs", "dosfstools", "coreutils"},
	"dnf":    {"util-linux", "e2fsprogs", "dosfstools"},
	"zypper": {"util-linux", "e2fsprogs", "dosfstools"},
	"apt":    {"fdisk", "e2fsprogs", "dosfstools"},
	"xbps":   {"util-linux", "e2fsprogs", "dosfstools"},
}

// installer puts szmelcinstall into the image. The BIOS boot code is prepared
// here, on a throw-away disk with the layout the installer creates, because
// the limine program of this host need not run inside the target system.
func (x *ctx) installer(root string) {
	if !x.c.Live.Installer {
		return
	}
	f := x.stage("szmelcinstall")
	s := fmt.Sprintf("R=%s\ninstall -Dm755 %s \"$R/usr/local/bin/szmelcinstall\"\n", q(root), q(f))
	if bios, _ := x.boots(); bios {
		x.p.Need(plan.Tool{Name: "limine", Pkg: "limine"}, plan.Tool{Name: "sfdisk", Pkg: "util-linux"})
		s += fmt.Sprintf(`D=%s; truncate -s 4M "$D"
printf 'label: gpt\nstart=1MiB, size=1MiB, type=21686148-6449-6E6F-744E-656564454649\n' | sfdisk -q "$D"
limine bios-install "$D" 1
mkdir -p "$R/usr/lib/szmelc"
dd if="$D" of="$R/usr/lib/szmelc/bios-mbr.bin" bs=440 count=1 status=none
dd if="$D" of="$R/usr/lib/szmelc/bios-boot.bin" bs=1M skip=1 count=1 status=none
`, q(x.stage("bios-template.img")))
	}
	x.p.Add(plan.Step{ID: "installer", Title: "Add szmelcinstall", Where: plan.NS,
		Files: []plan.File{{Path: f, Mode: 0o755, Data: installerScript}}, Script: s})
}
