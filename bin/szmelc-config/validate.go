package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// The typed schema. Anything a source file sets that does not land in one of
// these fields is an "unknown key" (red).
type schema struct {
	OS struct {
		Name      string   `toml:"name"`
		Label     string   `toml:"label"`
		Edition   string   `toml:"edition"`
		Arch      string   `toml:"arch"`
		Bootmodes []string `toml:"bootmodes"`
	} `toml:"os"`
	Pacman struct {
		Repos []struct {
			Name   string `toml:"name"`
			Server string `toml:"server"`
		} `toml:"repos"`
		Packages      []string `toml:"packages"`
		LocalPackages []string `toml:"local_packages"`
	} `toml:"pacman"`
	Files []struct {
		Src  string `toml:"src"`
		Dst  string `toml:"dst"`
		Mode string `toml:"mode"`
	} `toml:"files"`
	Hooks map[string]string `toml:"hooks"`
}

type finding struct {
	level string // "red" | "yellow"
	msg   string
}

// knownKeys are the dotted paths the schema above accepts. Used to tell a
// legitimate `packages!` (array-replace marker) from a genuine typo.
var knownKeys = map[string]bool{
	"os.name": true, "os.label": true, "os.edition": true,
	"os.arch": true, "os.bootmodes": true,
	"pacman.repos": true, "pacman.packages": true, "pacman.local_packages": true,
	"files": true, "hooks": true,
}

// stripBangs removes a trailing "!" from every "."-separated segment.
func stripBangs(k string) string {
	parts := strings.Split(k, ".")
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "!")
	}
	return strings.Join(parts, ".")
}

var modeRe = regexp.MustCompile(`^0?[0-7]{3,4}$`)

func projectRoot(configPath string) string {
	if r := os.Getenv("SZMELC_ROOT"); r != "" {
		return r
	}
	// Walk up from the config location looking for a dir that has overlay/.
	start, _ := filepath.Abs(configPath)
	dir := start
	if fi, err := os.Stat(dir); err == nil && !fi.IsDir() {
		dir = filepath.Dir(dir)
	}
	for i := 0; i < 6; i++ {
		if fi, err := os.Stat(filepath.Join(dir, "overlay")); err == nil && fi.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	cwd, _ := os.Getwd()
	return cwd
}

func cmdValidate(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: validate <path>")
	}
	path := args[0]
	root := projectRoot(path)

	var findings []finding
	add := func(level, format string, a ...any) {
		findings = append(findings, finding{level, fmt.Sprintf(format, a...)})
	}

	// --- per-file: decode errors (dupes, syntax) + unknown keys (red) ---
	_, files, err := loadTOMLFiles(path)
	if err != nil {
		return err
	}
	for _, f := range files {
		var s schema
		md, derr := toml.DecodeFile(f, &s)
		if derr != nil {
			add("red", "%s: %v", filepath.Base(f), derr)
			continue
		}
		for _, key := range md.Undecoded() {
			// Join the raw segments rather than key.String(), which re-quotes
			// any segment containing "!" (the array-replace marker).
			k := strings.Join(key, ".")
			// hooks.* is an open map, keep it quiet.
			if strings.HasPrefix(k, "hooks.") {
				continue
			}
			// A trailing "!" is the documented array-replace marker, not part
			// of the key name — `packages!` is `packages`. Strip it (on any
			// segment) before deciding whether the key is really unknown.
			if stripped := stripBangs(k); stripped != k && knownKeys[stripped] {
				continue
			}
			add("red", "%s: unknown key %q", filepath.Base(f), k)
		}
	}

	// --- merged config: semantic checks ---
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return err
	}

	name := str(cfg, "os.name")
	if name == "" {
		add("red", "os.name is required")
	}
	arch := str(cfg, "os.arch")
	if arch == "" {
		add("red", "os.arch is required")
	} else if arch != "x86_64" {
		add("yellow", "os.arch=%q — only x86_64 is exercised by this toolkit", arch)
	}

	if label := str(cfg, "os.label"); len(label) > 11 {
		add("red", "os.label %q is %d chars (ISO 9660 volume id max is 11)", label, len(label))
	}

	// [[files]]
	for _, fe := range getTableSlice(cfg, "files") {
		src, _ := fe["src"].(string)
		dst, _ := fe["dst"].(string)
		mode, _ := fe["mode"].(string)
		if src == "" || dst == "" {
			add("red", "[[files]] entry missing src or dst: %v", fe)
			continue
		}
		if !modeRe.MatchString(mode) {
			add("red", "[[files]] %s: invalid mode %q (want octal like 0644)", src, mode)
		}
		full := filepath.Join(root, "overlay", src)
		fi, statErr := os.Stat(full)
		if statErr != nil {
			add("red", "[[files]] src not found under overlay/: %s", src)
		} else if fi.Size() > 25*1024*1024 {
			add("yellow", "[[files]] %s is large (%d MiB) — bloats the ISO", src, fi.Size()/1024/1024)
		}
		if !strings.HasPrefix(dst, "/") {
			add("red", "[[files]] %s: dst %q must be an absolute target path", src, dst)
		}
	}

	// local_packages
	for _, lp := range getStringSlice(cfg, "pacman.local_packages") {
		pb := filepath.Join(root, "pkgbuilds", lp, "PKGBUILD")
		if _, statErr := os.Stat(pb); statErr != nil {
			add("red", "local_packages %q has no pkgbuilds/%s/PKGBUILD", lp, lp)
		}
	}

	// repos
	for _, r := range getTableSlice(cfg, "pacman.repos") {
		rn, _ := r["name"].(string)
		server, _ := r["server"].(string)
		if server == "" {
			add("red", "pacman.repos %q has no server", rn)
			continue
		}
		if !strings.HasPrefix(server, "https://") && !strings.HasPrefix(server, "file://") {
			add("yellow", "pacman.repos %q server is not HTTPS: %s", rn, server)
		}
	}

	// packages
	pkgs := getStringSlice(cfg, "pacman.packages")
	if len(pkgs) == 0 {
		add("yellow", "pacman.packages is empty — the ISO will be close to unusable")
	}
	seen := map[string]bool{}
	for _, p := range pkgs {
		if seen[p] {
			add("yellow", "pacman.packages lists %q more than once", p)
		}
		seen[p] = true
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
				hv, _ := hm[hn].(string)
				if looksLikePath(hv) {
					found := filepath.IsAbs(hv)
					if found {
						_, e := os.Stat(hv)
						found = e == nil
					} else {
						for _, base := range []string{root, anchorDir} {
							if _, e := os.Stat(filepath.Join(base, hv)); e == nil {
								found = true
								break
							}
						}
					}
					if !found {
						add("red", "hooks.%s points at missing file: %s", hn, hv)
					}
					continue
				}
				if strings.Contains(hv, " /etc/") || strings.Contains(hv, " /usr/") || regexp.MustCompile(`(^|\s)(rm|cp|mv|install)\s+[^\n]*\s/(bin|lib|etc|usr|var)/`).MatchString(hv) {
					// crude: an inline build hook touching absolute host-style
					// paths instead of $TARGET-relative ones.
					if hn == "on_build" {
						add("yellow", "hooks.%s writes to an absolute path — did you mean $TARGET/...?", hn)
					}
				}
			}
		}
	}

	// --- report ---
	reds, yellows := 0, 0
	for _, f := range findings {
		if f.level == "red" {
			reds++
		} else {
			yellows++
		}
	}
	printFindings(findings)
	fmt.Printf("\n%d red, %d yellow\n", reds, yellows)
	if reds > 0 {
		os.Exit(1)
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
			if f.level != want {
				continue
			}
			if want == "red" {
				fmt.Println(red("RED   ") + f.msg)
			} else {
				fmt.Println(yellow("YELLOW") + " " + f.msg)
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
