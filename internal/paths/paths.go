// Package paths resolves the three locations every command needs:
//
//   - Share:   the toolkit (Makefile + lib/*.sh + examples). Read-only once
//     installed (/usr/share/szmelc-iso); the repo root in a dev checkout.
//   - Config:  a szmelc.toml file or a config.d/ directory.
//   - Project: the user's writable tree around the config (overlay/,
//     pkgbuilds/, hooks/, work/, out/). Decided by the engine's ProjectDir.
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sernik77/szmelc-iso/internal/engine"
)

// ErrNoConfig means no config was given and none was found around cwd.
var ErrNoConfig = errors.New("no szmelc config found")

// Env is the resolved location set handed to make and the TUI.
type Env struct {
	Share   string // toolkit dir
	Config  string // absolute config path ("" if none)
	Project string // absolute project dir ("" if no config)
	Bin     string // this executable, so make/lib call back into the same binary
}

// IsShare reports whether dir looks like a toolkit tree.
func IsShare(dir string) bool {
	if fi, err := os.Stat(filepath.Join(dir, "Makefile")); err != nil || fi.IsDir() {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "lib", "build.sh"))
	return err == nil
}

// FindShare locates the toolkit: flag, $SZMELC_SHARE, <exe>/../share/szmelc-iso,
// then the nearest ancestor (of the executable, then of cwd) that is a toolkit.
func FindShare(flagVal string) (string, error) {
	for _, c := range []string{flagVal, os.Getenv("SZMELC_SHARE")} {
		if c == "" {
			continue
		}
		abs, _ := filepath.Abs(c)
		if !IsShare(abs) {
			return "", fmt.Errorf("%s is not a szmelc-iso toolkit dir (needs Makefile and lib/build.sh)", abs)
		}
		return abs, nil
	}
	var starts []string
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		d := filepath.Dir(exe)
		if p := filepath.Join(d, "..", "share", "szmelc-iso"); IsShare(p) {
			return filepath.Clean(p), nil
		}
		starts = append(starts, d)
	}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	for _, s := range starts {
		if d, ok := walkUp(s, IsShare); ok {
			return d, nil
		}
	}
	for _, p := range []string{"/usr/share/szmelc-iso", "/usr/local/share/szmelc-iso"} {
		if IsShare(p) {
			return p, nil
		}
	}
	return "", errors.New("cannot find the szmelc-iso toolkit (Makefile + lib/). Install the package, run from a checkout, or set SZMELC_SHARE")
}

func walkUp(start string, pred func(string) bool) (string, bool) {
	dir := start
	for i := 0; i < 10; i++ {
		if pred(dir) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", false
}

// FindConfig resolves the active config: flag, $SZMELC_CONFIG, $CONFIG,
// the project dir (flag), then the nearest szmelc.toml / config.d/ above cwd,
// then the user's default_project.
func FindConfig(flagVal, projectFlag, defaultProject string) (string, error) {
	for _, c := range []string{flagVal, os.Getenv("SZMELC_CONFIG"), os.Getenv("CONFIG")} {
		if c == "" {
			continue
		}
		abs, _ := filepath.Abs(c)
		if _, err := os.Stat(abs); err != nil {
			return "", fmt.Errorf("config %s: %w", abs, err)
		}
		return abs, nil
	}
	if projectFlag != "" {
		abs, _ := filepath.Abs(projectFlag)
		if c, ok := engine.FindConfig(abs); ok {
			return c, nil
		}
		return "", fmt.Errorf("%w in project %s (expected szmelc.toml or config.d/)", ErrNoConfig, abs)
	}
	if wd, err := os.Getwd(); err == nil {
		var found string
		if _, ok := walkUp(wd, func(d string) bool {
			c, ok := engine.FindConfig(d)
			if ok {
				found = c
			}
			return ok
		}); ok {
			return found, nil
		}
	}
	if defaultProject != "" {
		if c, ok := engine.FindConfig(expandHome(defaultProject)); ok {
			return c, nil
		}
	}
	return "", ErrNoConfig
}

// Resolve builds an Env. A missing config is not an error here (init, docs,
// doctor and the TUI welcome screen work without one); callers that need a
// config check Env.Config.
func Resolve(shareFlag, configFlag, projectFlag, defaultProject string) (Env, error) {
	var env Env
	share, err := FindShare(shareFlag)
	if err != nil {
		return env, err
	}
	env.Share = share
	if exe, err := os.Executable(); err == nil {
		env.Bin = exe
	}
	cfg, err := FindConfig(configFlag, projectFlag, defaultProject)
	if errors.Is(err, ErrNoConfig) {
		// Dev convenience: inside a toolkit checkout, the bundled example is
		// the active config (the same default the Makefile uses).
		if wd, werr := os.Getwd(); werr == nil && isWithin(wd, share) {
			ex := filepath.Join(share, "examples", "base", "szmelc.toml")
			if _, serr := os.Stat(ex); serr == nil {
				cfg, err = ex, nil
			}
		}
	}
	switch {
	case errors.Is(err, ErrNoConfig):
		return env, nil
	case err != nil:
		return env, err
	}
	env.Config = cfg
	if projectFlag != "" {
		env.Project, _ = filepath.Abs(projectFlag)
	} else {
		env.Project = engine.ProjectDir(cfg)
	}
	return env, nil
}

func expandHome(p string) string {
	if len(p) > 1 && p[:2] == "~/" {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// ExpandHome is exported for settings paths.
func ExpandHome(p string) string { return expandHome(p) }

func isWithin(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}
