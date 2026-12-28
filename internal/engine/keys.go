package engine

// The key registry: one table that says, for every config key, what type it
// is, what it means, and which values are legal. It is the single source the
// edit API (type coercion), the validator (enum checks), the TUI (which
// editor to open, what help to show) and `szmelc-iso config keys` read.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Kind is the value shape of a key.
type Kind string

const (
	KindString    Kind = "string"    // one-line string
	KindText      Kind = "text"      // multiline string or a path to a script
	KindEnum      Kind = "enum"      // one of Choices
	KindList      Kind = "list"      // array of strings
	KindMulti     Kind = "multi"     // array of strings drawn from Choices
	KindRepos     Kind = "repos"     // array of {name, server}
	KindFiles     Kind = "files"     // array-of-tables {src, dst, mode}
	KindLayers    Kind = "layers"    // array-of-tables, see spec.Layer
	KindBool      Kind = "bool"      // true | false
	KindOpen      Kind = "open"      // free-form table, edited as text
	KindHookTable Kind = "hooktable" // table of name -> KindText
)

// KeyInfo describes one config key.
type KeyInfo struct {
	Key        string            `json:"key"`
	Kind       Kind              `json:"kind"`
	Title      string            `json:"title"`
	Help       string            `json:"help"`
	Example    string            `json:"example,omitempty"`
	Choices    []string          `json:"choices,omitempty"`
	Deprecated map[string]string `json:"deprecated,omitempty"` // old value -> replacement
	Required   bool              `json:"required,omitempty"`
}

// Bootmodes archiso (v70+) understands. The dotted legacy names still work but
// mkarchiso rewrites them and warns, so the validator flags them yellow.
var (
	Bootmodes          = []string{"bios.syslinux", "uefi.systemd-boot", "uefi.grub"}
	deprecatedBootmode = map[string]string{
		"bios.syslinux.mbr":               "bios.syslinux",
		"bios.syslinux.eltorito":          "bios.syslinux",
		"uefi-x64.systemd-boot.esp":       "uefi.systemd-boot",
		"uefi-x64.systemd-boot.eltorito":  "uefi.systemd-boot",
		"uefi-ia32.systemd-boot.esp":      "uefi.systemd-boot",
		"uefi-ia32.systemd-boot.eltorito": "uefi.systemd-boot",
		"uefi-x64.grub.esp":               "uefi.grub",
		"uefi-x64.grub.eltorito":          "uefi.grub",
		"uefi-ia32.grub.esp":              "uefi.grub",
		"uefi-ia32.grub.eltorito":         "uefi.grub",
	}
)

// KnownHooks are the hook names the build pipeline runs. Other names are
// accepted (and exported) but never executed, which the validator flags.
var KnownHooks = []string{"customize_airootfs", "on_build", "on_first_boot"}

var registry = []KeyInfo{
	{Key: "os.name", Kind: KindString, Required: true, Title: "OS name",
		Help:    "Human-readable distribution name. Used in the ISO file name (lower-cased) and exported to hooks as $OS_NAME.",
		Example: `name = "SzmelcOS"`},
	{Key: "os.label", Kind: KindString, Title: "ISO volume label",
		Help:    "Filesystem label of the ISO (iso_label). At most 11 characters; upper-case A-Z, 0-9 and _ are safest. Defaults to the upper-cased name.",
		Example: `label = "SZMELC"`},
	{Key: "os.edition", Kind: KindString, Title: "Edition",
		Help:    "Free-form edition tag (base, desktop, server…). Exported to hooks as $OS_EDITION.",
		Example: `edition = "base"`},
	{Key: "os.arch", Kind: KindEnum, Required: true, Title: "Architecture",
		Help:    "Target CPU architecture. Which ones exist depends on the distro (szmelc-iso distros). Foreign architectures are built through qemu-user binfmt handlers.",
		Choices: spec.Arches, Example: `arch = "x86_64"`},
	{Key: "os.bootmodes", Kind: KindMulti, Title: "Boot modes",
		Help:    "How the ISO boots. bios.syslinux = legacy BIOS; uefi.systemd-boot = UEFI (default for releng); uefi.grub = UEFI via GRUB (also supports Secure-Boot shims). Pick at least one BIOS and one UEFI mode for widest compatibility.",
		Choices: Bootmodes, Deprecated: deprecatedBootmode,
		Example: `bootmodes = ["bios.syslinux", "uefi.systemd-boot"]`},
	{Key: "os.version", Kind: KindString, Title: "Version",
		Help: "Version in the image file name. Default: today's date.", Example: `version = "1.0"`},
	{Key: "os.hostname", Kind: KindString, Title: "Hostname",
		Help: "Host name of the live system. Default: derived from the name.", Example: `hostname = "szmelc"`},
	{Key: "build.distro", Kind: KindEnum, Title: "Base distribution",
		Help:    "The system the image is built from, installed with its own package manager on this host. Default: arch. Your own definitions in [distros.<id>] are accepted too.",
		Choices: distro.IDs(), Example: `distro = "alpine"`},
	{Key: "build.release", Kind: KindString, Title: "Release",
		Help: "Distribution release, e.g. trixie, 45, latest-stable. Default: the current one (szmelc-iso distros).", Example: `release = "trixie"`},
	{Key: "build.mirror", Kind: KindString, Title: "Mirror",
		Help: "Package mirror to use instead of the distribution's default.", Example: `mirror = "https://ftp.icm.edu.pl/pub/Linux/debian"`},
	{Key: "build.outputs", Kind: KindMulti, Title: "Outputs",
		Help:    "What to produce: iso (live medium), disk (raw image that boots and persists), tar and squashfs (root filesystem), oci (container image).",
		Choices: spec.Outputs, Example: `outputs = ["iso", "oci"]`},
	{Key: "build.builder", Kind: KindEnum, Title: "Builder",
		Help:    "native = the distribution's own image tool (mkarchiso, NixOS isoImage); universal = szmelc-iso's live initramfs and Limine, for every distro and output; auto picks native when it can do what the config asks.",
		Choices: spec.Builders, Example: `builder = "auto"`},
	{Key: "build.executor", Kind: KindEnum, Title: "Where it runs",
		Help:    "host = with this machine's own tools; podman = the same steps in a container that has them; auto = the host, and podman only when tools are missing.",
		Choices: spec.Executors, Example: `executor = "auto"`},
	{Key: "build.compression", Kind: KindEnum, Title: "Compression",
		Help:    "Root image compression: zstd (fast, default), xz (smallest), lz4 (fastest boot), gzip.",
		Choices: spec.Compressions, Example: `compression = "zstd"`},
	{Key: "build.disk_size", Kind: KindString, Title: "Disk size",
		Help: "Size of the disk output, e.g. 8G (default).", Example: `disk_size = "16G"`},
	{Key: "software.packages", Kind: KindList, Title: "Packages",
		Help: "Packages by the distribution's own names; for NixOS, nixpkgs attributes. On Arch this is the same list as pacman.packages.", Example: `packages = ["htop", "vim"]`},
	{Key: "software.exclude", Kind: KindList, Title: "Excluded packages",
		Help: "Packages to leave out, even when they are part of the default set.", Example: `exclude = ["nano"]`},
	{Key: "software.services", Kind: KindList, Title: "Services",
		Help: "Services enabled at boot (systemd units, OpenRC or runit services; NixOS: services.<name>.enable).", Example: `services = ["sshd"]`},
	{Key: "software.repos", Kind: KindRepos, Title: "Extra repositories",
		Help:    "Additional repositories in the distribution's own format. key = path to the signing key; suite and components are for APT. Unsigned repositories need sig = \"never\".",
		Example: `repos = [ { name = "docker", server = "https://download.docker.com/linux/debian", suite = "trixie", components = ["stable"], key = "keys/docker.asc" } ]`},
	{Key: "software.snaps", Kind: KindList, Title: "Snaps",
		Help: "Snaps seeded into the image, installed by snapd on first boot. Needs an APT-based distro.", Example: `snaps = ["hello-world"]`},
	{Key: "software.flatpaks", Kind: KindList, Title: "Flatpaks",
		Help: "Flathub applications installed system-wide. Needs flatpak in software.packages.", Example: `flatpaks = ["org.videolan.VLC"]`},
	{Key: "live.user", Kind: KindString, Title: "Live user",
		Help: "Create this passwordless user with sudo/wheel rights on the live system.", Example: `user = "live"`},
	{Key: "live.autologin", Kind: KindBool, Title: "Autologin",
		Help: "Log the live user (or root) in on tty1. systemd distributions and NixOS.", Choices: []string{"true", "false"}, Example: `autologin = true`},
	{Key: "live.installer", Kind: KindBool, Title: "Installer",
		Help: "Ship szmelcinstall, which installs the running live system onto a disk, on any distribution. Uses the universal builder; for NixOS use nixos-install.", Choices: []string{"true", "false"}, Example: `installer = true`},
	{Key: "live.cmdline", Kind: KindList, Title: "Kernel arguments",
		Help: "Extra kernel command line arguments.", Example: `cmdline = ["quiet"]`},
	{Key: "nix.modules", Kind: KindList, Title: "NixOS modules",
		Help: "NixOS module files (relative to the project) merged into the generated configuration.", Example: `modules = ["nix/desktop.nix"]`},
	{Key: "layers", Kind: KindLayers, Title: "Layers (hybrids)",
		Help:    "Other distributions grafted onto the base. mode = kernel boots their kernel; strata puts the whole system in /strata/<name> and exposes chosen commands; merge copies chosen paths.",
		Example: "[[layers]]\nname = \"alpine\"\ndistro = \"alpine\"\nmode = \"strata\"\nexpose = [\"apk\"]"},
	{Key: "distros", Kind: KindOpen, Title: "Custom distributions",
		Help: "[distros.<id>] teaches szmelc-iso a system it does not know: a bootstrap script that fills $ROOT, an optional in-chroot install script, init, kernel and tools."},
	{Key: "pacman.repos", Kind: KindRepos, Title: "Extra repositories",
		Help:    "Additional pacman repositories, written into the build-time pacman.conf after the stock ones. Use https:// servers; $arch and $repo are expanded by pacman.",
		Example: `repos = [ { name = "szmelc", server = "https://repo.szmelc.com/$arch" } ]`},
	{Key: "pacman.packages", Kind: KindList, Title: "Packages",
		Help:    "Packages from the configured repos installed into the live system (packages.x86_64). In a config.d/ setup the lists of every file are appended; name the key \"packages!\" to replace instead.",
		Example: `packages = ["base", "linux", "linux-firmware"]`},
	{Key: "pacman.local_packages", Kind: KindList, Title: "Local packages",
		Help:    "Packages built from ./pkgbuilds/<name>/PKGBUILD with makepkg, served from a local repo during the build and installed like any other package.",
		Example: `local_packages = ["szmelc-welcome"]`},
	{Key: "files", Kind: KindFiles, Title: "Overlay files",
		Help:    "Host → ISO file mapping. src is a file or directory below ./overlay/, dst the absolute path inside the image, mode the octal permission of a file (directories keep their own modes).",
		Example: "[[files]]\nsrc  = \"usr/local/bin/hello\"\ndst  = \"/usr/local/bin/hello\"\nmode = \"0755\""},
	{Key: "hooks", Kind: KindHookTable, Title: "Hooks",
		Help: "Shell run at build stages. Each value is an inline script ('''…''') or a path to a .sh file (relative to the project). customize_airootfs runs inside the new root; on_build runs on the host just before the image is assembled ($TARGET = the root being built); on_first_boot runs once in the booted system."},
	{Key: "hooks.customize_airootfs", Kind: KindText, Title: "customize_airootfs hook",
		Help: "Runs inside the new rootfs (chroot) during mkarchiso. archiso marks customize_airootfs.sh as deprecated but still runs it."},
	{Key: "hooks.on_build", Kind: KindText, Title: "on_build hook",
		Help: "Runs on the build host after the profile is assembled and before mkarchiso. $TARGET points at the profile's airootfs/; config values are exported as $OS_NAME, $OS_LABEL, …"},
	{Key: "hooks.on_first_boot", Kind: KindText, Title: "on_first_boot hook",
		Help: "Runs once on the live system's first boot via a oneshot systemd unit."},
	{Key: "layers[].name", Kind: KindString, Title: "Layer name", Help: "Lower-case letters, digits and dashes."},
	{Key: "layers[].distro", Kind: KindEnum, Title: "Layer distribution", Help: "Any distribution from `szmelc-iso distros`.", Choices: distro.IDs()},
	{Key: "layers[].release", Kind: KindString, Title: "Layer release", Help: "Release of this layer's distribution."},
	{Key: "layers[].mirror", Kind: KindString, Title: "Layer mirror", Help: "Package mirror for this layer."},
	{Key: "layers[].mode", Kind: KindEnum, Title: "Layer mode", Help: "kernel, merge or strata.", Choices: spec.LayerModes},
	{Key: "layers[].packages", Kind: KindList, Title: "Layer packages", Help: "Packages installed into this layer."},
	{Key: "layers[].paths", Kind: KindList, Title: "Merged paths", Help: "merge mode: absolute paths copied into the base."},
	{Key: "layers[].conflict", Kind: KindEnum, Title: "On conflict", Help: "merge mode: what to do with files that exist in both systems.", Choices: spec.ConflictRules},
	{Key: "layers[].expose", Kind: KindList, Title: "Exposed commands", Help: "strata mode: commands callable from the base system."},
	{Key: "layers[].repos", Kind: KindRepos, Title: "Layer repositories", Help: "Extra repositories for this layer."},
	{Key: "files[].src", Kind: KindString, Title: "Source", Help: "Path relative to ./overlay/ on the build host."},
	{Key: "files[].dst", Kind: KindString, Title: "Destination", Help: "Absolute path inside the live system."},
	{Key: "files[].mode", Kind: KindString, Title: "Mode", Help: "Octal permission, e.g. 0644 or 0755."},
}

var idxRe = regexp.MustCompile(`\[\d+\]`)

// Lookup returns the registry entry for a dotted key ("files[2].mode" matches
// "files[].mode"; "hooks.foo" falls back to a generic hook entry).
func Lookup(key string) (KeyInfo, bool) {
	k := stripBangs(idxRe.ReplaceAllString(key, "[]"))
	for _, ki := range registry {
		if ki.Key == k {
			return ki, true
		}
	}
	if k == "files[]" {
		return KeyInfo{Key: k, Kind: KindFiles, Title: "Overlay file entry", Help: "One [[files]] mapping; `unset files[N]` removes it."}, true
	}
	if k == "layers[]" {
		return KeyInfo{Key: k, Kind: KindLayers, Title: "Layer", Help: "One [[layers]] entry; `unset layers[N]` removes it."}, true
	}
	if strings.HasPrefix(k, "hooks.") {
		return KeyInfo{Key: k, Kind: KindText, Title: k, Help: "Custom hook (not run by the pipeline; exported only)."}, true
	}
	return KeyInfo{}, false
}

// Keys returns the whole registry, sorted by key.
func Keys() []KeyInfo {
	out := append([]KeyInfo(nil), registry...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

var labelRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// CheckValue enforces the hard constraints of a scalar key — the ones that
// would otherwise only show up as a red finding after the edit.
func CheckValue(key, v string) error {
	k := idxRe.ReplaceAllString(key, "[]")
	switch k {
	case "os.label":
		if len(v) > 11 {
			return fmt.Errorf("os.label %q is %d characters; ISO 9660 allows at most 11", v, len(v))
		}
		if !labelRe.MatchString(v) {
			return fmt.Errorf("os.label %q: use only A-Z, 0-9, _ and -", v)
		}
	case "os.name":
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("os.name cannot be empty")
		}
	case "files[].mode":
		if !modeRe.MatchString(v) {
			return fmt.Errorf("mode %q is not octal (e.g. 0644, 0755)", v)
		}
	case "files[].dst":
		if !strings.HasPrefix(v, "/") {
			return fmt.Errorf("dst %q must be an absolute path on the ISO", v)
		}
	}
	return nil
}
