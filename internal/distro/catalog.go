package distro

import "github.com/sernik77/szmelc-iso/internal/spec"

const keyDir = "/usr/share/distribution-gpg-keys/"

var debArches = map[string]string{"x86_64": "amd64", "aarch64": "arm64", "riscv64": "riscv64", "i686": "i386", "armv7": "armhf"}

var elBase = []string{"bash", "coreutils", "systemd", "systemd-udev", "util-linux", "passwd", "shadow-utils", "dnf", "NetworkManager", "iproute", "kbd"}

// catalog lists the built-in distributions in the order they are presented.
var catalog = []Distro{
	{ID: "arch", Name: "Arch Linux", Family: "pacman", Release: "rolling", Releases: "rolling", Init: Systemd,
		Mirror: "https://geo.mirror.pkgbuild.com", Arches: map[string]string{"x86_64": "x86_64"},
		Base: []string{"base"}, Kernel: []string{"linux"}, KernelRe: "linux",
		Note: "default: ISOs are built by mkarchiso"},
	{ID: "nixos", Name: "NixOS", Family: "nix", Release: "nixos-26.11", Releases: "nixos-26.11, nixos-unstable", Init: Systemd,
		Mirror: "https://channels.nixos.org", Arches: both,
		Note: "ISOs are built by NixOS' own isoImage module, in a private store"},
	{ID: "alpine", Name: "Alpine Linux", Family: "apk", Release: "latest-stable", Releases: "latest-stable, edge, v3.25", Init: OpenRC,
		Mirror:   "https://dl-cdn.alpinelinux.org/alpine",
		Arches:   map[string]string{"x86_64": "x86_64", "aarch64": "aarch64", "riscv64": "riscv64", "loongarch64": "loongarch64", "i686": "x86", "armv7": "armv7"},
		Base:     []string{"alpine-base", "openrc"},
		Kernel:   []string{"linux-lts"},
		KernelRe: "linux-lts linux-virt linux-stable linux-edge",
		Keys:     keyDir + "alpine-linux/*.rsa.pub",
		Repos:    []spec.Repo{{Name: "main", Server: "{mirror}/{release}/main"}, {Name: "community", Server: "{mirror}/{release}/community"}}},
	{ID: "fedora", Name: "Fedora", Family: "dnf", Release: "45", Releases: "44, 45, rawhide", Init: Systemd,
		Mirror: "https://dl.fedoraproject.org/pub/fedora/linux", Arches: both,
		Base:   []string{"fedora-release", "bash", "coreutils", "systemd", "systemd-udev", "util-linux", "passwd", "shadow-utils", "dnf5", "NetworkManager", "iproute", "kbd"},
		Kernel: []string{"kernel-core", "kernel-modules"}, KernelRe: "kernel",
		Keys: keyDir + "fedora/RPM-GPG-KEY-fedora-{release}-primary",
		Repos: []spec.Repo{
			{Name: "fedora", Server: "{mirror}/releases/{release}/Everything/{arch}/os/"},
			{Name: "updates", Server: "{mirror}/updates/{release}/Everything/{arch}/"}},
		Cmdline: []string{"selinux=0"}},
	{ID: "almalinux", Name: "AlmaLinux", Family: "dnf", Release: "10", Releases: "9, 10", Init: Systemd,
		Mirror: "https://repo.almalinux.org/almalinux", Arches: both,
		Base: append([]string{"almalinux-release"}, elBase...), Kernel: []string{"kernel-core", "kernel-modules"}, KernelRe: "kernel",
		Keys: keyDir + "alma/RPM-GPG-KEY-AlmaLinux-{release}", Repos: elRepos, Cmdline: []string{"selinux=0"}},
	{ID: "rocky", Name: "Rocky Linux", Family: "dnf", Release: "10", Releases: "9, 10", Init: Systemd,
		Mirror: "https://dl.rockylinux.org/pub/rocky", Arches: both,
		Base: append([]string{"rocky-release"}, elBase...), Kernel: []string{"kernel-core", "kernel-modules"}, KernelRe: "kernel",
		Keys: keyDir + "rocky/RPM-GPG-KEY-Rocky-{release}", Repos: elRepos, Cmdline: []string{"selinux=0"}},
	{ID: "centos", Name: "CentOS Stream", Family: "dnf", Release: "10-stream", Releases: "9-stream, 10-stream", Init: Systemd,
		Mirror: "https://mirror.stream.centos.org", Arches: both,
		Base: append([]string{"centos-stream-release"}, elBase...), Kernel: []string{"kernel-core", "kernel-modules"}, KernelRe: "kernel",
		Keys: keyDir + "centos/RPM-GPG-KEY-CentOS-Official*", Repos: elRepos, Cmdline: []string{"selinux=0"}},
	{ID: "debian", Name: "Debian", Family: "apt", Release: "trixie", Releases: "bookworm, trixie, forky, sid", Init: Systemd,
		Mirror: "https://deb.debian.org/debian", Arches: debArches,
		Base:   []string{"systemd-sysv", "dbus", "udev", "kmod", "iproute2", "ifupdown", "isc-dhcp-client", "ca-certificates"},
		Kernel: []string{"linux-image-{arch}"}, KernelRe: "linux-image",
		Keys:  "/usr/share/keyrings/debian-archive-keyring.gpg",
		Repos: []spec.Repo{{Name: "debian", Server: "{mirror}", Suite: "{release}", Components: []string{"main", "contrib", "non-free", "non-free-firmware"}}}},
	{ID: "ubuntu", Name: "Ubuntu", Family: "apt", Release: "resolute", Releases: "noble, resolute, stonking", Init: Systemd,
		Mirror: "https://archive.ubuntu.com/ubuntu", Arches: map[string]string{"x86_64": "amd64"},
		Base:   []string{"systemd-sysv", "dbus", "udev", "kmod", "iproute2", "netplan.io", "ca-certificates"},
		Kernel: []string{"linux-image-generic"}, KernelRe: "linux-image linux-generic linux-virtual",
		Keys:  "/usr/share/keyrings/ubuntu-archive-keyring.gpg",
		Repos: []spec.Repo{{Name: "ubuntu", Server: "{mirror}", Suite: "{release}", Components: []string{"main", "restricted", "universe", "multiverse"}}}},
	{ID: "opensuse", Name: "openSUSE Tumbleweed", Family: "zypper", Release: "tumbleweed", Releases: "tumbleweed", Init: Systemd,
		Mirror: "https://download.opensuse.org", Arches: map[string]string{"x86_64": "x86_64"},
		Base:   []string{"openSUSE-release", "bash", "coreutils", "systemd", "udev", "util-linux-systemd", "shadow", "zypper", "rpm", "NetworkManager", "iproute2", "kbd"},
		Kernel: []string{"kernel-default-base"}, KernelRe: "kernel",
		Keys:    keyDir + "opensuse/RPM-GPG-KEY-openSUSE-Tumbleweed",
		Repos:   []spec.Repo{{Name: "oss", Server: "{mirror}/tumbleweed/repo/oss/"}},
		Cmdline: []string{"selinux=0"}},
	{ID: "void", Name: "Void Linux", Family: "xbps", Release: "current", Releases: "current", Init: Runit,
		Mirror: "https://repo-default.voidlinux.org", Arches: both,
		Base: []string{"base-system"}, Kernel: []string{"linux"}, KernelRe: "linux",
		Repos: []spec.Repo{{Name: "main", Server: "{mirror}/current"}},
		Note:  "needs the xbps tools on the host (AUR: xbps)"},
}

var elRepos = []spec.Repo{
	{Name: "baseos", Server: "{mirror}/{release}/BaseOS/{arch}/os/"},
	{Name: "appstream", Server: "{mirror}/{release}/AppStream/{arch}/os/"},
}
