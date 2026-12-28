// Package diagnose turns the tail of a failed job's output into plain-language
// explanations and concrete next steps. It knows the failure shapes of
// pacman, makepkg, mkarchiso, rootless unshare and the QEMU boot test. Pure:
// lines in, diagnoses out — the CLI prints them, the TUI offers them as a
// recovery menu.
package diagnose

import (
	"fmt"
	"regexp"
	"strings"
)

// Diagnosis is one recognised failure.
type Diagnosis struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Why   string   `json:"why"`
	Fixes []string `json:"fixes"`         // shell commands or short instructions
	Key   string   `json:"key,omitempty"` // config key to jump to in the TUI
	Value string   `json:"value,omitempty"`
	Doc   string   `json:"doc"` // docs topic (szmelc-iso docs <topic>)
	Line  string   `json:"line"`
}

type rule struct {
	id string
	re *regexp.Regexp
	fn func(m []string) Diagnosis
}

// summaries are generic wrap-up lines; the specific error is on another line.
var summaries = regexp.MustCompile(`==> ERROR: Failed to install packages to new root|errors were encountered while validating|^make: \*\*\*|==> ERROR: (file|binary) not found: `)

// toolPkg maps a missing tool to the Arch package that provides it.
var toolPkg = map[string]string{
	"mkarchiso": "archiso", "mksquashfs": "squashfs-tools", "unsquashfs": "squashfs-tools",
	"qemu-system-x86_64": "qemu-base (or qemu-full)", "makepkg": "pacman", "repo-add": "pacman",
	"go": "go", "unshare": "util-linux", "xorriso": "libisoburn",
}

// noSuchPackage is the shared diagnosis of every non-pacman package manager.
func noSuchPackage(m []string) Diagnosis {
	return Diagnosis{Title: "Package not found: " + m[1],
		Why:   "The distribution's repositories have no package named '" + m[1] + "'. It may be called differently there, live in a repository that is not enabled, or belong to another release.",
		Fixes: []string{"szmelc-iso config rm software.packages " + m[1], "add the repository that has it: szmelc-iso config add software.repos …"},
		Key:   "software.packages", Value: m[1], Doc: "distros"}
}

var rules = []rule{
	{"pacman-download", regexp.MustCompile(`error: (?:failed retrieving file '([^']+)'|failed to commit transaction \(failed to retrieve)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Packages could not be downloaded",
			Why:   "A mirror was unreachable, or it already replaced the package by a newer one (error 404).",
			Fixes: []string{"build again: databases are refreshed every time", "szmelc-iso config set build.mirror https://another.mirror"}, Key: "build.mirror", Doc: "troubleshooting"}
	}},
	{"apk-not-found", regexp.MustCompile(`required by: world\[([^\]=<>~]+)`), noSuchPackage},
	{"dnf-not-found", regexp.MustCompile(`(?:No match for argument|Unable to find a match): (\S+)`), noSuchPackage},
	{"apt-not-found", regexp.MustCompile(`E: Unable to locate package (\S+)`), noSuchPackage},
	{"apt-no-candidate", regexp.MustCompile(`E: Package '([^']+)' has no installation candidate`), noSuchPackage},
	{"nix-not-found", regexp.MustCompile(`error: attribute '([^']+)' missing`), noSuchPackage},
	{"xbps-not-found", regexp.MustCompile(`Package '([^']+)' not found in repository pool`), noSuchPackage},
	{"unsigned", regexp.MustCompile(`(?:NOKEY|signature from .* is (?:unknown trust|invalid)|GPG check FAILED|NO_PUBKEY (\S*)|UNTRUSTED signature)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "A package signature could not be verified",
			Why:   "A repository is signed with a key this build does not know, or is not signed at all.",
			Fixes: []string{"give the repository its key: key = \"keys/name.asc\"", "only if you trust the server completely: sig = \"never\""}, Key: "software.repos", Doc: "repos"}
	}},
	{"pkg-not-found", regexp.MustCompile(`error: target not found: (\S+)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Package not found: " + m[1],
			Why: "pacman cannot find '" + m[1] + "' in any configured repository. It may be misspelled, renamed, or only exist in the AUR.",
			Fixes: []string{
				"pacman -Ss " + m[1] + "     # search for the right name",
				"szmelc-iso config rm pacman.packages " + m[1],
				"AUR package? put its PKGBUILD in pkgbuilds/" + m[1] + "/ and: szmelc-iso config add pacman.local_packages " + m[1],
			}, Key: "pacman.packages", Value: m[1], Doc: "troubleshooting"}
	}},
	{"pkg-conflict", regexp.MustCompile(`:: (\S+) and (\S+) are in conflict`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Package conflict: " + m[1] + " vs " + m[2],
			Why:   "Both packages are in the package list but cannot be installed together.",
			Fixes: []string{"szmelc-iso config rm pacman.packages " + m[2], "szmelc-iso config rm pacman.packages " + m[1]},
			Key:   "pacman.packages", Value: m[2], Doc: "troubleshooting"}
	}},
	{"file-conflict", regexp.MustCompile(`(\S+): (/\S+) exists in filesystem`), func(m []string) Diagnosis {
		return Diagnosis{Title: "File conflict in " + m[1],
			Why:   m[2] + " is owned by two packages (or by an overlay file and a package).",
			Fixes: []string{"remove one of the conflicting packages", "if it is your overlay file, map it to a different dst or drop the package"},
			Key:   "pacman.packages", Doc: "troubleshooting"}
	}},
	{"db-sync", regexp.MustCompile(`(failed to synchronize all databases|failed retrieving file|Could not resolve host|could not resolve host)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Cannot reach a package mirror",
			Why: "pacman could not download repository databases or packages. Network down, a dead mirror, or a custom repo URL that does not resolve.",
			Fixes: []string{"ping -c1 archlinux.org", "check /etc/pacman.d/mirrorlist (reflector --latest 10 --sort rate)",
				"szmelc-iso config get pacman.repos   # is a custom repo unreachable?"},
			Key: "pacman.repos", Doc: "troubleshooting"}
	}},
	{"keyring", regexp.MustCompile(`(signature from .* is (unknown trust|invalid|marginal trust)|invalid or corrupted package \(PGP signature\)|key .* could not be looked up)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Package signature problem",
			Why:   "The host's pacman keyring is out of date or a custom repo is signed with an unknown key.",
			Fixes: []string{"pkexec pacman -Sy archlinux-keyring", "for a custom repo: import its key, or add SigLevel = Optional TrustAll only for repos you trust"},
			Key:   "pacman.repos", Doc: "troubleshooting"}
	}},
	{"userns", regexp.MustCompile(`(unshare: .*(Operation not permitted|Invalid argument|No such file)|newuidmap|newgidmap|subuid|subgid)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Rootless build sandbox unavailable",
			Why: "Builds run rootless via `unshare --map-auto --map-root-user`, which needs unprivileged user namespaces and sub-ID ranges for your user.",
			Fixes: []string{"szmelc-iso doctor", "grep $USER /etc/subuid /etc/subgid   # must list a range",
				"pkexec usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $USER",
				"sysctl kernel.unprivileged_userns_clone   # must be 1 if present"},
			Doc: "troubleshooting"}
	}},
	{"needs-tty", regexp.MustCompile(`(sudo: a terminal is required|sudo: a password is required|no tty present|sudo: no askpass program|/dev/tty: No such device or address)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "A step asked for your password",
			Why: "Something (usually makepkg -s installing a local package's dependencies via sudo) needs a password, and background jobs have no terminal to ask on.",
			Fixes: []string{"TUI: choose \"Retry in the terminal\" (or prefix the command with !: /!build)",
				"install the package's makedepends on the host first, then rebuild",
				"CLI: run szmelc-iso build in a terminal"},
			Key: "pacman.local_packages", Doc: "local-packages"}
	}},
	{"disk-full", regexp.MustCompile(`No space left on device`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Disk full",
			Why:   "An ISO build needs roughly 4–10 GB of scratch space in work/.",
			Fixes: []string{"szmelc-iso clean", "df -h .", "build elsewhere: WORK=/big/disk/work szmelc-iso build"},
			Doc:   "troubleshooting"}
	}},
	{"missing-tool", regexp.MustCompile(`missing required tool: (\S+)`), func(m []string) Diagnosis {
		pkg := toolPkg[m[1]]
		if pkg == "" {
			pkg = m[1]
		}
		return Diagnosis{Title: "Missing tool: " + m[1],
			Why:   m[1] + " is needed for this step and is not on PATH.",
			Fixes: []string{"pkexec pacman -S --needed " + strings.Fields(pkg)[0], "szmelc-iso doctor   # checks every dependency"},
			Doc:   "install"}
	}},
	{"validation", regexp.MustCompile(`validation failed`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Config has errors",
			Why:   "The build refuses to start while the validator reports red findings.",
			Fixes: []string{"szmelc-iso validate", "szmelc-iso tui   # red rows show exactly what is wrong"},
			Doc:   "validation"}
	}},
	{"files-src", regexp.MustCompile(`\[\[files\]\] src missing: overlay/(\S+)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Overlay file missing: overlay/" + m[1],
			Why:   "A [[files]] entry points at a file that does not exist under the project's overlay/ directory.",
			Fixes: []string{"create overlay/" + m[1], "szmelc-iso config rm files " + m[1]},
			Key:   "files", Value: m[1], Doc: "files"}
	}},
	{"no-pkgbuild", regexp.MustCompile(`local package '(\S+)' has no pkgbuilds/`), func(m []string) Diagnosis {
		return Diagnosis{Title: "No PKGBUILD for local package " + m[1],
			Why:   "Listed in pacman.local_packages but pkgbuilds/" + m[1] + "/PKGBUILD does not exist.",
			Fixes: []string{"add pkgbuilds/" + m[1] + "/PKGBUILD", "szmelc-iso config rm pacman.local_packages " + m[1]},
			Key:   "pacman.local_packages", Value: m[1], Doc: "local-packages"}
	}},
	{"makepkg", regexp.MustCompile(`==> ERROR: (.+)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "makepkg failed: " + m[1],
			Why:   "Building a local package from pkgbuilds/ failed. Missing makedepends are the usual cause (builds run with --nodeps first, then -s).",
			Fixes: []string{"cd pkgbuilds/<name> && makepkg -f   # reproduce by hand", "install its makedepends on the host"},
			Key:   "pacman.local_packages", Doc: "local-packages"}
	}},
	{"no-iso", regexp.MustCompile(`no ISO in (\S+)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Nothing to test yet",
			Why:   "There is no ISO in " + m[1] + ".",
			Fixes: []string{"szmelc-iso build", "szmelc-iso build --test   # build, then boot it"},
			Doc:   "quickstart"}
	}},
	{"boot-timeout", regexp.MustCompile(`did not observe a login prompt within (\d+)s`), func(m []string) Diagnosis {
		return Diagnosis{Title: "ISO did not reach a login prompt",
			Why: "QEMU booted the ISO but no login prompt appeared on the serial console within " + m[1] + "s.",
			Fixes: []string{"read out/last-test-serial.log", "QEMU_TIMEOUT=600 szmelc-iso test   # slow host / no KVM",
				"szmelc-iso test --uefi   # try the UEFI path", "check that a bootmode for your firmware is enabled"},
			Key: "os.bootmodes", Doc: "testing"}
	}},
	{"deprecated-bootmode", regexp.MustCompile(`The '(\S+)' boot mode is deprecated\. Use '(\S+)' instead`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Deprecated boot mode " + m[1],
			Why:   "archiso still accepts it but rewrites it to " + m[2] + ".",
			Fixes: []string{"szmelc-iso config rm os.bootmodes " + m[1], "szmelc-iso config add os.bootmodes " + m[2]},
			Key:   "os.bootmodes", Value: m[1], Doc: "config"}
	}},
	{"mkarchiso-root", regexp.MustCompile(`(must be run as root|requires root)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "Step needs root",
			Why:   "This archiso version or step refuses to run rootless.",
			Fixes: []string{"pacman -Q archiso   # rootless builds need archiso >= 89", "szmelc-iso doctor"},
			Doc:   "troubleshooting"}
	}},
	{"mkarchiso-error", regexp.MustCompile(`\[mkarchiso\] ERROR: (.+)`), func(m []string) Diagnosis {
		return Diagnosis{Title: "mkarchiso: " + m[1],
			Why:   "mkarchiso rejected the generated profile or failed a stage.",
			Fixes: []string{"szmelc-iso plan -v   # every file and command of the build", "szmelc-iso validate"},
			Doc:   "troubleshooting"}
	}},
}

// Scan returns every distinct diagnosis found in the lines, most specific
// first (rule order), one per rule.
func Scan(lines []string) []Diagnosis {
	var out []Diagnosis
	seen := map[string]bool{}
	for _, r := range rules {
		for i := len(lines) - 1; i >= 0; i-- {
			m := r.re.FindStringSubmatch(lines[i])
			if m == nil || summaries.MatchString(lines[i]) {
				continue
			}
			if seen[r.id] {
				break
			}
			d := r.fn(m)
			d.ID, d.Line = r.id, strings.TrimSpace(lines[i])
			out = append(out, d)
			seen[r.id] = true
			break
		}
	}
	return out
}

// Generic is returned when nothing matched.
func Generic(code int, lines []string) Diagnosis {
	last := ""
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			last = t
			break
		}
	}
	return Diagnosis{ID: "generic", Title: fmt.Sprintf("Command failed (exit %d)", code),
		Why:   "No known failure pattern matched. The last output line was: " + last,
		Fixes: []string{"read the full log above", "szmelc-iso doctor", "szmelc-iso validate"},
		Doc:   "troubleshooting", Line: last}
}

// IDs lists every rule ID (for docs and tests).
func IDs() []string {
	var out []string
	for _, r := range rules {
		out = append(out, r.id)
	}
	return out
}
