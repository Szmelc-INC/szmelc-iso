package engine

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"github.com/sernik77/szmelc-iso/internal/distro"
	"github.com/sernik77/szmelc-iso/internal/spec"
)

// finding is one validation result. Key is the dotted config path it concerns
// (e.g. "os.label", "files[1].mode") so the TUI can colour that exact row;
// it is "" when the finding is not about a specific key.
type finding struct {
	Level string `json:"level"` // "red" | "yellow"
	Key   string `json:"key"`
	Msg   string `json:"msg"`
}

// stripBangs removes a trailing "!" from every "."-separated segment.
func stripBangs(k string) string {
	parts := strings.Split(k, ".")
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "!")
	}
	return strings.Join(parts, ".")
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var modeRe = regexp.MustCompile(`^0?[0-7]{3,4}$`)

func projectRoot(configPath string) string { return ProjectDir(configPath) }

// collectFindings runs every static check over <path> and returns the findings
// plus the source files that make up the config. Shared by `validate` (which
// prints them) and `outline` (which attaches them to rows).
func collectFindings(path string) ([]finding, []string, error) {
	root := projectRoot(path)

	var findings []finding
	add := func(level, key, format string, a ...any) {
		findings = append(findings, finding{level, key, fmt.Sprintf(format, a...)})
	}

	// --- per-file: decode errors (dupes, syntax) + unknown keys (red) ---
	_, files, err := loadTOMLFiles(path)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		raw := map[string]any{}
		if _, derr := tomlDecodeCached(f, &raw); derr != nil {
			add("red", "", "%s: %v", filepath.Base(f), derr)
			continue
		}
		// Merging into an empty table strips the "key!" replace markers, so
		// what is left must match the typed config exactly.
		m := map[string]any{}
		mergeMap(m, normalizeMap(raw))
		var buf bytes.Buffer
		if eerr := toml.NewEncoder(&buf).Encode(m); eerr != nil {
			add("red", "", "%s: %v", filepath.Base(f), eerr)
			continue
		}
		var c spec.Config
		md, derr := toml.Decode(buf.String(), &c)
		if derr != nil {
			add("red", "", "%s: wrong type: %v", filepath.Base(f), derr)
			continue
		}
		for _, key := range md.Undecoded() {
			k := strings.Join(key, ".")
			add("red", k, "%s: unknown key %q", filepath.Base(f), k)
		}
	}

	// --- merged config: semantic checks ---
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return nil, nil, err
	}

	if str(cfg, "os.name") == "" {
		add("red", "os.name", "os.name is required")
	}
	typed, _, terr := Load(path)
	if terr == nil {
		checkBuild(typed, add)
	}

	for _, bm := range getStringSlice(cfg, "os.bootmodes") {
		if repl, ok := deprecatedBootmode[bm]; ok {
			add("yellow", "os.bootmodes", "bootmode %q is deprecated in archiso (rewritten to %q with a warning) — use %q", bm, repl, repl)
		} else if !contains(Bootmodes, bm) {
			add("red", "os.bootmodes", "bootmode %q is unknown to archiso (valid: %s)", bm, strings.Join(Bootmodes, ", "))
		}
	}
	if bms := getStringSlice(cfg, "os.bootmodes"); len(bms) > 0 {
		hasUEFI := false
		for _, bm := range bms {
			if strings.HasPrefix(bm, "uefi") {
				hasUEFI = true
			}
		}
		if !hasUEFI {
			add("yellow", "os.bootmodes", "no UEFI bootmode — the ISO will not boot on UEFI-only machines (add uefi.systemd-boot)")
		}
	}
	if label := str(cfg, "os.label"); len(label) > 11 {
		add("red", "os.label", "os.label %q is %d chars (ISO 9660 volume id max is 11)", label, len(label))
	}

	// [[files]]
	for i, fe := range getTableSlice(cfg, "files") {
		base := fmt.Sprintf("files[%d]", i)
		src, _ := fe["src"].(string)
		dst, _ := fe["dst"].(string)
		mode, _ := fe["mode"].(string)
		if src == "" || dst == "" {
			add("red", base, "[[files]] entry missing src or dst: %v", fe)
			continue
		}
		if !modeRe.MatchString(mode) {
			add("red", base+".mode", "[[files]] %s: invalid mode %q (want octal like 0644)", src, mode)
		}
		full := filepath.Join(root, "overlay", src)
		fi, statErr := os.Stat(full)
		if statErr != nil {
			add("red", base+".src", "[[files]] src not found under overlay/: %s", src)
		} else if fi.Size() > 25*1024*1024 {
			add("yellow", base+".src", "[[files]] %s is large (%d MiB) — bloats the ISO", src, fi.Size()/1024/1024)
		}
		if !strings.HasPrefix(dst, "/") {
			add("red", base+".dst", "[[files]] %s: dst %q must be an absolute target path", src, dst)
		}
	}

	// local_packages
	for _, lp := range getStringSlice(cfg, "pacman.local_packages") {
		pb := filepath.Join(root, "pkgbuilds", lp, "PKGBUILD")
		if _, statErr := os.Stat(pb); statErr != nil {
			add("red", "pacman.local_packages", "local_packages %q has no pkgbuilds/%s/PKGBUILD", lp, lp)
		}
	}

	// repos
	for i, r := range getTableSlice(cfg, "pacman.repos") {
		key := fmt.Sprintf("pacman.repos[%d]", i)
		rn, _ := r["name"].(string)
		server, _ := r["server"].(string)
		if server == "" {
			add("red", key, "pacman.repos %q has no server", rn)
			continue
		}
		if !repoNameRe.MatchString(rn) {
			add("red", key, "pacman.repos name %q: use only letters, digits, _ and - (it becomes a [section] in pacman.conf)", rn)
		}
		if strings.ContainsAny(server, " \t\r\n") {
			add("red", key, "pacman.repos %q server contains whitespace or a line break", rn)
		}
		if !strings.HasPrefix(server, "https://") && !strings.HasPrefix(server, "file://") {
			add("yellow", key, "pacman.repos %q server is not HTTPS: %s", rn, server)
		}
	}

	// packages
	pkgs := getStringSlice(cfg, "pacman.packages")
	isArch := typed.Build.Distro == "" || typed.Build.Distro == "arch"
	if len(typed.AllPackages()) == 0 {
		key := "software.packages"
		if isArch {
			key = "pacman.packages"
		}
		add("yellow", key, "%s is empty — the image will hold little more than the base system", key)
	}
	seen := map[string]bool{}
	for _, p := range pkgs {
		if seen[p] {
			add("yellow", "pacman.packages", "pacman.packages lists %q more than once", p)
		}
		seen[p] = true
	}
	// Resolvability against the host's sync databases (repos + groups). Only
	// meaningful without custom repos, whose contents the host cannot see.
	if isArch && len(typed.AllRepos()) == 0 {
		if known := syncNames(); known != nil {
			for _, p := range pkgs {
				if !known[p] {
					add("yellow", "pacman.packages", "package %q is not in the host's sync databases (typo? AUR-only? stale DB: pacman -Sy)", p)
				}
			}
		}
	}

	// hooks: file refs must exist; flag writes outside $TARGET
	anchorDir := filepath.Dir(files[0])
	if hooks, ok := getPath(cfg, "hooks"); ok {
		if hm, ok := hooks.(map[string]any); ok {
			names := make([]string, 0, len(hm))
			for k := range hm {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, hn := range names {
				key := "hooks." + hn
				hv, _ := hm[hn].(string)
				if !contains(KnownHooks, hn) {
					add("yellow", key, "hooks.%s is not a stage the build runs (known: %s)", hn, strings.Join(KnownHooks, ", "))
				}
				if looksLikePath(hv) {
					found := filepath.IsAbs(hv)
					if found {
						_, e := os.Stat(hv)
						found = e == nil
					} else {
						for _, b := range []string{root, anchorDir} {
							if _, e := os.Stat(filepath.Join(b, hv)); e == nil {
								found = true
								break
							}
						}
					}
					if !found {
						add("red", key, "hooks.%s points at missing file: %s", hn, hv)
					}
					continue
				}
				if hn == "on_build" && absWriteRe.MatchString(hv) {
					// crude: an inline build hook touching absolute host-style
					// paths instead of $TARGET-relative ones.
					add("yellow", key, "hooks.%s writes to an absolute path — did you mean $TARGET/...?", hn)
				}
			}
		}
	}

	return findings, files, nil
}

var absWriteRe = regexp.MustCompile(`(^|\s)(rm|cp|mv|install|tee)\s+[^\n]*\s/(bin|lib|etc|usr|var|opt)/`)

func countLevels(fs []finding) (reds, yellows int) {
	for _, f := range fs {
		if f.Level == "red" {
			reds++
		} else {
			yellows++
		}
	}
	return
}

func cmdValidate(args []string) error {
	if len(args) != 1 {
		return usageErr("usage: validate <path>")
	}
	findings, _, err := collectFindings(args[0])
	if err != nil {
		return err
	}
	printFindings(findings)
	reds, yellows := countLevels(findings)
	fmt.Printf("\n%d red, %d yellow\n", reds, yellows)
	if reds > 0 {
		return ErrInvalid
	}
	return nil
}

func printFindings(fs []finding) {
	color := os.Getenv("NO_COLOR") == "" && isatty()
	red := func(s string) string {
		if color {
			return "\x1b[31m" + s + "\x1b[0m"
		}
		return s
	}
	yellow := func(s string) string {
		if color {
			return "\x1b[33m" + s + "\x1b[0m"
		}
		return s
	}
	if len(fs) == 0 {
		fmt.Println("config OK — no issues found")
		return
	}
	// reds first, then yellows, each group stable
	for _, want := range []string{"red", "yellow"} {
		for _, f := range fs {
			if f.Level != want {
				continue
			}
			if want == "red" {
				fmt.Println(red("RED   ") + f.Msg)
			} else {
				fmt.Println(yellow("YELLOW") + " " + f.Msg)
			}
		}
	}
}

func isatty() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

var (
	syncOnce  sync.Once
	syncKnown map[string]bool
)

// syncNames returns every package and group name in the host's pacman sync
// databases, or nil when unavailable (no pacman, or SZMELC_NO_PKGCHECK set).
func syncNames() map[string]bool {
	syncOnce.Do(func() {
		if os.Getenv("SZMELC_NO_PKGCHECK") != "" {
			return
		}
		pk, err := exec.Command("pacman", "-Slq").Output()
		if err != nil || len(pk) == 0 {
			return
		}
		m := map[string]bool{}
		for _, l := range strings.Split(string(pk), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				m[l] = true
			}
		}
		if gr, err := exec.Command("pacman", "-Sg").Output(); err == nil {
			for _, l := range strings.Split(string(gr), "\n") {
				if f := strings.Fields(l); len(f) > 0 {
					m[f[0]] = true
				}
			}
		}
		syncKnown = m
	})
	return syncKnown
}

// checkBuild validates everything that depends on the chosen distribution.
func checkBuild(c spec.Config, add func(level, key, format string, a ...any)) {
	raw := c
	c.Defaults()
	if raw.OS.Arch == "" {
		add("red", "os.arch", "os.arch is required")
	}
	enum := func(key, v string, allowed []string) {
		if v != "" && !contains(allowed, v) {
			add("red", key, "%s = %q is not valid (want %s)", key, v, strings.Join(allowed, ", "))
		}
	}
	enum("build.builder", raw.Build.Builder, spec.Builders)
	enum("build.executor", raw.Build.Executor, spec.Executors)
	enum("build.compression", raw.Build.Compression, spec.Compressions)
	for _, o := range raw.Build.Outputs {
		enum("build.outputs", o, spec.Outputs)
	}
	if d, err := distro.Get(c.Build.Distro, c.Distros); err != nil {
		add("red", "build.distro", "%v", err)
	} else {
		if _, err := d.ArchName(c.OS.Arch); err != nil {
			add("red", "os.arch", "%v", err)
		}
		if d.Family != "pacman" && (len(c.Pacman.Packages) > 0 || len(c.Pacman.Repos) > 0) {
			add("red", "pacman.packages", "[pacman] only applies to Arch; use [software] for %s", d.Name)
		}
	}
	repos := func(prefix string, rs []spec.Repo) {
		for i, r := range rs {
			k := fmt.Sprintf("%s[%d]", prefix, i)
			enum(k+".sig", r.Sig, spec.Sigs)
			if r.Sig == "never" || r.Sig == "optional" {
				add("yellow", k, "repository %q is used without mandatory signature checks (sig = %q)", r.Name, r.Sig)
			}
		}
	}
	repos("pacman.repos", c.Pacman.Repos)
	repos("software.repos", c.Software.Repos)
	for i, l := range raw.Layers {
		k := fmt.Sprintf("layers[%d]", i)
		enum(k+".mode", l.Mode, spec.LayerModes)
		enum(k+".conflict", l.Conflict, spec.ConflictRules)
		if l.Name == "" {
			add("red", k, "layers[%d] has no name", i)
		}
		if d, err := distro.Get(l.Distro, c.Distros); err != nil {
			add("red", k+".distro", "layers[%d]: %v", i, err)
		} else if _, err := d.ArchName(c.OS.Arch); err != nil {
			add("red", k+".distro", "layers[%d]: %v", i, err)
		}
		repos(k+".repos", l.Repos)
	}
}
