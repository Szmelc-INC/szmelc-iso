// Package settings is the user's own preferences file — not a build config.
// Location: $SZMELC_ISO_SETTINGS, else $XDG_CONFIG_HOME/szmelc-iso/config.toml
// (~/.config/szmelc-iso/config.toml). Every field is optional.
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Theme holds the UI palette (hex colors). Empty fields keep the defaults.
type Theme struct {
	Accent     string `toml:"accent"`      // fills (title bar, selection)
	AccentText string `toml:"accent_text"` // links, headings, keys
	Danger     string `toml:"danger"`      // red-finding fill
	DangerText string `toml:"danger_text"`
	Warn       string `toml:"warn"` // yellow findings
	OK         string `toml:"ok"`
	Silver     string `toml:"silver"` // secondary text
	Highlight  string `toml:"highlight"`
	Bg         string `toml:"bg"`
	Panel      string `toml:"panel"`
	Panel2     string `toml:"panel2"`
	Line       string `toml:"line"`
	Muted      string `toml:"muted"`
}

// Settings is the whole file.
type Settings struct {
	Editor         string            `toml:"editor"`          // overrides $VISUAL / $EDITOR
	DefaultProject string            `toml:"default_project"` // used when cwd has no config
	Confirm        *bool             `toml:"confirm"`         // ask before destructive actions (default true)
	Mouse          *bool             `toml:"mouse"`           // TUI mouse support (default true)
	LogLines       int               `toml:"log_lines"`       // job log scrollback (default 5000)
	QemuMemory     string            `toml:"qemu_memory"`     // exported as QEMU_MEM for `test`
	Aliases        map[string]string `toml:"aliases"`         // name -> "subcommand args…"
	Theme          Theme             `toml:"theme"`

	Path string `toml:"-"` // where it was loaded from (may not exist)
}

// Path returns the settings file location.
func Path() string {
	if p := os.Getenv("SZMELC_ISO_SETTINGS"); p != "" {
		return p
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(base, "szmelc-iso", "config.toml")
}

// Load reads the settings file; a missing file yields defaults.
func Load() (*Settings, error) {
	s := &Settings{Path: Path()}
	if _, err := os.Stat(s.Path); err == nil {
		md, err := toml.DecodeFile(s.Path, s)
		if err != nil {
			return s, fmt.Errorf("settings %s: %w", s.Path, err)
		}
		if und := md.Undecoded(); len(und) > 0 {
			keys := make([]string, len(und))
			for i, k := range und {
				keys[i] = k.String()
			}
			return s, fmt.Errorf("settings %s: unknown key(s): %s", s.Path, strings.Join(keys, ", "))
		}
	}
	return s, nil
}

// EditorCmd returns the editor to launch: settings, $VISUAL, $EDITOR, nano.
func (s *Settings) EditorCmd() string {
	for _, e := range []string{s.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if e != "" {
			return e
		}
	}
	return "nano"
}

// ConfirmOn is true unless explicitly disabled.
func (s *Settings) ConfirmOn() bool { return s.Confirm == nil || *s.Confirm }

// MouseOn is true unless explicitly disabled.
func (s *Settings) MouseOn() bool { return s.Mouse == nil || *s.Mouse }

// Scrollback returns the job log size.
func (s *Settings) Scrollback() int {
	if s.LogLines > 0 {
		return s.LogLines
	}
	return 5000
}

// AliasNames returns alias names, sorted.
func (s *Settings) AliasNames() []string {
	var out []string
	for k := range s.Aliases {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Example is written by `szmelc-iso settings init`.
const Example = `# szmelc-iso user settings. Every key is optional.
# Location: ~/.config/szmelc-iso/config.toml (or $SZMELC_ISO_SETTINGS).

# editor = "nvim"             # default: $VISUAL, $EDITOR, then nano
# default_project = "~/iso/my-distro"   # used when the cwd has no config
# confirm = true              # TUI asks before clean/distclean/overwrite
# mouse = true                # TUI mouse support
# log_lines = 5000            # job log scrollback in the TUI
# qemu_memory = "4G"          # RAM for 'szmelc-iso test'

# Command aliases: work in the shell (szmelc-iso <alias>) and in the TUI
# command bar (/alias). The value is a szmelc-iso command line.
[aliases]
# bt   = "build --test"
# pkgs = "config get pacman.packages"

# UI colors (hex). Defaults: dark greys, teal accent, aquamarine highlight.
[theme]
# accent      = "#105c5c"
# accent_text = "#1f8a8a"
# danger      = "#750f0f"
# danger_text = "#b83a3a"
# warn        = "#c9a227"
# ok          = "#3f9f6f"
# silver      = "#c0c0c0"
# highlight   = "#7fffd4"
# bg          = "#0b0b0b"
# panel       = "#131313"
# panel2      = "#1b1b1b"
# line        = "#262626"
# muted       = "#6b6b6b"
`
