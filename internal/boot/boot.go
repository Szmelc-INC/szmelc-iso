// Package boot starts images in QEMU, either headless (watching the serial
// console for proof that the system really came up) or in a window.
package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Options select what to boot and what counts as success.
type Options struct {
	Image   string
	Arch    string
	UEFI    bool
	Memory  string // default 2G
	CPUs    int    // default 2
	Timeout time.Duration
	Expect  []string // serial regexps that must all appear; default: a login prompt
	Log     string   // serial log path (default: next to the image)
	Window  bool     // interactive run instead of a headless test
	Network bool
	Args    []string // extra QEMU arguments
}

// Result of a headless boot.
type Result struct {
	OK      bool     `json:"ok"`
	Seconds float64  `json:"seconds"`
	Missing []string `json:"missing,omitempty"`
	Log     string   `json:"log"`
	Tail    []string `json:"tail"`
}

// LoginPrompt matches the console login prompt of every supported system.
const LoginPrompt = `(?m)^\S.* login: ?|^\[?root@\S+.*[#$] ?$`

// FirstBootDone is printed by the on_first_boot wrapper.
const FirstBootDone = `szmelc: first-boot hook done`

const firstBootFailed = "szmelc: first-boot hook FAILED"

type fw struct{ code, vars string }

var firmware = map[string][]fw{
	"x86_64": {{"/usr/share/edk2/x64/OVMF_CODE.4m.fd", "/usr/share/edk2/x64/OVMF_VARS.4m.fd"},
		{"/usr/share/OVMF/OVMF_CODE_4M.fd", "/usr/share/OVMF/OVMF_VARS_4M.fd"},
		{"/usr/share/OVMF/OVMF_CODE.fd", "/usr/share/OVMF/OVMF_VARS.fd"}},
	"aarch64": {{"/usr/share/edk2/aarch64/QEMU_EFI.fd", "/usr/share/edk2/aarch64/QEMU_VARS.fd"},
		{"/usr/share/edk2/aarch64/QEMU_CODE.fd", "/usr/share/edk2/aarch64/QEMU_VARS.fd"},
		{"/usr/share/AAVMF/AAVMF_CODE.fd", "/usr/share/AAVMF/AAVMF_VARS.fd"}},
	"riscv64": {{"/usr/share/edk2/riscv64/RISCV_VIRT_CODE.fd", "/usr/share/edk2/riscv64/RISCV_VIRT_VARS.fd"}},
}

func findFirmware(arch string) (fw, error) {
	for _, f := range firmware[arch] {
		if _, err := os.Stat(f.code); err == nil {
			return f, nil
		}
	}
	return fw{}, fmt.Errorf("no UEFI firmware for %s on this host (Arch: edk2-ovmf, edk2-aarch64, edk2-riscv64)", arch)
}

// Command builds the QEMU argv. varsCopy is a writable NVRAM file or "".
func Command(o Options, serial, varsCopy string) ([]string, error) {
	bin := "qemu-system-" + map[string]string{"i686": "i386", "armv7": "arm"}[o.Arch]
	if bin == "qemu-system-" {
		bin += o.Arch
	}
	a := []string{bin}
	native := o.Arch == hostArch()
	kvm := false
	if f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0); err == nil {
		f.Close()
		kvm = native
	}
	switch o.Arch {
	case "x86_64", "i686":
		// The in-kernel irqchip loses firmware timer interrupts on some hosts:
		// any UEFI boot menu countdown then freezes at random.
		if kvm {
			a = append(a, "-machine", "q35,kernel-irqchip=split", "-enable-kvm", "-cpu", "host")
		} else {
			a = append(a, "-machine", "q35", "-cpu", "max")
		}
	default:
		if kvm {
			a = append(a, "-machine", "virt", "-enable-kvm", "-cpu", "host")
		} else {
			a = append(a, "-machine", "virt", "-cpu", "max")
		}
	}
	mem, cpus := o.Memory, o.CPUs
	if mem == "" {
		mem = "2G"
	}
	if cpus <= 0 {
		cpus = 2
	}
	a = append(a, "-m", mem, "-smp", strconv.Itoa(cpus), "-no-reboot")
	if o.UEFI || (o.Arch != "x86_64" && o.Arch != "i686") {
		f, err := findFirmware(o.Arch)
		if err != nil {
			return nil, err
		}
		a = append(a, "-drive", "if=pflash,format=raw,unit=0,readonly=on,file="+esc(f.code))
		if varsCopy != "" {
			a = append(a, "-drive", "if=pflash,format=raw,unit=1,file="+esc(varsCopy))
		}
	}
	if strings.HasSuffix(o.Image, ".iso") {
		if o.Arch == "x86_64" || o.Arch == "i686" {
			a = append(a, "-cdrom", o.Image, "-boot", "d")
		} else {
			a = append(a, "-device", "virtio-scsi-pci", "-drive", "if=none,id=cd,media=cdrom,readonly=on,format=raw,file="+esc(o.Image), "-device", "scsi-cd,drive=cd")
		}
	} else {
		format := "raw"
		if strings.HasSuffix(o.Image, ".qcow2") {
			format = "qcow2"
		}
		// snapshot=on: testing an image must never modify it.
		a = append(a, "-drive", "if=virtio,snapshot=on,format="+format+",file="+esc(o.Image))
	}
	if o.Network || o.Window {
		a = append(a, "-nic", "user,model=virtio-net-pci")
	} else {
		a = append(a, "-nic", "none")
	}
	if !o.Window {
		a = append(a, "-display", "none", "-monitor", "none", "-serial", "file:"+serial)
	}
	return append(a, o.Args...), nil
}

// esc doubles commas, QEMU's option separator.
func esc(p string) string { return strings.ReplaceAll(p, ",", ",,") }

func hostArch() string {
	if b, err := os.ReadFile("/proc/sys/kernel/arch"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "x86_64"
}

var ansiRe = regexp.MustCompile(`\x1b(\[[0-9;?=]*[A-Za-z]|\][^\x07]*\x07|[()][A-Z0-9])`)

// Clean strips terminal control sequences from serial output.
func Clean(b []byte) string {
	return strings.ReplaceAll(ansiRe.ReplaceAllString(string(b), ""), "\r", "")
}

func prepareVars(o Options) (string, func(), error) {
	if !o.UEFI && (o.Arch == "x86_64" || o.Arch == "i686") {
		return "", func() {}, nil
	}
	f, err := findFirmware(o.Arch)
	if err != nil {
		return "", nil, err
	}
	b, err := os.ReadFile(f.vars)
	if err != nil {
		return "", nil, err
	}
	t, err := os.CreateTemp("", "szmelc-nvram-*.fd")
	if err != nil {
		return "", nil, err
	}
	defer t.Close()
	if _, err := t.Write(b); err != nil {
		return "", nil, err
	}
	return t.Name(), func() { os.Remove(t.Name()) }, nil
}

// Run boots the image. Headless runs return once every expectation was seen,
// the guest stopped, or the timeout expired.
func Run(ctx context.Context, o Options) (Result, error) {
	var res Result
	img, err := filepath.Abs(o.Image)
	if err != nil {
		return res, err
	}
	if fi, err := os.Stat(img); err != nil {
		return res, err
	} else if !fi.Mode().IsRegular() {
		return res, fmt.Errorf("%s is not a regular file", img)
	}
	o.Image = img
	if o.Arch == "" {
		o.Arch = "x86_64"
	}
	vars, done, err := prepareVars(o)
	if err != nil {
		return res, err
	}
	defer done()
	if o.Log == "" {
		o.Log = img + ".serial.log"
	}
	argv, err := Command(o, o.Log, vars)
	if err != nil {
		return res, err
	}
	if _, err := exec.LookPath(argv[0]); err != nil {
		return res, fmt.Errorf("%s not found (Arch: qemu-base, or qemu-system-%s)", argv[0], o.Arch)
	}
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if o.Window {
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		return res, c.Run()
	}
	var errOut strings.Builder
	c.Stderr = &errOut
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	_ = os.Remove(o.Log)
	res.Log = o.Log

	expect := o.Expect
	if len(expect) == 0 {
		expect = []string{LoginPrompt}
	}
	var res2 []*regexp.Regexp
	for _, e := range expect {
		r, err := regexp.Compile(e)
		if err != nil {
			return res, fmt.Errorf("bad expectation %q: %w", e, err)
		}
		res2 = append(res2, r)
	}
	if o.Timeout <= 0 {
		o.Timeout = 5 * time.Minute
	}
	start := time.Now()
	if err := c.Start(); err != nil {
		return res, err
	}
	exited := make(chan error, 1)
	go func() { exited <- c.Wait() }()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(o.Timeout)
	var stop error
loop:
	for {
		select {
		case <-tick.C:
			b, _ := os.ReadFile(o.Log)
			text := Clean(b)
			res.Missing = res.Missing[:0]
			for i, r := range res2 {
				if !r.MatchString(text) {
					res.Missing = append(res.Missing, expect[i])
				}
			}
			if strings.Contains(text, firstBootFailed) {
				stop = errors.New("the on_first_boot hook failed inside the guest")
				break loop
			}
			if len(res.Missing) == 0 {
				res.OK = true
				break loop
			}
		case err := <-exited:
			exited <- err
			stop = fmt.Errorf("QEMU stopped before the system came up: %v %s", err, strings.TrimSpace(errOut.String()))
			break loop
		case <-deadline:
			stop = fmt.Errorf("not seen on the serial console within %s: %s", o.Timeout, strings.Join(res.Missing, ", "))
			break loop
		case <-ctx.Done():
			stop = ctx.Err()
			break loop
		}
	}
	res.Seconds = time.Since(start).Round(100 * time.Millisecond).Seconds()
	_ = c.Process.Kill()
	<-exited
	b, _ := os.ReadFile(o.Log)
	for _, l := range strings.Split(Clean(b), "\n") {
		if strings.TrimSpace(l) != "" {
			res.Tail = append(res.Tail, l)
		}
	}
	if len(res.Tail) > 30 {
		res.Tail = res.Tail[len(res.Tail)-30:]
	}
	return res, stop
}
