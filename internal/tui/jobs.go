package tui

// Jobs: CLI command lines run as subprocesses of this same binary, with their
// output streamed into the log pane. One job at a time; ctrl+c interrupts the
// whole process group; a failure is diagnosed and opens the recovery menu.

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sernik77/szmelc-iso/internal/diagnose"
	"github.com/sernik77/szmelc-iso/internal/runner"
)

type job struct {
	id    int
	title string
	args  []string
	cmd   *exec.Cmd
	start time.Time
	tail  *runner.Tail

	interrupted bool // SIGINT already sent; the next cancel is SIGKILL

	mu      sync.Mutex
	pending []string
	done    bool
	code    int
}

type jobLinesMsg struct {
	id    int
	lines []string
}

type jobDoneMsg struct {
	id   int
	code int
}

func (j *job) push(l string) {
	j.mu.Lock()
	j.pending = append(j.pending, l)
	j.mu.Unlock()
}

func (j *job) finish(code int) {
	j.mu.Lock()
	j.done, j.code = true, code
	j.mu.Unlock()
}

// wait drains output every 80 ms, so a chatty mkarchiso costs ~12 renders a
// second instead of one per line.
func (j *job) wait() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(80 * time.Millisecond)
		j.mu.Lock()
		lines, done, code := j.pending, j.done, j.code
		j.pending = nil
		j.mu.Unlock()
		if len(lines) > 0 {
			return jobLinesMsg{j.id, lines}
		}
		if done {
			return jobDoneMsg{j.id, code}
		}
		return jobLinesMsg{j.id, nil}
	}
}

// startJob runs `szmelc-iso <args…>` in the background.
func (m *Model) startJob(title string, args ...string) tea.Cmd {
	if m.job != nil {
		m.setStatus(false, "busy: %s is still running (ctrl+c cancels it)", m.job.title)
		return nil
	}
	c := runner.Self(m.env, args...)
	c.Env = append(c.Env, "NO_COLOR=1")
	runner.Detach(c)
	pr, pw, err := os.Pipe()
	if err != nil {
		m.setStatus(false, "%v", err)
		return nil
	}
	c.Stdout, c.Stderr = pw, pw
	if err := c.Start(); err != nil {
		pr.Close()
		pw.Close()
		m.setStatus(false, "cannot start %s: %v", title, err)
		return nil
	}
	pw.Close()
	m.jobSeq++
	j := &job{id: m.jobSeq, title: title, args: args, cmd: c, start: time.Now(), tail: runner.NewTail(400)}
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			l := runner.StripANSI(sc.Text())
			j.tail.Add(l)
			j.push(l)
		}
		pr.Close()
		j.finish(runner.ExitCode(c.Wait()))
	}()
	m.job = j
	m.showLog = true
	m.logOff = 0
	m.logf('c', "$ szmelc-iso %s", strings.Join(args, " "))
	m.setStatus(true, "started: %s", title)
	if m.ticking {
		return j.wait()
	}
	m.ticking = true
	return tea.Batch(j.wait(), tick())
}

func (m Model) onJobLine(msg jobLinesMsg) (tea.Model, tea.Cmd) {
	if m.job == nil || msg.id != m.job.id {
		return m, nil
	}
	for _, l := range msg.lines {
		m.appendLog(logLine{l, classify(l)})
	}
	return m, m.job.wait()
}

func (m Model) onJobDone(msg jobDoneMsg) (tea.Model, tea.Cmd) {
	j := m.job
	if j == nil || msg.id != j.id {
		return m, nil
	}
	m.job = nil
	el := time.Since(j.start).Round(time.Second)
	m.reload()
	if msg.code == 0 {
		m.logf('o', "✓ %s finished in %s", j.title, el)
		m.setStatus(true, "✓ %s finished in %s", j.title, el)
		return m, nil
	}
	m.logf('e', "✗ %s failed (exit %d) after %s", j.title, msg.code, el)
	m.setStatus(false, "✗ %s failed (exit %d)", j.title, msg.code)
	tail := j.tail.Lines()
	ds := diagnose.Scan(tail)
	if len(ds) == 0 && msg.code != 130 && msg.code != 2+128 {
		ds = []diagnose.Diagnosis{diagnose.Generic(msg.code, tail)}
	}
	if len(ds) > 0 {
		m.openModal(newRecovery(&m, j.title, j.args, msg.code, ds))
	}
	return m, nil
}

func (m *Model) cancelJob(force bool) {
	if m.job == nil {
		return
	}
	force = force || m.job.interrupted
	runner.Interrupt(m.job.cmd, force)
	m.job.interrupted = true
	if force {
		m.logf('w', "! SIGKILL sent to %s", m.job.title)
		m.setStatus(false, "killed %s", m.job.title)
		return
	}
	m.logf('w', "! interrupt sent to %s (ctrl+c again to kill it)", m.job.title)
	m.setStatus(false, "interrupting %s… (ctrl+c again kills it)", m.job.title)
}

// runForeground suspends the TUI and runs the command attached to the
// terminal (for anything interactive, e.g. makepkg asking for a password).
func (m *Model) runForeground(title string, args ...string) tea.Cmd {
	c := runner.Self(m.env, args...)
	m.logf('c', "$ szmelc-iso %s   (in the terminal)", strings.Join(args, " "))
	return tea.ExecProcess(c, func(err error) tea.Msg {
		if err != nil {
			return execDoneMsg{title, fmt.Errorf("exit %d", runner.ExitCode(err))}
		}
		return execDoneMsg{title, nil}
	})
}

func classify(l string) byte {
	t := strings.TrimSpace(l)
	switch {
	case strings.HasPrefix(t, "!!"), strings.HasPrefix(t, "✗"), strings.HasPrefix(t, "error:"),
		strings.Contains(t, "] ERROR:"), strings.HasPrefix(t, "RED"), strings.HasPrefix(t, "fatal:"):
		return 'e'
	case strings.HasPrefix(t, "!"), strings.HasPrefix(t, "warning:"), strings.Contains(t, "] WARNING:"),
		strings.HasPrefix(t, "WARN"):
		return 'w'
	case strings.HasPrefix(t, "ok "), strings.HasPrefix(t, "✓"):
		return 'o'
	case strings.HasPrefix(t, "::"), strings.HasPrefix(t, "==>"), strings.Contains(t, "] INFO:"):
		return 'i'
	}
	return 0
}
