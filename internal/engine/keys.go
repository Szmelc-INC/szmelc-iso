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
		Help:    "Target CPU architecture. archiso's releng profile builds x86_64 only.",
		Choices: []string{"x86_64"}, Example: `arch = "x86_64"`},
	{Key: "os.bootmodes", Kind: KindMulti, Title: "Boot modes",
		Help:    "How the ISO boots. bios.syslinux = legacy BIOS; uefi.systemd-boot = UEFI (default for releng); uefi.grub = UEFI via GRUB (also supports Secure-Boot shims). Pick at least one BIOS and one UEFI mode for widest compatibility.",
		Choices: Bootmodes, Deprecated: deprecatedBootmode,
		Example: `bootmodes = ["bios.syslinux", "uefi.systemd-boot"]`},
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
		Help:    "Host → ISO file mapping. src is relative to ./overlay/, dst is the absolute path inside the live system, mode is its octal permission (goes into archiso's file_permissions).",
		Example: "[[files]]\nsrc  = \"usr/local/bin/hello\"\ndst  = \"/usr/local/bin/hello\"\nmode = \"0755\""},
	{Key: "hooks", Kind: KindHookTable, Title: "Hooks",
		Help: "Shell run at build stages. Each value is an inline script ('''…''') or a path to a .sh file (relative to the project). customize_airootfs runs inside the rootfs chroot; on_build runs on the host after the profile is assembled ($TARGET = airootfs dir); on_first_boot runs once on the live system's first boot."},
	{Key: "hooks.customize_airootfs", Kind: KindText, Title: "customize_airootfs hook",
		Help: "Runs inside the new rootfs (chroot) during mkarchiso. archiso marks customize_airootfs.sh as deprecated but still runs it."},
	{Key: "hooks.on_build", Kind: KindText, Title: "on_build hook",
		Help: "Runs on the build host after the profile is assembled and before mkarchiso. $TARGET points at the profile's airootfs/; config values are exported as $OS_NAME, $OS_LABEL, …"},
	{Key: "hooks.on_first_boot", Kind: KindText, Title: "on_first_boot hook",
		Help: "Runs once on the live system's first boot via a oneshot systemd unit."},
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
