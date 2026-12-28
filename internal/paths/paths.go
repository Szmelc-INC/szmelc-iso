// Package paths resolves the locations every command needs:
//
//   - Config:  a szmelc.toml file or a config.d/ directory.
//   - Project: the user's writable tree around the config (overlay/,
//     pkgbuilds/, hooks/, work/, out/). Decided by the engine's ProjectDir.
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

// ErrNoConfig means no config was given and none was found around cwd.
var ErrNoConfig = errors.New("no szmelc config found")

// Env is the resolved location set.
type Env struct {
	Config  string // absolute config path ("" if none)
	Project string // absolute project dir ("" if no config)
	Bin     string // this executable, for the TUI to re-run it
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
func Resolve(configFlag, projectFlag, defaultProject string) (Env, error) {
	var env Env
	if exe, err := os.Executable(); err == nil {
		env.Bin = exe
	}
	cfg, err := FindConfig(configFlag, projectFlag, defaultProject)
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
