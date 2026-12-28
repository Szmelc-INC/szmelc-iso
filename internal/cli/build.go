package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-iso/internal/boot"
	"github.com/Szmelc-INC/szmelc-iso/internal/build"
	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/runner"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

// compile validates the active config and turns it into a plan.
func (a *app) compile() (*plan.Plan, spec.Config, build.Dirs, error) {
	var c spec.Config
	env, err := a.needConfig()
	if err != nil {
		return nil, c, build.Dirs{}, err
	}
	fs, err := engine.Validate(env.Config)
	if err != nil {
		return nil, c, build.Dirs{}, err
	}
	reds := 0
	for _, f := range fs {
		if f.Level == "red" {
			reds++
			fmt.Fprintln(os.Stderr, a.st.Red.Render("  red ")+f.Msg)
		}
	}
	if reds > 0 {
		return nil, c, build.Dirs{}, fmt.Errorf("the config has %s to fix first (szmelc-iso validate)", count(reds, "problem"))
	}
	c, _, err = engine.Load(env.Config)
	if err != nil {
		return nil, c, build.Dirs{}, err
	}
	d := build.DefaultDirs(env.Project)
	p, err := build.Compile(c, d)
	return p, c, d, err
}

func count(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// lineTee copies output to the terminal and remembers the last lines.
type lineTee struct {
	out  io.Writer
	tail *runner.Tail
	buf  []byte
}

func (t *lineTee) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	for {
		i := strings.IndexByte(string(t.buf), '\n')
		if i < 0 {
			break
		}
		t.tail.Add(runner.StripANSI(string(t.buf[:i])))
		t.buf = t.buf[i+1:]
	}
	return t.out.Write(p)
}

func (a *app) runPlan(p *plan.Plan, d build.Dirs) error {
	ctx, cancel := signalContext()
	defer cancel()
	if err := os.MkdirAll(d.Out, 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(d.Out, "build.log")
	lf, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer lf.Close()
	tee := &lineTee{out: io.MultiWriter(os.Stdout, lf), tail: runner.NewTail(400)}
	t0 := time.Now()
	r := plan.Runner{Out: tee, Notify: func(e plan.Event) {
		if !e.Done {
			fmt.Fprintf(tee, "%s %s\n", a.st.Heading.Render(fmt.Sprintf(":: [%d/%d]", e.Index+1, e.Total)), e.Step.Title)
		} else if e.Err == nil && e.Elapsed > time.Second {
			fmt.Fprintf(tee, "%s\n", a.st.Muted.Render(fmt.Sprintf("   done in %s", e.Elapsed.Round(time.Second/10))))
		}
	}}
	if err := r.Run(ctx, p); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, a.st.Yellow.Render("interrupted")+" — the next build starts clean")
			return exitErr{130}
		}
		var se *plan.StepError
		if errors.As(err, &se) {
			a.explain(se.Code, tee.tail.Lines())
			fmt.Fprintln(os.Stderr, a.st.Red.Render("error:")+" "+err.Error()+"\n  full log: "+logPath)
			return exitErr{1}
		}
		return err
	}
	fmt.Printf("\n%s in %s\n", a.st.BadgeOK.Render("✓ built"), time.Since(t0).Round(time.Second))
	for _, x := range p.Artifacts {
		size := ""
		if fi, err := os.Stat(x.Path); err == nil {
			size = human(fi.Size())
		}
		fmt.Printf("  %-9s %8s  %s\n", x.Kind, size, x.Path)
	}
	return nil
}

func human(n int64) string {
	f, u := float64(n), "B"
	for _, x := range []string{"KiB", "MiB", "GiB", "TiB"} {
		if f < 1024 {
			break
		}
		f, u = f/1024, x
	}
	if u == "B" {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, u)
}

func (a *app) cmdBuild() *cobra.Command {
	var test, uefi, dry bool
	c := &cobra.Command{
		Use: "build", Aliases: []string{"b"}, GroupID: "build",
		Short: "Build every output the config asks for",
		Long: `Compile the config into a plan and run it. Builds are rootless: everything
that needs root happens inside a private user namespace. The full output is
kept in out/build.log; on failure the likely cause and fixes are printed.`,
		Example: `  szmelc-iso build
  szmelc-iso build --test          # then boot the result in QEMU
  szmelc-iso build --dry-run       # show the steps, change nothing
  szmelc-iso -C ~/iso/desk build   # another project`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, conf, d, err := a.compile()
			if err != nil {
				return err
			}
			if dry {
				return a.showPlan(p, false)
			}
			if err := a.runPlan(p, d); err != nil {
				return err
			}
			if !test {
				return nil
			}
			tested := false
			for _, x := range p.Artifacts {
				if x.Kind == "iso" || x.Kind == "disk" {
					tested = true
					if err := a.bootTest(testOptions(conf, x.Path, uefi)); err != nil {
						return err
					}
				}
			}
			if !tested {
				return errors.New("--test needs a bootable output (iso or disk)")
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&test, "test", "t", false, "boot the result in QEMU afterwards")
	c.Flags().BoolVar(&uefi, "uefi", false, "with --test: boot via UEFI")
	c.Flags().BoolVarP(&dry, "dry-run", "n", false, "print the plan instead of running it")
	return c
}

func (a *app) showPlan(p *plan.Plan, verbose bool) error {
	if a.jsonOut {
		return a.printJSON(p)
	}
	fmt.Println(a.st.Title.Render(p.Title))
	for i, s := range p.Steps {
		fmt.Printf("  %2d  %s  %s\n", i+1, a.st.Muted.Render(fmt.Sprintf("%-6s", s.Where)), s.Title)
		if verbose {
			for _, f := range s.Files {
				fmt.Println(a.st.Muted.Render("        writes " + f.Path))
			}
			for _, l := range strings.Split(strings.TrimRight(s.Script, "\n"), "\n") {
				fmt.Println(a.st.Muted.Render("        " + l))
			}
		}
	}
	fmt.Println(a.st.Heading.Render("outputs:"))
	for _, x := range p.Artifacts {
		fmt.Printf("  %-9s %s\n", x.Kind, x.Path)
	}
	miss := map[string]bool{}
	for _, t := range p.Missing() {
		miss[t.Name] = true
	}
	var have, need []string
	for _, t := range p.Tools {
		if miss[t.Name] {
			need = append(need, t.Name+" ("+t.Pkg+")")
		} else {
			have = append(have, t.Name)
		}
	}
	fmt.Println(a.st.Heading.Render("host tools:") + " " + strings.Join(have, ", "))
	if len(need) > 0 {
		fmt.Println(a.st.Red.Render("missing:") + " " + strings.Join(need, ", "))
	}
	for _, n := range p.Notes {
		fmt.Println(a.st.Yellow.Render("note:") + " " + n)
	}
	return nil
}

func (a *app) cmdPlan() *cobra.Command {
	var script, verbose bool
	c := &cobra.Command{
		Use: "plan", GroupID: "build",
		Short: "Show exactly what a build would do",
		Long: `Compile the config without running anything. --script prints one standalone
bash script that performs the same build on a machine without szmelc-iso.`,
		Example: `  szmelc-iso plan
  szmelc-iso plan -v                # with every command
  szmelc-iso plan --script > build.sh
  szmelc-iso plan --json | jq '.steps[].title'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, _, err := a.compile()
			if err != nil {
				return err
			}
			if script {
				fmt.Print(p.Script())
				return nil
			}
			return a.showPlan(p, verbose)
		},
	}
	c.Flags().BoolVar(&script, "script", false, "print a standalone bash script")
	c.Flags().BoolVarP(&verbose, "verbose", "v", false, "include the commands of every step")
	c.MarkFlagsMutuallyExclusive("script", "verbose")
	return c
}

// testOptions derives what a boot must prove from the config.
func testOptions(c spec.Config, image string, uefi bool) boot.Options {
	c.Defaults()
	o := boot.Options{Image: image, Arch: c.OS.Arch, UEFI: uefi, Network: true, Expect: []string{boot.LoginPrompt}}
	if strings.TrimSpace(c.Hooks["on_first_boot"]) != "" {
		o.Expect = append(o.Expect, boot.FirstBootDone)
	}
	return o
}

func (a *app) bootTest(o boot.Options) error {
	ctx, cancel := signalContext()
	defer cancel()
	if o.Memory == "" {
		o.Memory = firstNonEmpty(os.Getenv("QEMU_MEM"), a.set.QemuMemory)
	}
	fw := "BIOS"
	if o.UEFI || (o.Arch != "x86_64" && o.Arch != "i686") {
		fw = "UEFI"
	}
	if !a.jsonOut {
		fmt.Printf("%s booting %s (%s, %s)\n", a.st.Heading.Render("::"), filepath.Base(o.Image), o.Arch, fw)
	}
	r, err := boot.Run(ctx, o)
	if a.jsonOut {
		if perr := a.printJSON(r); perr != nil {
			return perr
		}
	} else if len(r.Tail) > 0 {
		for _, l := range r.Tail[max(0, len(r.Tail)-12):] {
			fmt.Println(a.st.Muted.Render("  │ " + l))
		}
	}
	if err != nil {
		if r.Log != "" {
			return fmt.Errorf("boot test failed: %w\n  serial log: %s", err, r.Log)
		}
		return fmt.Errorf("boot test failed: %w", err)
	}
	if !a.jsonOut {
		fmt.Printf("%s in %.0f s\n", a.st.BadgeOK.Render("✓ "+fw+" boot verified"), r.Seconds)
	}
	return nil
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// newestImage finds the most recent bootable artifact in dir.
func newestImage(dir string) (string, error) {
	var best string
	var when time.Time
	for _, pat := range []string{"*.iso", "*.img"} {
		ms, _ := filepath.Glob(filepath.Join(dir, pat))
		for _, m := range ms {
			if fi, err := os.Stat(m); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(when) {
				best, when = m, fi.ModTime()
			}
		}
	}
	if best == "" {
		return "", fmt.Errorf("no .iso or .img in %s — run `szmelc-iso build` first", dir)
	}
	return best, nil
}

// imageAndConfig resolves the image argument; without one the project's
// newest image is used and the config says what to expect.
func (a *app) imageAndConfig(args []string) (string, spec.Config, error) {
	var c spec.Config
	if len(args) == 1 {
		return args[0], c, nil
	}
	env, err := a.needConfig()
	if err != nil {
		return "", c, err
	}
	if c, _, err = engine.Load(env.Config); err != nil {
		return "", c, err
	}
	img, err := newestImage(build.DefaultDirs(env.Project).Out)
	return img, c, err
}

func (a *app) cmdTest() *cobra.Command {
	var uefi, offline bool
	var timeout int
	var arch, mem string
	var expect []string
	c := &cobra.Command{
		Use: "test [image]", Aliases: []string{"t", "boot"}, GroupID: "build",
		Short: "Boot an image headless in QEMU and prove it comes up",
		Long: `Boot the newest image of the project (or the given one) headless and watch the
serial console. Success means: a login prompt appeared and, if the config has
an on_first_boot hook, that hook reported success. The image is not modified.`,
		Example: `  szmelc-iso test
  szmelc-iso test --uefi --timeout 600
  szmelc-iso test other.iso --expect 'Welcome to'`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			img, conf, err := a.imageAndConfig(args)
			if err != nil {
				return err
			}
			o := testOptions(conf, img, uefi)
			o.Network = !offline
			o.Memory, o.Timeout = mem, time.Duration(timeout)*time.Second
			if arch != "" {
				o.Arch = arch
			}
			if len(expect) > 0 {
				o.Expect = expect
			}
			return a.bootTest(o)
		},
	}
	c.Flags().BoolVar(&uefi, "uefi", false, "boot via UEFI (needs edk2-ovmf)")
	c.Flags().BoolVar(&offline, "no-network", false, "give the guest no network card")
	c.Flags().IntVar(&timeout, "timeout", 300, "seconds to wait")
	c.Flags().StringVar(&arch, "arch", "", "guest architecture (default: from the config)")
	c.Flags().StringVarP(&mem, "memory", "m", "", "guest memory (default 2G)")
	c.Flags().StringArrayVar(&expect, "expect", nil, "regexp that must appear on the serial console (repeatable)")
	return c
}

func (a *app) cmdRun() *cobra.Command {
	var uefi bool
	var arch, mem string
	c := &cobra.Command{
		Use: "run [image] [-- qemu args…]", GroupID: "build",
		Short: "Boot an image in a QEMU window to use it",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var extra []string
			if n := cmd.ArgsLenAtDash(); n >= 0 {
				args, extra = args[:n], args[n:]
			}
			if len(args) > 1 {
				return errors.New("accepts at most one image (put QEMU arguments after --)")
			}
			img, conf, err := a.imageAndConfig(args)
			if err != nil {
				return err
			}
			o := testOptions(conf, img, uefi)
			o.Window, o.Args, o.Memory = true, extra, firstNonEmpty(mem, a.set.QemuMemory, "4G")
			if arch != "" {
				o.Arch = arch
			}
			ctx, cancel := signalContext()
			defer cancel()
			_, err = boot.Run(ctx, o)
			return err
		},
	}
	c.Flags().BoolVar(&uefi, "uefi", false, "boot via UEFI")
	c.Flags().StringVar(&arch, "arch", "", "guest architecture (default: from the config)")
	c.Flags().StringVarP(&mem, "memory", "m", "", "guest memory (default 4G)")
	return c
}

func (a *app) cmdDistros() *cobra.Command {
	return &cobra.Command{
		Use: "distros", Aliases: []string{"distro", "ls"}, GroupID: "help",
		Short: "List the distributions szmelc-iso can build",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.jsonOut {
				return a.printJSON(distro.All())
			}
			fmt.Println(a.st.Heading.Render(fmt.Sprintf("%-10s %-20s %-8s %-9s %-34s %s", "ID", "NAME", "MANAGER", "INIT", "RELEASES", "ARCHITECTURES")))
			for _, d := range distro.All() {
				var as []string
				for x := range d.Arches {
					as = append(as, x)
				}
				sort.Strings(as)
				fmt.Printf("%s %-20s %-8s %-9s %-34s %s\n", a.st.Key.Render(fmt.Sprintf("%-10s", d.ID)), d.Name, d.Family, d.Init, d.Releases, strings.Join(as, " "))
			}
			fmt.Println(a.st.Muted.Render("\nAnything else: describe it in [distros.<id>] (szmelc-iso docs custom-distros)."))
			return nil
		},
	}
}

// removeTree deletes build output that may belong to mapped sub-uids.
func removeTree(ps ...string) error {
	script := "rm -rf --one-file-system -- " + plan.QuoteAll(ps) + "\n"
	argv := append(plan.NamespaceArgv(plan.NS), "bash", "-c", script)
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cannot remove %s: %v %s", strings.Join(ps, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (a *app) cmdClean() *cobra.Command {
	var out, cache, all bool
	c := &cobra.Command{
		Use: "clean", Aliases: []string{"c"}, GroupID: "build",
		Short: "Remove build scratch; --out also images, --cache also downloads",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			d := build.DefaultDirs(env.Project)
			unlock, err := plan.Lock(build.LockFile(d))
			if err != nil {
				return err
			}
			defer unlock()
			var ps []string
			if es, err := os.ReadDir(d.Work); err == nil && len(es) > 0 {
				if _, err := os.Stat(filepath.Join(d.Work, build.Marker)); err != nil {
					return fmt.Errorf("%s was not created by szmelc-iso; not removing it", d.Work)
				}
				ps = append(ps, d.Work)
			}
			// out/ and the cache are only removed where szmelc-iso puts them.
			for p, want := range map[string]bool{d.Out: out || all, d.Cache: cache || all} {
				if _, err := os.Stat(p); !want || err != nil {
					continue
				}
				if filepath.Dir(p) != env.Project {
					return fmt.Errorf("%s is outside the project; remove it yourself if you mean it", p)
				}
				ps = append(ps, p)
			}
			if len(ps) == 0 {
				fmt.Println("nothing to remove")
				return nil
			}
			sort.Strings(ps)
			if err := removeTree(ps...); err != nil {
				return err
			}
			fmt.Println(a.st.BadgeOK.Render("✓ removed") + " " + strings.Join(ps, " "))
			return nil
		},
	}
	c.Flags().BoolVar(&out, "out", false, "also remove finished images (out/)")
	c.Flags().BoolVar(&cache, "cache", false, "also remove downloaded packages (.build-cache/)")
	c.Flags().BoolVar(&all, "all", false, "remove everything a build created")
	return c
}

// sh runs one ad-hoc namespace script with live output.
func (a *app) sh(title string, tools []plan.Tool, script string) error {
	ctx, cancel := signalContext()
	defer cancel()
	p := &plan.Plan{Title: title, Tools: tools, Steps: []plan.Step{{ID: "run", Title: title, Where: plan.NS, Script: script}}}
	r := plan.Runner{Out: os.Stdout}
	return r.Run(ctx, p)
}

var sqTools = []plan.Tool{{Name: "mksquashfs", Pkg: "squashfs-tools"}, {Name: "unsquashfs", Pkg: "squashfs-tools"}}

func (a *app) cmdSquash() *cobra.Command {
	return &cobra.Command{
		Use: "squash <dir> [out.sfs]", GroupID: "build",
		Short: "Pack a directory into a squashfs image (zstd)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := absp(args[0])
			if fi, err := os.Stat(src); err != nil {
				return err
			} else if !fi.IsDir() {
				return fmt.Errorf("%s is not a directory", src)
			}
			out := src + ".sfs"
			if len(args) == 2 {
				out = absp(args[1])
			}
			return a.sh("squash", sqTools, fmt.Sprintf("mksquashfs %s %s -noappend -comp zstd -Xcompression-level 15 -b 1M -no-progress\n", plan.Quote(src), plan.Quote(out)))
		},
	}
}

func (a *app) cmdUnsquash() *cobra.Command {
	return &cobra.Command{
		Use: "unsquash <img.sfs> [dest]", GroupID: "build",
		Short: "Unpack a squashfs image into a new directory",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			img := absp(args[0])
			if _, err := os.Stat(img); err != nil {
				return err
			}
			dest := strings.TrimSuffix(img, filepath.Ext(img)) + ".d"
			if len(args) == 2 {
				dest = absp(args[1])
			}
			if es, err := os.ReadDir(dest); err == nil && len(es) > 0 {
				return fmt.Errorf("%s exists and is not empty", dest)
			}
			return a.sh("unsquash", sqTools, fmt.Sprintf("unsquashfs -f -no-progress -d %s %s\n", plan.Quote(dest), plan.Quote(img)))
		},
	}
}

func (a *app) cmdFold() *cobra.Command {
	return &cobra.Command{
		Use: "fold <img.sfs> [path]", GroupID: "build",
		Short: "Lift files out of a squashfs (e.g. another ISO's root) into this project",
		Long: `Unpack an image, or one path inside it, into overlay/fold-<name>/ and map that
directory onto / in the config, so the files really end up in the next build.`,
		Example: `  szmelc-iso fold airootfs.sfs etc/skel`,
		Args:    cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := a.needConfig()
			if err != nil {
				return err
			}
			img := absp(args[0])
			if _, err := os.Stat(img); err != nil {
				return err
			}
			sub := ""
			if len(args) == 2 {
				sub = " " + plan.Quote(strings.Trim(args[1], "/"))
			}
			name := "fold-" + build.Slug(strings.TrimSuffix(filepath.Base(img), filepath.Ext(img)))
			dest := filepath.Join(env.Project, "overlay", name)
			if err := a.sh("fold", sqTools, fmt.Sprintf("mkdir -p %[1]s\nunsquashfs -f -no-progress -no-xattrs -d %[1]s %[2]s%[3]s\n", plan.Quote(dest), plan.Quote(img), sub)); err != nil {
				return err
			}
			c, _, err := engine.Load(env.Config)
			if err != nil {
				return err
			}
			for _, f := range c.Files {
				if f.Src == name {
					fmt.Println("updated overlay/" + name + " (already mapped to " + f.Dst + ")")
					return nil
				}
			}
			msg, err := engine.Edit(env.Config, "add", "files", name+" /")
			if err != nil {
				return err
			}
			fmt.Println(msg)
			return nil
		},
	}
}
