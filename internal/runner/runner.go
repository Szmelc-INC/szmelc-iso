// Package runner builds and runs the subprocesses behind every action:
// this binary re-invoked. The TUI runs them as jobs and streams their output.
package runner

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	"github.com/Szmelc-INC/szmelc-iso/internal/paths"
)

// Self re-invokes this binary with args (used by the TUI command bar).
func Self(env paths.Env, args ...string) *exec.Cmd {
	bin := env.Bin
	if bin == "" {
		bin, _ = os.Executable()
	}
	var full []string
	if env.Config != "" {
		full = append(full, "--config", env.Config)
	}
	c := exec.Command(bin, append(full, args...)...)
	c.Env = Environ(env)
	return c
}

// Environ is os.Environ plus the resolved locations.
func Environ(env paths.Env) []string {
	e := os.Environ()
	if env.Project != "" {
		e = append(e, "SZMELC_PROJECT="+env.Project)
	}
	return e
}

// Tail is a fixed-size ring of the most recent output lines.
type Tail struct {
	mu    sync.Mutex
	n     int
	lines []string
}

// NewTail keeps the last n lines.
func NewTail(n int) *Tail { return &Tail{n: n} }

// Add appends one line.
func (t *Tail) Add(l string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines, l)
	if len(t.lines) > t.n {
		t.lines = t.lines[len(t.lines)-t.n:]
	}
}

// Lines returns a copy.
func (t *Tail) Lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.lines...)
}

// ExitCode maps a Run/Wait error to a process exit code.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ee.ExitCode()
	}
	return 1
}

// Detach starts c in a new session: its own process group (so the TUI can
// cancel the whole make → bash → mkarchiso → pacstrap tree with one signal)
// and no controlling terminal. The latter matters: a background job that
// tries to read the TTY (sudo asking for a password inside makepkg -s) would
// otherwise be stopped by SIGTTIN and hang invisibly; without a TTY it fails
// at once and the TUI offers "retry in the terminal".
func Detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// Interrupt sends SIGINT to c's process group (SIGKILL if force).
func Interrupt(c *exec.Cmd, force bool) {
	if c == nil || c.Process == nil {
		return
	}
	sig := syscall.SIGINT
	if force {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(-c.Process.Pid, sig)
}

// StripANSI removes CSI/OSC escape sequences and carriage returns.
func StripANSI(s string) string {
	if !strings.ContainsAny(s, "\x1b\r") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\r' {
			continue
		}
		if c != 0x1b {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		if i+1 < len(s) && s[i+1] == ']' {
			j := strings.IndexByte(s[i:], 0x07)
			if j < 0 {
				return b.String()
			}
			i += j
			continue
		}
		i++
	}
	return b.String()
}
