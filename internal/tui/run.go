package tui

// Entry points used by the CLI.

import (
	"fmt"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/internal/paths"
	"github.com/sernik77/szmelc-iso/internal/settings"
)

// ListActions returns the make targets the action menu exposes.
func ListActions(share string) ([]string, error) {
	acts, err := parseActions(filepath.Join(share, "Makefile"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range acts {
		out = append(out, a.Name)
	}
	return out, nil
}

// Run opens the TUI.
func Run(env paths.Env, set *settings.Settings) error {
	if env.Config == "" {
		return fmt.Errorf("no config found — run `szmelc-iso init <dir>` first")
	}
	actions, err := parseActions(filepath.Join(env.Share, "Makefile"))
	if err != nil {
		return err
	}
	out, err := loadOutline(env.Bin, env.Config, env.Project)
	if err != nil {
		return err
	}
	m := newModel(env.Share, env.Config, env.Bin, out, actions)
	m.project = env.Project
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = p.Run()
	return err
}
