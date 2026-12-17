package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/sernik77/szmelc-iso/docs"
	"github.com/sernik77/szmelc-iso/internal/diagnose"
	"github.com/sernik77/szmelc-iso/internal/doctor"
	"github.com/sernik77/szmelc-iso/internal/engine"
	"github.com/sernik77/szmelc-iso/internal/info"
	"github.com/sernik77/szmelc-iso/internal/scaffold"
	"github.com/sernik77/szmelc-iso/internal/settings"
	"github.com/sernik77/szmelc-iso/internal/tui"
)

func (a *app) commands() []*cobra.Command {
	return []*cobra.Command{
		a.cmdInit(), a.cmdTUI(), a.cmdInfo(),
		a.cmdBuild(), a.cmdProfile(), a.cmdTest(), a.cmdClean(), a.cmdSquash(), a.cmdUnsquash(), a.cmdFold(), a.cmdMake(),
		a.cmdValidate(), a.cmdConfig(),
		a.cmdDocs(), a.cmdDoctor(), a.cmdDiagnose(), a.cmdSettings(), a.cmdActions(), a.cmdEngine(),
	}
}

// --- project ------------------------------------------------------------------

func (a *app) cmdInit() *cobra.Command {
	o := scaffold.Options{}
	var list bool
	c := &cobra.Command{
		Use: "init [dir]", Aliases: []string{"new"}, GroupID: "project",
		Short: "Create a new project (config, overlay/, pkgbuilds/, hooks/)",
		Long:  "Scaffold a ready-to-build project from a template. Existing files are never overwritten.",
		Example: `  szmelc-iso init my-distro                         # base template, name from dir
  szmelc-iso init iso --template desktop --name "Szmelc Desktop"
  szmelc-iso init --list                            # show templates`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if list {
				for _, t := range scaffold.Templates {
					fmt.Printf("  %s  %s\n", a.st.Key.Render(fmt.Sprintf("%-8s", t.Name)), t.Desc)
				}
				return nil
			}
			o.Dir = "."
			if len(args) == 1 {
				o.Dir = args[0]
			}
			if o.Name == "" {
				abs, _ := filepath.Abs(o.Dir)
				o.Name = filepath.Base(abs)
			}
			files, err := scaffold.Create(o)
			if err != nil {
				return err
			}
			if a.jsonOut {
				return a.printJSON(map[string]any{"dir": o.Dir, "files": files})
			}
			abs, _ := filepath.Abs(o.Dir)
			fmt.Println(a.st.BadgeOK.Render("✓ project created") + " " + abs)
			for _, f := range files {
				fmt.Println("  " + a.st.Muted.Render("+") + " " + f)
			}
			fmt.Println("\n" + a.st.Heading.Render("next:"))
			fmt.Printf("  cd %s\n  szmelc-iso            %s\n  szmelc-iso build      %s\n  szmelc-iso test       %s\n",
				o.Dir, a.st.Muted.Render("# open the TUI"), a.st.Muted.Render("# build the ISO"), a.st.Muted.Render("# boot it in QEMU"))
			return nil
		},
	}
	f := c.Flags()
	f.StringVarP(&o.Template, "template", "t", "base", "starter: base | minimal | desktop")
	f.StringVarP(&o.Name, "name", "n", "", "OS name (default: directory name)")
	f.StringVarP(&o.Label, "label", "l", "", "ISO volume label, <= 11 chars (default: from name)")
	f.StringVarP(&o.Edition, "edition", "e", "", "edition tag (default: template name)")
	f.BoolVarP(&o.Force, "force", "f", false, "allow a non-empty directory (existing files are kept)")
	f.BoolVar(&list, "list", false, "list templates and exit")
	_ = c.RegisterFlagCompletionFunc("template", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var n []string
		for _, t := range scaffold.Templates {
			n = append(n, t.Name+"\t"+t.Desc)
		}
		return n, cobra.ShellCompDirectiveNoFileComp
	})
	return c
}

func (a *app) runTUI(listActions bool) error {
	env, err := a.getEnv()
	if err != nil {
		return err
	}
	if listActions {
		names, err := tui.ListActions(env.Share)
		if err != nil {
			return err
		}
		for _, n := range names {
			fmt.Println(n)
		}
		return nil
	}
	if a.setErr != nil {
		fmt.Fprintln(os.Stderr, a.st.Yellow.Render("warning: ")+a.setErr.Error())
	}
	return tui.Run(env, a.set)
}

func (a *app) cmdTUI() *cobra.Command {
	var list bool
	c := &cobra.Command{
		Use: "tui", Aliases: []string{"ui"}, GroupID: "project",
		Short: "Open the interactive TUI (also: run szmelc-iso with no arguments)",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return a.runTUI(list) },
	}
	c.Flags().BoolVar(&list, "list-actions", false, "print the make targets the TUI exposes and exit")
	return c
}

func (a *app) cmdInfo() *cobra.Command {
	var sizes bool
	c := &cobra.Command{
		Use: "info", Aliases: []string{"i", "status"}, GroupID: "project",
		Short: "Show the project: identity, counts, paths, last ISO",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			in := info.Gather(env, sizes)
			if a.jsonOut {
				return a.printJSON(in)
			}
			if in.Error != "" {
				return fmt.Errorf("%s", in.Error)
			}
			k := func(s string) string { return a.st.Key.Render(fmt.Sprintf("  %-12s", s)) }
			fmt.Println(a.st.Title.Render(in.Name) + " " + a.st.Muted.Render(in.Edition+" · "+in.Arch+" · label "+in.Label))
			fmt.Println()
			fmt.Println(k("config") + in.Config)
			if len(in.Sources) > 1 {
				for _, s := range in.Sources {
					fmt.Println(k("") + a.st.Muted.Render(filepath.Base(s)))
				}
			}
			fmt.Println(k("project") + in.Project)
			fmt.Println(k("toolkit") + a.st.Muted.Render(in.Share))
			fmt.Println(k("bootmodes") + strings.Join(in.Bootmodes, ", "))
			fmt.Println(k("packages") + fmt.Sprintf("%d repo + %d local", in.Packages, in.LocalPackages))
			fmt.Println(k("files") + fmt.Sprintf("%d mapped", in.Files))
			fmt.Println(k("hooks") + strings.Join(in.Hooks, ", "))
			fmt.Println(k("validation") + a.levels(in.Reds, in.Yellows))
			for _, d := range []struct {
				n string
				d info.Dir
			}{{"work/", in.Work}, {"out/", in.Out}, {"profile/", in.Profile}} {
				fmt.Println(k(d.n) + dirLine(d.d, sizes))
			}
			if len(in.ISOs) == 0 {
				fmt.Println(k("last ISO") + a.st.Muted.Render("none yet — szmelc-iso build"))
			} else {
				i := in.ISOs[0]
				fmt.Println(k("last ISO") + a.st.Green.Render(filepath.Base(i.Path)) + "  " + human(i.Size) + "  " + i.MTime.Format("2006-01-02 15:04"))
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&sizes, "sizes", "s", false, "compute directory sizes (walks work/, slow)")
	return c
}

func dirLine(d info.Dir, sizes bool) string {
	switch {
	case d.Size < 0:
		return d.Path + "  (absent)"
	case sizes:
		return d.Path + "  " + human(d.Size)
	}
	return d.Path
}

func human(n int64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(u), 0
	for m := n / u; m >= u; m /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func (a *app) levels(reds, yellows int) string {
	if reds == 0 && yellows == 0 {
		return a.st.Green.Render("clean")
	}
	return a.st.Red.Render(fmt.Sprintf("%d red", reds)) + ", " + a.st.Yellow.Render(fmt.Sprintf("%d yellow", yellows))
}

// --- build --------------------------------------------------------------------

func (a *app) cmdBuild() *cobra.Command {
	var fs, iso, test, uefi bool
	c := &cobra.Command{
		Use: "build", Aliases: []string{"b"}, GroupID: "build",
		Short: "Build the ISO (validate → profile → local packages → mkarchiso)",
		Long: `Build the ISO from the active config. Runs rootless (no sudo): validation,
profile assembly, local package builds, the on_build hook, then mkarchiso.
On failure the output is scanned and the likely cause and fixes are printed.`,
		Example: `  szmelc-iso build
  szmelc-iso build --test          # then boot it in QEMU
  szmelc-iso -C ~/iso/desk build   # another project`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			target := "build"
			switch {
			case fs:
				target = "build-fs"
			case iso:
				target = "build-iso"
			}
			if err := a.runMake(target); err != nil {
				return err
			}
			if test {
				return a.runMake("test", uefiVar(uefi)...)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&fs, "fs", false, "build only the root filesystem")
	c.Flags().BoolVar(&iso, "iso", false, "only (re)pack the ISO from an assembled profile")
	c.Flags().BoolVarP(&test, "test", "t", false, "boot the result in QEMU afterwards")
	c.Flags().BoolVar(&uefi, "uefi", false, "with --test: boot via UEFI (OVMF)")
	c.MarkFlagsMutuallyExclusive("fs", "iso")
	return c
}

func uefiVar(u bool) []string {
	if u {
		return []string{"UEFI=1"}
	}
	return nil
}

func (a *app) cmdProfile() *cobra.Command {
	return &cobra.Command{
		Use: "profile", GroupID: "build",
		Short: "Assemble the archiso profile/ without building (inspect what mkarchiso gets)",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return a.runMake("profile") },
	}
}

func (a *app) cmdTest() *cobra.Command {
	var uefi bool
	var timeout int
	var iso string
	c := &cobra.Command{
		Use: "test", Aliases: []string{"t", "boot"}, GroupID: "build",
		Short: "Boot the latest ISO headless in QEMU and wait for a login prompt",
		Example: `  szmelc-iso test
  szmelc-iso test --uefi --timeout 600`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			vars := uefiVar(uefi)
			if timeout > 0 {
				vars = append(vars, "QEMU_TIMEOUT="+strconv.Itoa(timeout))
			}
			if iso != "" {
				abs, _ := filepath.Abs(iso)
				vars = append(vars, "ISO="+abs)
			}
			return a.runMake("test", vars...)
		},
	}
	c.Flags().BoolVar(&uefi, "uefi", false, "boot via UEFI (needs edk2-ovmf)")
	c.Flags().IntVar(&timeout, "timeout", 0, "seconds to wait for the prompt (default 300)")
	c.Flags().StringVar(&iso, "iso", "", "boot this ISO instead of the newest in out/")
	return c
}

func (a *app) cmdClean() *cobra.Command {
	var dist bool
	c := &cobra.Command{
		Use: "clean", Aliases: []string{"c"}, GroupID: "build",
		Short: "Remove build scratch (work/, profile/); --dist also out/ and caches",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dist {
				return a.runMake("distclean")
			}
			return a.runMake("clean")
		},
	}
	c.Flags().BoolVar(&dist, "dist", false, "also remove out/ (built ISOs) and .build-cache/")
	return c
}

func (a *app) cmdSquash() *cobra.Command {
	return &cobra.Command{
		Use: "squash <dir> [out.sfs]", GroupID: "build",
		Short: "Pack a directory into a squashfs image (zstd)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			vars := []string{"SRC=" + absp(args[0])}
			if len(args) == 2 {
				vars = append(vars, "SFS="+absp(args[1]))
			}
			return a.runMake("squash", vars...)
		},
	}
}

func (a *app) cmdUnsquash() *cobra.Command {
	return &cobra.Command{
		Use: "unsquash <img.sfs> [dest]", GroupID: "build",
		Short: "Unpack a squashfs image",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			vars := []string{"SFS=" + absp(args[0])}
			if len(args) == 2 {
				vars = append(vars, "DEST="+absp(args[1]))
			}
			return a.runMake("unsquash", vars...)
		},
	}
}

func (a *app) cmdFold() *cobra.Command {
	return &cobra.Command{
		Use: "fold <img.sfs> [subpath]", GroupID: "build",
		Short: "Lift files out of a squashfs (e.g. another ISO's rootfs) into overlay/",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			vars := []string{"SFS=" + absp(args[0])}
			if len(args) == 2 {
				vars = append(vars, "SUB="+args[1])
			}
			return a.runMake("fold", vars...)
		},
	}
}

func absp(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

func (a *app) cmdMake() *cobra.Command {
	return &cobra.Command{
		Use: "make <target> [VAR=value…]", GroupID: "build",
		Short:              "Run any toolkit make target with the resolved config/project",
		DisableFlagParsing: true,
		Args:               cobra.MinimumNArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			env, err := a.getEnv()
			if err != nil || len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			n, _ := tui.ListActions(env.Share)
			return n, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error { return a.runMake(args[0], args[1:]...) },
	}
}

// --- config -------------------------------------------------------------------

func (a *app) cmdValidate() *cobra.Command {
	return &cobra.Command{
		Use: "validate", Aliases: []string{"v", "lint", "check"}, GroupID: "config",
		Short: "Check the config: red = will break the build, yellow = suspicious",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			fs, err := engine.Validate(env.Config)
			if err != nil {
				return err
			}
			reds, yellows := engine.Counts(fs)
			if a.jsonOut {
				if fs == nil {
					fs = []engine.Finding{}
				}
				_ = a.printJSON(map[string]any{"config": env.Config, "findings": fs, "reds": reds, "yellows": yellows})
			} else {
				a.printFindings(fs)
				fmt.Printf("\n%s  %s\n", a.levels(reds, yellows), a.st.Muted.Render(env.Config))
			}
			if reds > 0 {
				return exitErr{1}
			}
			return nil
		},
	}
}

func (a *app) printFindings(fs []engine.Finding) {
	if len(fs) == 0 {
		fmt.Println(a.st.BadgeOK.Render("✓ config OK") + " no issues found")
		return
	}
	w := 0
	for _, f := range fs {
		if len(f.Key) > w {
			w = len(f.Key)
		}
	}
	for _, lvl := range []string{"red", "yellow"} {
		for _, f := range fs {
			if f.Level != lvl {
				continue
			}
			badge := a.st.BadgeRed.Render(" RED  ")
			if lvl == "yellow" {
				badge = a.st.BadgeYellow.Render(" WARN ")
			}
			fmt.Printf("%s %s  %s\n", badge, a.st.Key.Render(fmt.Sprintf("%-*s", w, f.Key)), f.Msg)
		}
	}
}

func (a *app) cmdConfig() *cobra.Command {
	c := &cobra.Command{
		Use: "config", Aliases: []string{"cfg"}, GroupID: "config",
		Short: "Read and edit the config (comment-preserving, merge-aware)",
		Long: `Read and edit the active config without opening an editor.

Edits are text patches: comments and layout survive. Every edit is re-parsed
and checked against the merged result; on any mismatch nothing is changed.
In a config.d/ project, edits land in the file that defines the key.`,
		Example: `  szmelc-iso config get os.name
  szmelc-iso config set os.label MYDISTRO
  szmelc-iso config set os.bootmodes bios.syslinux,uefi.systemd-boot
  szmelc-iso config add pacman.packages htop btop
  szmelc-iso config rm  pacman.packages nano
  szmelc-iso config add pacman.repos 'myrepo=https://repo.example.com/$arch'
  szmelc-iso config add files 'src=etc/motd dst=/etc/motd mode=0644'
  szmelc-iso config unset files[1]
  szmelc-iso config set hooks.on_build "$(cat hooks/build.sh)"
  szmelc-iso config edit os.label          # open $EDITOR at that line
  szmelc-iso config keys                   # every key, documented`,
	}
	keyComp := func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return a.valueCompletions(args[0]), cobra.ShellCompDirectiveNoFileComp
		}
		var ks []string
		for _, k := range engine.Keys() {
			if !strings.Contains(k.Key, "[]") {
				ks = append(ks, k.Key+"\t"+k.Title)
			}
		}
		return ks, cobra.ShellCompDirectiveNoFileComp
	}
	edit := func(op, use, short string, nargs int) *cobra.Command {
		return &cobra.Command{
			Use: use, Short: short, Args: cobra.MinimumNArgs(nargs), ValidArgsFunction: keyComp,
			RunE: func(cmd *cobra.Command, args []string) error {
				env, err := a.needConfig()
				if err != nil {
					return err
				}
				vals := args[1:]
				if op == "set" || op == "unset" {
					vals = []string{strings.Join(args[1:], " ")}
				}
				for _, v := range vals {
					if op == "unset" {
						v = ""
					}
					msg, err := engine.Edit(env.Config, op, args[0], v)
					if err != nil {
						return err
					}
					fmt.Println(a.st.Green.Render("✓ ") + msg)
				}
				fs, _ := engine.Validate(env.Config)
				for _, f := range fs {
					if f.Key == args[0] || strings.HasPrefix(f.Key, args[0]+".") || strings.HasPrefix(f.Key, args[0]+"[") {
						lvl := a.st.Yellow.Render("! ")
						if f.Level == "red" {
							lvl = a.st.Red.Render("✗ ")
						}
						fmt.Println(lvl + f.Msg)
					}
				}
				return nil
			},
		}
	}
	setC := edit("set", "set <key> <value>", "Set a value (lists: comma/space separated or a TOML array)", 2)
	unsetC := edit("unset", "unset <key>", "Remove a key or a [[files]] entry (files[N])", 1)
	unsetC.Args = cobra.ExactArgs(1)
	addC := edit("add", "add <key> <value>…", "Append to a list (packages, bootmodes, repos, files)", 2)
	rmC := edit("rm", "rm <key> <value>…", "Remove items from a list (repos by name, files by src or index)", 2)

	get := &cobra.Command{
		Use: "get <key>", Short: "Print a value (lists one item per line)", Args: cobra.ExactArgs(1), ValidArgsFunction: keyComp,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			v, ok, err := engine.Get(env.Config, args[0])
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%s is not set", args[0])
			}
			if a.jsonOut {
				return a.printJSON(v)
			}
			switch t := v.(type) {
			case string:
				fmt.Println(t)
			case []any:
				allStr := true
				for _, e := range t {
					if s, ok := e.(string); ok {
						fmt.Println(s)
					} else {
						allStr = false
					}
				}
				if !allStr {
					return a.printJSON(t)
				}
			default:
				return a.printJSON(t)
			}
			return nil
		},
	}
	show := &cobra.Command{
		Use: "show", Aliases: []string{"resolve"}, Short: "Print the merged config (TOML; --json for JSON)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			if a.jsonOut {
				cfg, _, err := engine.Resolve(env.Config)
				if err != nil {
					return err
				}
				return a.printJSON(cfg)
			}
			return a.engine("merge", env.Config)
		},
	}
	keys := &cobra.Command{
		Use: "keys [key]", Short: "Document every config key (type, meaning, allowed values)", Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: keyComp,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				ki, ok := engine.Lookup(args[0])
				if !ok {
					return fmt.Errorf("unknown key %q", args[0])
				}
				if a.jsonOut {
					return a.printJSON(ki)
				}
				fmt.Println(a.st.Title.Render(ki.Key) + " " + a.st.Muted.Render(string(ki.Kind)))
				fmt.Println("\n" + wrap(ki.Help, 78, ""))
				if len(ki.Choices) > 0 {
					fmt.Println("\n" + a.st.Heading.Render("allowed:") + " " + strings.Join(ki.Choices, ", "))
				}
				if len(ki.Deprecated) > 0 {
					var d []string
					for o, n := range ki.Deprecated {
						d = append(d, o+" → "+n)
					}
					sort.Strings(d)
					fmt.Println(a.st.Heading.Render("deprecated:") + "\n  " + strings.Join(d, "\n  "))
				}
				if ki.Example != "" {
					fmt.Println("\n" + a.st.Heading.Render("example:") + "\n" + a.st.Silver.Render(ki.Example))
				}
				return nil
			}
			ks := engine.Keys()
			if a.jsonOut {
				return a.printJSON(ks)
			}
			for _, k := range ks {
				req := ""
				if k.Required {
					req = a.st.Red.Render(" *")
				}
				fmt.Printf("  %s %s %s%s\n", a.st.Key.Render(fmt.Sprintf("%-24s", k.Key)), a.st.Muted.Render(fmt.Sprintf("%-9s", k.Kind)), k.Title, req)
			}
			fmt.Println("\n" + a.st.Muted.Render("details: szmelc-iso config keys <key>   ·   * = required"))
			return nil
		},
	}
	editC := &cobra.Command{
		Use: "edit [key]", Short: "Open the config in $EDITOR, at the line that sets <key>", Args: cobra.MaximumNArgs(1), ValidArgsFunction: keyComp,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			file, line := env.Config, 0
			if st, err := os.Stat(file); err == nil && st.IsDir() {
				srcs, _ := filepath.Glob(filepath.Join(file, "*.toml"))
				sort.Strings(srcs)
				if len(srcs) > 0 {
					file = srcs[0]
				}
			}
			if len(args) == 1 {
				o, err := engine.LoadOutline(env.Config)
				if err != nil {
					return err
				}
				found := false
				for _, it := range o.Items {
					if it.ID == args[0] || it.ID == strings.TrimSuffix(args[0], ".") {
						file, line, found = it.File, it.Line, true
						break
					}
				}
				if !found {
					return fmt.Errorf("%s is not set in any file (add it with `szmelc-iso config set`)", args[0])
				}
			}
			return a.openEditor(file, line)
		},
	}
	pathC := &cobra.Command{
		Use: "path", Short: "Print the resolved config, project and toolkit paths", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.getEnv()
			if err != nil {
				return err
			}
			if a.jsonOut {
				return a.printJSON(env)
			}
			fmt.Printf("config   %s\nproject  %s\ntoolkit  %s\nbinary   %s\nsettings %s\n", orNone(env.Config), orNone(env.Project), env.Share, env.Bin, a.set.Path)
			return nil
		},
	}
	merge := &cobra.Command{
		Use: "merge [-o file]", Short: "Collapse a config.d/ into one TOML document", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			out, _ := cmd.Flags().GetString("output")
			if out != "" {
				return a.engine("merge", env.Config, "-o", out)
			}
			return a.engine("merge", env.Config)
		},
	}
	merge.Flags().StringP("output", "o", "", "write to a file instead of stdout")
	split := &cobra.Command{
		Use: "split [outdir]", Short: "Explode one TOML file into config.d/ per-section files", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			out := filepath.Join(filepath.Dir(env.Config), "config.d")
			if len(args) == 1 {
				out = args[0]
			}
			return a.engine("split", env.Config, out)
		},
	}
	c.AddCommand(get, setC, unsetC, addC, rmC, show, keys, editC, pathC, merge, split)
	return c
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func (a *app) valueCompletions(key string) []string {
	ki, ok := engine.Lookup(key)
	if !ok {
		return nil
	}
	if len(ki.Choices) > 0 {
		return ki.Choices
	}
	if env, err := a.needConfig(); err == nil {
		if v, ok, _ := engine.Get(env.Config, key); ok {
			var out []string
			if arr, ok := v.([]any); ok {
				for _, e := range arr {
					if s, ok := e.(string); ok {
						out = append(out, s)
					}
				}
			}
			return out
		}
	}
	return nil
}

func (a *app) engine(args ...string) error {
	if code := engine.Run(args); code != 0 {
		return exitErr{code}
	}
	return nil
}

// cmdEngine is the low-level interface the bash pipeline uses.
func (a *app) cmdEngine() *cobra.Command {
	return &cobra.Command{
		Use: "engine <cmd> <path> …", Hidden: true, DisableFlagParsing: true,
		Short: "Low-level config engine (used by lib/*.sh; see `szmelc-iso engine help`)",
		RunE:  func(cmd *cobra.Command, args []string) error { return a.engine(args...) },
	}
}

// --- help & tools -------------------------------------------------------------

func (a *app) cmdDocs() *cobra.Command {
	var raw bool
	var search string
	c := &cobra.Command{
		Use: "docs [topic]", Aliases: []string{"doc", "man", "guide"}, GroupID: "help",
		Short: "Read the manual: guides, reference, troubleshooting",
		Example: `  szmelc-iso docs                 # list topics
  szmelc-iso docs quickstart
  szmelc-iso docs trouble         # unique prefix is enough
  szmelc-iso docs --search bootmodes`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			var ts []string
			for _, t := range docs.Topics() {
				ts = append(ts, t.ID+"\t"+t.Title)
			}
			return ts, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if search != "" {
				hits := docs.Search(search)
				if len(hits) == 0 {
					return fmt.Errorf("no topic mentions %q", search)
				}
				for _, t := range hits {
					fmt.Printf("  %s %s\n", a.st.Key.Render(fmt.Sprintf("%-16s", t.ID)), t.Title)
				}
				return nil
			}
			if len(args) == 0 {
				if a.jsonOut {
					return a.printJSON(docs.Topics())
				}
				group := ""
				for _, t := range docs.Topics() {
					if t.Group != group {
						group = t.Group
						fmt.Println("\n" + a.st.Heading.Render(group))
					}
					fmt.Printf("  %s %s\n", a.st.Key.Render(fmt.Sprintf("%-16s", t.ID)), t.Summary)
				}
				fmt.Println("\n" + a.st.Muted.Render("read one: szmelc-iso docs <topic>   ·   in the TUI: F1 or ?"))
				return nil
			}
			t, body, ok := docs.Get(args[0])
			if !ok {
				return fmt.Errorf("no such topic %q (list: szmelc-iso docs)", args[0])
			}
			_ = t
			if raw || !a.color {
				fmt.Print(body)
				return nil
			}
			out, err := RenderMarkdown(body, 100, true)
			if err != nil {
				fmt.Print(body)
				return nil
			}
			return page(out)
		},
	}
	c.Flags().BoolVar(&raw, "raw", false, "print the markdown source")
	c.Flags().StringVarP(&search, "search", "s", "", "list topics mentioning a word")
	return c
}

// RenderMarkdown renders with glamour in the house dark style.
func RenderMarkdown(md string, width int, color bool) (string, error) {
	opts := []glamour.TermRendererOption{glamour.WithWordWrap(width)}
	if color {
		opts = append(opts, glamour.WithStylesFromJSONBytes([]byte(tui.GlamourStyle)))
	} else {
		opts = append(opts, glamour.WithStandardStyle("notty"))
	}
	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return "", err
	}
	return r.Render(md)
}

// page pipes long output through $PAGER (less -R) when on a terminal.
func page(s string) error {
	if strings.Count(s, "\n") < 40 {
		fmt.Print(s)
		return nil
	}
	pager := os.Getenv("PAGER")
	if pager == "" {
		pager = "less -R"
	}
	parts := SplitArgs(pager)
	c := execCommand(parts[0], parts[1:]...)
	c.Stdin = strings.NewReader(s)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		fmt.Print(s)
	}
	return nil
}

func (a *app) cmdDoctor() *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Aliases: []string{"dr", "preflight"}, GroupID: "help",
		Short: "Check the host: tools, rootless sandbox, firmware, disk, config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.getEnv()
			if err != nil {
				return err
			}
			r := doctor.Run(env)
			if a.jsonOut {
				_ = a.printJSON(r)
			} else {
				group := ""
				for _, c := range r.Checks {
					if c.Group != group {
						group = c.Group
						fmt.Println("\n" + a.st.Heading.Render(group))
					}
					mark := map[doctor.Status]string{doctor.OK: a.st.Green.Render("✓"), doctor.Warn: a.st.Yellow.Render("!"),
						doctor.Fail: a.st.Red.Render("✗"), doctor.Info: a.st.Key.Render("i")}[c.Status]
					fmt.Printf("  %s %-22s %s\n", mark, c.Name, a.st.Silver.Render(c.Detail))
					if c.Fix != "" {
						fmt.Printf("    %s %s\n", a.st.Muted.Render("fix:"), c.Fix)
					}
				}
				fmt.Printf("\n%d failed, %d warning(s)\n", r.Fails, r.Warns)
			}
			if r.Fails > 0 {
				return exitErr{1}
			}
			return nil
		},
	}
}

func (a *app) cmdDiagnose() *cobra.Command {
	return &cobra.Command{
		Use: "diagnose [logfile|-]", Aliases: []string{"explain", "why"}, GroupID: "help",
		Short: "Explain a failed build log (pacman, makepkg, mkarchiso, QEMU errors)",
		Example: `  szmelc-iso build 2>&1 | tee build.log; szmelc-iso diagnose build.log
  journalctl -b | szmelc-iso diagnose -`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var r io.Reader = os.Stdin
			if len(args) == 1 && args[0] != "-" {
				f, err := os.Open(args[0])
				if err != nil {
					return err
				}
				defer f.Close()
				r = f
			}
			var lines []string
			sc := bufio.NewScanner(r)
			sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
			for sc.Scan() {
				lines = append(lines, sc.Text())
			}
			ds := diagnose.Scan(lines)
			if a.jsonOut {
				if ds == nil {
					ds = []diagnose.Diagnosis{}
				}
				return a.printJSON(ds)
			}
			if len(ds) == 0 {
				fmt.Println("no known failure pattern found (" + strconv.Itoa(len(lines)) + " lines read)")
				return nil
			}
			for _, d := range ds {
				fmt.Println(a.renderDiagnosis(d) + "\n")
			}
			return nil
		},
	}
}

func (a *app) cmdSettings() *cobra.Command {
	c := &cobra.Command{
		Use: "settings", GroupID: "help",
		Short: "Your preferences file: editor, theme colors, command aliases",
	}
	c.AddCommand(&cobra.Command{
		Use: "path", Short: "Print the settings file location", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { fmt.Println(settings.Path()); return nil },
	}, &cobra.Command{
		Use: "init", Short: "Write a commented settings file (never overwrites)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p := settings.Path()
			if _, err := os.Stat(p); err == nil {
				return fmt.Errorf("%s already exists", p)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, []byte(settings.Example), 0o644); err != nil {
				return err
			}
			fmt.Println(a.st.Green.Render("✓ ") + "wrote " + p)
			return nil
		},
	}, &cobra.Command{
		Use: "show", Short: "Print the effective settings", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.setErr != nil {
				return a.setErr
			}
			if a.jsonOut {
				return a.printJSON(a.set)
			}
			fmt.Printf("file      %s\neditor    %s\nconfirm   %v\nmouse     %v\nlog_lines %d\n", a.set.Path, a.set.EditorCmd(), a.set.ConfirmOn(), a.set.MouseOn(), a.set.Scrollback())
			if len(a.set.Aliases) > 0 {
				fmt.Println(a.st.Heading.Render("aliases"))
				for _, n := range a.set.AliasNames() {
					fmt.Printf("  %s = %s\n", a.st.Key.Render(n), a.set.Aliases[n])
				}
			}
			return nil
		},
	}, &cobra.Command{
		Use: "edit", Short: "Open the settings file in your editor", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p := settings.Path()
			if _, err := os.Stat(p); err != nil {
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(settings.Example), 0o644)
			}
			return a.openEditor(p, 0)
		},
	})
	return c
}

func (a *app) cmdActions() *cobra.Command {
	return &cobra.Command{
		Use: "actions", GroupID: "help", Hidden: true,
		Short: "List every make target the toolkit exposes (what the TUI action menu runs)",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return a.runTUI(true) },
	}
}

var _ = time.Now
var _ = lipgloss.Width
