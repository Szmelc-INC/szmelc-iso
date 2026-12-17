// Package cli is the szmelc-iso command line. Every TUI action maps to one of
// these commands (the TUI's command bar literally runs them), so anything the
// TUI can do is scriptable.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/sernik77/szmelc-iso/internal/diagnose"
	"github.com/sernik77/szmelc-iso/internal/paths"
	"github.com/sernik77/szmelc-iso/internal/runner"
	"github.com/sernik77/szmelc-iso/internal/settings"
	"github.com/sernik77/szmelc-iso/internal/theme"
)

// Version is set by main (ldflags).
var Version = "dev"

// exitErr carries a process exit code without printing anything more.
type exitErr struct{ code int }

func (e exitErr) Error() string { return fmt.Sprintf("exit %d", e.code) }

type app struct {
	configFlag, projectFlag, shareFlag string
	noColor, jsonOut, yes              bool

	set      *settings.Settings
	setErr   error
	st       theme.Styles
	env      paths.Env
	resolved bool
	envErr   error
	color    bool
}

func (a *app) init() {
	a.set, a.setErr = settings.Load()
	a.color = !a.noColor && !theme.NoColor() && isatty.IsTerminal(os.Stdout.Fd())
	if !a.color {
		theme.Disable()
	}
	a.st = theme.New(theme.FromSettings(a.set.Theme))
}

// getEnv resolves share/config/project once.
func (a *app) getEnv() (paths.Env, error) {
	if !a.resolved {
		a.env, a.envErr = paths.Resolve(a.shareFlag, a.configFlag, a.projectFlag, a.set.DefaultProject)
		a.resolved = true
		if a.envErr == nil && a.env.Project != "" {
			os.Setenv("SZMELC_PROJECT", a.env.Project)
		}
	}
	return a.env, a.envErr
}

// needConfig is getEnv plus a friendly error when no config exists.
func (a *app) needConfig() (paths.Env, error) {
	env, err := a.getEnv()
	if err != nil {
		return env, err
	}
	if env.Config == "" {
		return env, errors.New("no szmelc config found here or above.\n" +
			"  create one:   szmelc-iso init my-distro\n" +
			"  or point at:  szmelc-iso -C <project-dir> …   /   --config <file|config.d>\n" +
			"  learn more:   szmelc-iso docs quickstart")
	}
	return env, nil
}

func (a *app) printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// runMake runs a make target in the foreground and explains failures.
func (a *app) runMake(target string, vars ...string) error {
	env, err := a.needConfig()
	if err != nil {
		return err
	}
	if a.set.QemuMemory != "" && os.Getenv("QEMU_MEM") == "" {
		os.Setenv("QEMU_MEM", a.set.QemuMemory)
	}
	c := runner.Make(env, target, vars...)
	if !a.color {
		c.Env = append(c.Env, "NO_COLOR=1")
	}
	code, tail, serr := runner.Foreground(c, 400)
	if serr != nil {
		return fmt.Errorf("cannot run make: %w (is `make` installed?)", serr)
	}
	if code != 0 {
		a.explain(code, tail)
		return exitErr{code}
	}
	return nil
}

// explain prints diagnoses for a failed run.
func (a *app) explain(code int, tail []string) {
	ds := diagnose.Scan(tail)
	if len(ds) == 0 {
		ds = []diagnose.Diagnosis{diagnose.Generic(code, tail)}
	}
	fmt.Fprintln(os.Stderr)
	for _, d := range ds {
		fmt.Fprintln(os.Stderr, a.renderDiagnosis(d))
	}
}

func (a *app) renderDiagnosis(d diagnose.Diagnosis) string {
	var b strings.Builder
	b.WriteString(a.st.BadgeRed.Render("✗ "+d.Title) + "\n")
	b.WriteString("  " + a.st.Silver.Render(wrap(d.Why, 76, "  ")) + "\n")
	if len(d.Fixes) > 0 {
		b.WriteString("  " + a.st.Heading.Render("try:") + "\n")
		for _, f := range d.Fixes {
			b.WriteString("    " + a.st.Key.Render("›") + " " + f + "\n")
		}
	}
	b.WriteString("  " + a.st.Muted.Render("more: szmelc-iso docs "+d.Doc))
	return b.String()
}

func wrap(s string, w int, indent string) string {
	var out, line []string
	n := 0
	for _, word := range strings.Fields(s) {
		if n+len(word)+1 > w && n > 0 {
			out = append(out, strings.Join(line, " "))
			line, n = nil, 0
		}
		line = append(line, word)
		n += len(word) + 1
	}
	if len(line) > 0 {
		out = append(out, strings.Join(line, " "))
	}
	return strings.Join(out, "\n"+indent)
}

// --- help template ------------------------------------------------------------

const usageTpl = `{{h "Usage"}}{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} <command> [flags]{{end}}{{if gt (len .Aliases) 0}}

{{h "Aliases"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{h "Examples"}}
{{ex .Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

{{h "Commands"}}{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{c (rpad .Name .NamePadding)}} {{.Short}}{{al .}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{h .Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{c (rpad .Name .NamePadding)}} {{.Short}}{{al .}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{h "More"}}{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{c (rpad .Name .NamePadding)}} {{.Short}}{{al .}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{h "Flags"}}
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

{{h "Global flags"}}
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}

{{m "Docs: szmelc-iso docs [topic] · TUI: szmelc-iso · Help on a command: szmelc-iso <command> --help"}}
`

func (a *app) templateFuncs() {
	cobra.AddTemplateFunc("h", func(s string) string { return a.st.Heading.Render(strings.TrimSuffix(s, ":") + ":") })
	cobra.AddTemplateFunc("c", func(s string) string { return a.st.Key.Render(s) })
	cobra.AddTemplateFunc("m", func(s string) string { return a.st.Muted.Render(s) })
	cobra.AddTemplateFunc("al", func(c *cobra.Command) string {
		if len(c.Aliases) == 0 {
			return ""
		}
		return a.st.Muted.Render(" (" + strings.Join(c.Aliases, ", ") + ")")
	})
	cobra.AddTemplateFunc("ex", func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "#") {
				out = append(out, a.st.Muted.Render(l))
			} else {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	})
}

// --- root ---------------------------------------------------------------------

// Execute runs the CLI and returns the process exit code.
func Execute(args []string) int {
	a := &app{}
	// Parse color flags early so help output honours them.
	for _, x := range args {
		if x == "--no-color" {
			a.noColor = true
		}
	}
	a.init()
	a.templateFuncs()

	root := a.rootCmd()
	args = a.expandAlias(root, args)
	root.SetArgs(args)
	err := root.Execute()
	var ee exitErr
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.code
	default:
		fmt.Fprintln(os.Stderr, a.st.Red.Render("error:")+" "+err.Error())
		if strings.Contains(err.Error(), "unknown command") || strings.Contains(err.Error(), "unknown flag") ||
			strings.Contains(err.Error(), "accepts") || strings.Contains(err.Error(), "requires") {
			return 2
		}
		return 1
	}
}

// expandAlias rewrites args[0] when it names a user alias from settings and
// no built-in command of that name exists.
func (a *app) expandAlias(root *cobra.Command, args []string) []string {
	if len(args) == 0 || len(a.set.Aliases) == 0 {
		return args
	}
	// first non-flag word
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		if (args[i] == "-c" || args[i] == "--config" || args[i] == "-C" || args[i] == "--project" || args[i] == "--share") && i+1 < len(args) {
			i++
		}
		i++
	}
	if i >= len(args) {
		return args
	}
	exp, ok := a.set.Aliases[args[i]]
	if !ok {
		return args
	}
	if c, _, err := root.Find([]string{args[i]}); err == nil && c != root {
		return args // built-ins win
	}
	out := append([]string{}, args[:i]...)
	out = append(out, SplitArgs(exp)...)
	return append(out, args[i+1:]...)
}

// SplitArgs splits a command line on whitespace, honouring '…' and "…".
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var q rune
	has := false
	for _, r := range s {
		switch {
		case q != 0:
			if r == q {
				q = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			q, has = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if cur.Len() > 0 || has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 || has {
		out = append(out, cur.String())
	}
	return out
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "szmelc-iso",
		Short: "Build custom Arch Linux live ISOs from one TOML config",
		Long: a.st.Title.Render("szmelc-iso") + "  " + a.st.Silver.Render("config-driven archiso toolkit") + `

One TOML config → one command → a bootable, repeatable Arch ISO.
Run without arguments in a terminal to open the TUI.`,
		Example: `  # start a new distro and open it in the TUI
  szmelc-iso init my-distro && cd my-distro && szmelc-iso

  # scriptable, no prompts
  szmelc-iso config add pacman.packages htop
  szmelc-iso validate && szmelc-iso build --test`,
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if isatty.IsTerminal(os.Stdout.Fd()) && isatty.IsTerminal(os.Stdin.Fd()) {
				return a.runTUI(false)
			}
			return cmd.Help()
		},
	}
	root.SetUsageTemplate(usageTpl)
	root.SetVersionTemplate("szmelc-iso {{.Version}}\n")
	pf := root.PersistentFlags()
	pf.StringVarP(&a.configFlag, "config", "c", "", "config file or config.d/ dir (default: nearest szmelc.toml / config.d/)")
	pf.StringVarP(&a.projectFlag, "project", "C", "", "project directory (holds szmelc.toml, overlay/, pkgbuilds/, out/)")
	pf.StringVar(&a.shareFlag, "share", "", "toolkit directory (Makefile + lib/); auto-detected")
	pf.BoolVar(&a.noColor, "no-color", false, "disable colors (also: NO_COLOR=1)")
	pf.BoolVar(&a.jsonOut, "json", false, "machine-readable JSON output where supported")

	root.AddGroup(
		&cobra.Group{ID: "project", Title: "Project"},
		&cobra.Group{ID: "build", Title: "Build & test"},
		&cobra.Group{ID: "config", Title: "Configuration"},
		&cobra.Group{ID: "help", Title: "Help & tools"},
	)
	for _, c := range a.commands() {
		root.AddCommand(c)
	}
	root.SetHelpCommandGroupID("help")
	root.SetCompletionCommandGroupID("help")
	return root
}

func (a *app) editor() string { return a.set.EditorCmd() }

// openEditor opens path at line in the user's editor, attached to the TTY.
func (a *app) openEditor(path string, line int) error {
	parts := SplitArgs(a.editor())
	if len(parts) == 0 {
		parts = []string{"nano"}
	}
	args := append(parts[1:], EditorLineArgs(parts[0], path, line)...)
	c := exec.Command(parts[0], args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// EditorLineArgs returns the arguments that open path at line for editor.
// "+N file" works for nano, vi/vim/nvim, emacs, micro, kak, helix uses file:N.
func EditorLineArgs(editor, path string, line int) []string {
	if line <= 0 {
		return []string{path}
	}
	base := editor[strings.LastIndexByte(editor, '/')+1:]
	switch base {
	case "hx", "helix", "code", "codium", "zed":
		if base == "code" || base == "codium" {
			return []string{"--goto", fmt.Sprintf("%s:%d", path, line)}
		}
		return []string{fmt.Sprintf("%s:%d", path, line)}
	}
	return []string{fmt.Sprintf("+%d", line), path}
}

var execCommand = exec.Command
