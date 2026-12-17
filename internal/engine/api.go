package engine

// Exported, in-process API. The CLI and TUI call these directly; the bash
// pipeline reaches the same code through `szmelc-iso config <cmd>`.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrInvalid is returned by validate when at least one red finding exists.
// The findings have already been printed; callers only set the exit code.
var ErrInvalid = errors.New("config has red findings")

// Finding is one validation result (exported alias of the internal type).
type Finding = finding

// ProjectMarker, when present in a directory, pins it as a project root even
// if it has no overlay/ or pkgbuilds/ yet. `szmelc-iso init` writes it.
const ProjectMarker = ".szmelc-project"

// ProjectDir returns the project directory for a config: the place overlay/,
// pkgbuilds/, hooks/, work/ and out/ live. Precedence:
//
//  1. $SZMELC_PROJECT
//  2. $SZMELC_ROOT (legacy name, from the single-checkout days)
//  3. nearest ancestor of the config holding .szmelc-project, overlay/ or pkgbuilds/
//  4. the config's own directory (the parent, for a config.d/ directory)
func ProjectDir(configPath string) string {
	if p := os.Getenv("SZMELC_PROJECT"); p != "" {
		return p
	}
	if r := os.Getenv("SZMELC_ROOT"); r != "" {
		return r
	}
	start, _ := filepath.Abs(configPath)
	base := start
	if fi, err := os.Stat(start); err == nil && !fi.IsDir() {
		base = filepath.Dir(start)
	} else if filepath.Base(start) == "config.d" {
		base = filepath.Dir(start)
	}
	dir := base
	for i := 0; i < 6; i++ {
		for _, m := range []string{ProjectMarker, "overlay", "pkgbuilds"} {
			if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return base
}

// FindConfig looks for a config inside dir: szmelc.toml, then config.d/.
func FindConfig(dir string) (string, bool) {
	for _, c := range []string{"szmelc.toml", "config.d"} {
		p := filepath.Join(dir, c)
		if fi, err := os.Stat(p); err == nil {
			if fi.IsDir() && !hasTOML(p) {
				continue
			}
			return p, true
		}
	}
	return "", false
}

func hasTOML(dir string) bool {
	m, _ := filepath.Glob(filepath.Join(dir, "*.toml"))
	return len(m) > 0
}

// LoadOutline builds the TUI row model for a config.
func LoadOutline(path string) (*Outline, error) { return buildOutline(path) }

// Validate returns every finding for a config.
func Validate(path string) ([]Finding, error) {
	fs, _, err := collectFindings(path)
	return fs, err
}

// Resolve returns the merged config and its source files.
func Resolve(path string) (map[string]any, []string, error) { return resolveConfig(path) }

// Get returns the value at a dotted key of the merged config.
func Get(path, key string) (any, bool, error) {
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return nil, false, err
	}
	v, ok := getPath(cfg, key)
	return v, ok, nil
}

// Counts returns the red/yellow totals of a finding list.
func Counts(fs []Finding) (reds, yellows int) { return countLevels(fs) }

func cmdProject(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: project <path>")
	}
	fmt.Println(ProjectDir(args[0]))
	return nil
}

// LooksLikePath reports whether a hook value is a path to a script rather
// than an inline body.
func LooksLikePath(s string) bool { return looksLikePath(s) }

// SyncNames returns every package and group in the host's pacman sync
// databases (nil when unavailable). Cached for the process lifetime.
func SyncNames() map[string]bool { return syncNames() }
