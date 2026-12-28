package plan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Event reports progress of a running plan.
type Event struct {
	Index   int           // 0-based step index
	Total   int           // number of steps
	Step    Step          // the step concerned
	Done    bool          // false: starting, true: finished
	Err     error         // set when a finished step failed
	Elapsed time.Duration // of a finished step
}

// StepError says which step failed and how.
type StepError struct {
	Step Step
	Code int
	Err  error
}

func (e *StepError) Error() string {
	return fmt.Sprintf("step %q (%s) failed: %v", e.Step.Title, e.Step.ID, e.Err)
}
func (e *StepError) Unwrap() error { return e.Err }

// Runner executes plans.
type Runner struct {
	Out    io.Writer   // receives every step's stdout and stderr
	Notify func(Event) // optional progress callback
	lock   *os.File
	TmpDir string // where step programs are written (default: $TMPDIR)
}

// ErrMissingTools is returned (wrapped) when host tools are absent.
var ErrMissingTools = errors.New("missing host tools")

// Run executes every step in order and stops at the first failure.
func (r *Runner) Run(ctx context.Context, p *Plan) error {
	if err := p.Check(); err != nil {
		return err
	}
	if miss := p.Missing(); len(miss) > 0 {
		var names, pkgs []string
		for _, t := range miss {
			names, pkgs = append(names, t.Name), append(pkgs, t.Pkg)
		}
		return fmt.Errorf("%w: %s (on Arch: pkexec pacman -S --needed %s)", ErrMissingTools, strings.Join(names, ", "), strings.Join(pkgs, " "))
	}
	if p.Lock != "" {
		f, err := lockFile(p.Lock)
		if err != nil {
			return err
		}
		defer f.Close()
		// Steps inherit the lock: it outlives us if they do.
		r.lock = f
	}
	for i, s := range p.Steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		r.notify(Event{Index: i, Total: len(p.Steps), Step: s})
		t0 := time.Now()
		err := r.step(ctx, p, s)
		r.notify(Event{Index: i, Total: len(p.Steps), Step: s, Done: true, Err: err, Elapsed: time.Since(t0)})
		if err != nil {
			return err
		}
	}
	return nil
}

// ErrBusy means another process holds the lock.
var ErrBusy = errors.New("another build of this project is running")

// Lock takes an exclusive lock on path. The kernel drops it when the process
// ends, so a crash never leaves a stale one.
func Lock(path string) (unlock func(), err error) {
	f, err := lockFile(path)
	if err != nil {
		return nil, err
	}
	return func() { f.Close() }, nil
}

func lockFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, err
	}
	return f, nil
}

func (r *Runner) notify(e Event) {
	if r.Notify != nil {
		r.Notify(e)
	}
}

func (r *Runner) step(ctx context.Context, p *Plan, s Step) error {
	fail := func(code int, err error) error { return &StepError{Step: s, Code: code, Err: err} }
	for _, f := range s.Files {
		if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
			return fail(1, err)
		}
		if err := os.WriteFile(f.Path, []byte(f.Data), os.FileMode(f.Mode)); err != nil {
			return fail(1, err)
		}
		if err := os.Chmod(f.Path, os.FileMode(f.Mode)); err != nil {
			return fail(1, err)
		}
	}
	prog, err := os.CreateTemp(r.TmpDir, "szmelc-step-*.sh")
	if err != nil {
		return fail(1, err)
	}
	defer os.Remove(prog.Name())
	_, werr := prog.WriteString(s.Body(p.Env))
	if cerr := prog.Close(); werr != nil || cerr != nil {
		return fail(1, errors.Join(werr, cerr))
	}

	argv := append(NamespaceArgv(s.Where), "bash", prog.Name())
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Stdout, c.Stderr = r.Out, r.Out
	if r.lock != nil {
		c.ExtraFiles = []*os.File{r.lock}
	}
	// Own process group: a cancelled build takes its whole tree down.
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// PID 1 of a namespace ignores SIGTERM, so follow up with SIGKILL.
	c.Cancel = func() error {
		pid := c.Process.Pid
		time.AfterFunc(1500*time.Millisecond, func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
		return syscall.Kill(-pid, syscall.SIGTERM)
	}
	c.WaitDelay = 5 * time.Second
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			return fail(130, ctx.Err())
		}
		code := 1
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() > 0 {
			code = ee.ExitCode()
		}
		return fail(code, err)
	}
	return nil
}

// NamespaceArgv is the command prefix that enters the namespace for w.
func NamespaceArgv(w Where) []string {
	if w == Host {
		return nil
	}
	a := []string{"unshare", "--mount", "--pid", "--fork", "--kill-child"}
	if os.Geteuid() != 0 {
		a = append(a, "--map-auto", "--map-root-user")
	}
	return append(a, "--")
}
