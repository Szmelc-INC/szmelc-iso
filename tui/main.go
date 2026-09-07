package main

// szmelc-tui — interactive front-end over the same make targets and the same
// szmelc-config engine the CLI uses. It holds no config logic of its own:
// rows come from `szmelc-config outline`, actions come from the Makefile.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	var (
		rootFlag   = flag.String("root", "", "toolkit checkout (default: auto-detect from cwd)")
		cfgFlag    = flag.String("config", "", "config file or config.d/ dir (default: $CONFIG, else examples/base/szmelc.toml)")
		engineFlag = flag.String("engine", "", "path to szmelc-config (default: <root>/bin/szmelc-config/szmelc-config)")
		listOnly   = flag.Bool("list-actions", false, "print the make targets the action menu exposes, one per line, and exit")
	)
	flag.Parse()

	root, err := resolveRoot(*rootFlag)
	if err != nil {
		die(err)
	}
	actions, err := parseActions(filepath.Join(root, "Makefile"))
	if err != nil {
		die(err)
	}

	// --list-actions makes the 1:1 mapping to make targets externally testable.
	if *listOnly {
		for _, a := range actions {
			fmt.Println(a.Name)
		}
		return
	}

	cfg := *cfgFlag
	if cfg == "" {
		cfg = os.Getenv("CONFIG")
	}
	if cfg == "" {
		cfg = filepath.Join(root, "examples", "base", "szmelc.toml")
	}
	if abs, aerr := filepath.Abs(cfg); aerr == nil {
		cfg = abs
	}

	engine := *engineFlag
	if engine == "" {
		engine = filepath.Join(root, "bin", "szmelc-config", "szmelc-config")
	}
	if _, serr := os.Stat(engine); serr != nil {
		die(fmt.Errorf("szmelc-config not built at %s — run `make config-engine`", engine))
	}

	out, err := loadOutline(engine, cfg, root)
	if err != nil {
		die(err)
	}

	m := newModel(root, cfg, engine, out, actions)
	p := tea.NewProgram(m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(), // mouse navigation is an explicit requirement
	)
	if _, err := p.Run(); err != nil {
		die(err)
	}
}

// resolveRoot finds the toolkit checkout: the flag, then $SZMELC_ROOT, then the
// nearest ancestor of cwd that has both a Makefile and lib/.
func resolveRoot(flagVal string) (string, error) {
	if flagVal != "" {
		return filepath.Abs(flagVal)
	}
	if e := os.Getenv("SZMELC_ROOT"); e != "" {
		return filepath.Abs(e)
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for i := 0; i < 8; i++ {
		if isRoot(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("could not find the toolkit root (no Makefile + lib/ above %s); pass --root", mustWd())
}

func isRoot(dir string) bool {
	if fi, err := os.Stat(filepath.Join(dir, "Makefile")); err != nil || fi.IsDir() {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, "lib"))
	return err == nil && fi.IsDir()
}

func mustWd() string {
	d, _ := os.Getwd()
	return d
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "szmelc-tui: "+err.Error())
	os.Exit(1)
}
