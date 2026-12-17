package tui

// Entry points used by the CLI.

import (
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

// Run opens the TUI. With no config it starts on the welcome screen.
func Run(env paths.Env, set *settings.Settings) error {
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if set == nil || set.MouseOn() {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	_, err := tea.NewProgram(New(env, set), opts...).Run()
	return err
}
