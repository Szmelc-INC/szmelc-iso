package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-iso/internal/build"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

func (a *app) cmdSnapshot() *cobra.Command {
	o := build.SnapshotOptions{}
	var dir string
	var dry bool
	c := &cobra.Command{
		Use: "snapshot", Aliases: []string{"remaster"}, GroupID: "project",
		Short: "Turn an installed system into a bootable image",
		Long: `Capture a running (or mounted) system, of any distribution, as a live image.

  reset   (default) safe to share: no accounts, homes, passwords, SSH host keys,
          network secrets, logs or machine ids
  clone   a personal copy with accounts and homes; contains your secrets

The source is only read. Capturing / needs root and asks through pkexec.`,
		Example: `  szmelc-iso snapshot                          # this machine, shareable ISO
  szmelc-iso snapshot --mode clone --output disk --disk-size 64G
  szmelc-iso snapshot --root /mnt/other --dry-run
  szmelc-iso snapshot --exclude '/opt/games/*' --user live`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			d := build.Dirs{Project: abs, Work: abs + "/work", Out: abs + "/out", Cache: abs + "/.build-cache"}
			p, err := build.CompileSnapshot(o, d)
			if err != nil {
				return err
			}
			if dry {
				return a.showPlan(p, false)
			}
			for _, n := range p.Notes {
				fmt.Fprintln(os.Stderr, a.st.Yellow.Render("note: ")+n)
			}
			root := o.Root
			if root == "" {
				root = "/"
			}
			if r, err := filepath.Abs(root); err == nil && r == "/" && os.Geteuid() != 0 {
				return a.elevate(cmd)
			}
			return a.runPlan(p, d)
		},
	}
	f := c.Flags()
	f.StringVar(&o.Root, "root", "/", "root directory of the system to capture")
	f.StringVar(&o.Mode, "mode", build.SnapshotReset, "reset | clone")
	f.StringVarP(&o.Name, "name", "n", "", "name of the image (default: from os-release)")
	f.StringVarP(&o.Label, "label", "l", "", "volume label, at most 11 characters")
	f.StringSliceVarP(&o.Outputs, "output", "o", []string{"iso"}, "iso, disk, tar, squashfs, oci")
	f.StringVar(&o.Compression, "compression", "zstd", strings.Join(spec.Compressions, " | "))
	f.StringVar(&o.DiskSize, "disk-size", "", "size of the disk output (default 8G)")
	f.StringArrayVarP(&o.Exclude, "exclude", "x", nil, "leave out paths matching this pattern (repeatable)")
	f.StringVar(&o.LiveUser, "user", "", "reset mode: create this passwordless user")
	f.BoolVar(&o.Installer, "installer", false, "ship szmelcinstall, to install the image onto a disk")
	f.StringSliceVar(&o.Cmdline, "cmdline", nil, "extra kernel arguments")
	f.StringVarP(&dir, "dir", "d", ".", "where work/ and out/ go")
	f.BoolVar(&dry, "dry-run", false, "print the plan instead of running it")
	for k, v := range map[string][]string{"mode": {"reset", "clone"}, "output": spec.Outputs, "compression": spec.Compressions} {
		v := v
		_ = c.RegisterFlagCompletionFunc(k, func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return v, cobra.ShellCompDirectiveNoFileComp
		})
	}
	return c
}

// elevate runs this same command line as root through polkit. pkexec resets
// the working directory, so --dir is passed as an absolute path.
func (a *app) elevate(cmd *cobra.Command) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{exe}
	for _, x := range os.Args[1:] {
		args = append(args, x)
	}
	dir, _ := cmd.Flags().GetString("dir")
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	args = append(args, "--dir", dir)
	fmt.Fprintln(os.Stderr, "Capturing / needs root; asking through pkexec.")
	c := exec.Command("pkexec", args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return exitErr{ee.ExitCode()}
		}
		return fmt.Errorf("pkexec: %w", err)
	}
	return nil
}
