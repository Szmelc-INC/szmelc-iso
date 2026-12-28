package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-iso/internal/boot"
	"github.com/Szmelc-INC/szmelc-iso/internal/diagnose"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/runner"
)

type jobKind int

const (
	jobBuild jobKind = iota
	jobTest
	jobCLI
)

type stepState struct {
	title   string
	state   int // 0 waiting, 1 running, 2 done, 3 failed
	elapsed time.Duration
	started time.Time
}

// job is background work. The worker goroutine appends under mu; the UI
// drains it on a timer, so a chatty build cannot flood the event loop.
type job struct {
	kind    jobKind
	title   string
	started time.Time
	cancel  func()

	mu      sync.Mutex
	partial string
	fresh   []string
	steps   []stepState
	done    bool
	err     error
	ended   time.Time

	seenDone bool // UI side
}

func (j *job) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	parts := strings.Split(j.partial+string(p), "\n")
	j.partial = parts[len(parts)-1]
	for _, l := range parts[:len(parts)-1] {
		// Progress bars redraw with \r: keep the last state of the line.
		if i := strings.LastIndexByte(strings.TrimRight(l, "\r"), '\r'); i >= 0 {
			l = l[i+1:]
		}
		j.fresh = append(j.fresh, strings.ReplaceAll(runner.StripANSI(l), "\t", "    "))
	}
	return len(p), nil
}

func (j *job) drain() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	f := j.fresh
	j.fresh = nil
	return f
}

func (j *job) finish(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.partial != "" {
		j.fresh = append(j.fresh, runner.StripANSI(j.partial))
		j.partial = ""
	}
	j.done, j.err, j.ended = true, err, time.Now()
}

func (j *job) finished() bool { j.mu.Lock(); defer j.mu.Unlock(); return j.done }

func (j *job) stop() {
	if !j.finished() {
		j.cancel()
	}
}

func (j *job) progress() (steps []stepState, now, total int, title string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	steps = append(steps, j.steps...)
	for i, s := range steps {
		if s.state == 1 {
			now, title = i+1, s.title
		}
	}
	return steps, now, len(steps), title
}

func (m *Model) start(j *job, work func(ctx context.Context) error) tea.Cmd {
	if m.job != nil && !m.job.finished() {
		m.fail("%s is still running (s stops it)", m.job.title)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel, j.started = cancel, time.Now()
	m.job, m.log, m.logOff = j, nil, 0
	go func() {
		defer cancel()
		j.finish(work(ctx))
	}()
	return tick()
}

func (m *Model) startBuild() tea.Cmd {
	if !m.hasProject() {
		return nil
	}
	m.reload()
	if m.plan == nil {
		m.goPage(pgOverview)
		m.fail("fix the problems first")
		return nil
	}
	if len(m.plan.Missing()) > 0 {
		m.goPage(pgOverview)
		m.fail("host tools are missing, see the list")
		return nil
	}
	p, d := m.plan, m.dirs()
	j := &job{kind: jobBuild, title: "build"}
	for _, s := range p.Steps {
		j.steps = append(j.steps, stepState{title: s.Title})
	}
	cmd := m.start(j, func(ctx context.Context) error {
		if err := os.MkdirAll(d.Out, 0o755); err != nil {
			return err
		}
		lf, err := os.Create(filepath.Join(d.Out, "build.log"))
		if err != nil {
			return err
		}
		defer lf.Close()
		r := plan.Runner{Out: tee{j, lf}, Notify: func(e plan.Event) {
			j.mu.Lock()
			defer j.mu.Unlock()
			s := &j.steps[e.Index]
			switch {
			case !e.Done:
				s.state, s.started = 1, time.Now()
				j.fresh = append(j.fresh, ":: "+e.Step.Title)
			case e.Err != nil:
				s.state, s.elapsed = 3, e.Elapsed
			default:
				s.state, s.elapsed = 2, e.Elapsed
			}
		}}
		return r.Run(ctx, p)
	})
	if cmd != nil {
		m.goPage(pgBuild)
	}
	return cmd
}

type tee struct {
	j *job
	f *os.File
}

func (t tee) Write(p []byte) (int, error) {
	if _, err := t.f.Write(p); err != nil {
		return 0, err
	}
	return t.j.Write(p)
}

func (m *Model) startTest(uefi bool, img string) tea.Cmd {
	if img == "" {
		for _, p := range m.images {
			if strings.HasSuffix(p, ".iso") || strings.HasSuffix(p, ".img") {
				img = p
				break
			}
		}
	}
	if img == "" {
		m.fail("no bootable image yet: press b to build one")
		return nil
	}
	c := m.conf
	c.Defaults()
	o := boot.Options{Image: img, Arch: c.OS.Arch, UEFI: uefi, Network: true, Memory: m.set.QemuMemory, Expect: []string{boot.LoginPrompt}}
	if strings.TrimSpace(c.Hooks["on_first_boot"]) != "" {
		o.Expect = append(o.Expect, boot.FirstBootDone)
	}
	name := "BIOS boot test"
	if uefi {
		name = "UEFI boot test"
	}
	j := &job{kind: jobTest, title: name}
	cmd := m.start(j, func(ctx context.Context) error {
		fmt.Fprintf(j, "booting %s headless; waiting for a login prompt\n", filepath.Base(img))
		if len(o.Expect) > 1 {
			fmt.Fprintln(j, "and for the on_first_boot hook to report success")
		}
		r, err := boot.Run(ctx, o)
		for _, l := range r.Tail {
			fmt.Fprintln(j, "│ "+l)
		}
		if err == nil {
			fmt.Fprintf(j, "\n✓ came up in %.0f s\n", r.Seconds)
		}
		return err
	})
	if cmd != nil {
		m.goPage(pgBuild)
	}
	return cmd
}

// startCLI runs a szmelc-iso command line as a job.
func (m *Model) startCLI(title string, args ...string) tea.Cmd {
	if args[0] == "tui" || args[0] == "ui" {
		m.say("you are in it")
		return nil
	}
	c := runner.Self(m.env, args...)
	c.Env = append(c.Env, "NO_COLOR=1")
	runner.Detach(c)
	j := &job{kind: jobCLI, title: title}
	cmd := m.start(j, func(ctx context.Context) error {
		fmt.Fprintln(j, "$ szmelc-iso "+strings.Join(args, " "))
		out, err := c.StdoutPipe()
		if err != nil {
			return err
		}
		c.Stderr = c.Stdout
		if err := c.Start(); err != nil {
			return err
		}
		stop := context.AfterFunc(ctx, func() { runner.Interrupt(c, false) })
		defer stop()
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 4<<20)
		for sc.Scan() {
			fmt.Fprintln(j, sc.Text())
		}
		return c.Wait()
	})
	if cmd != nil {
		m.goPage(pgBuild)
	}
	return cmd
}

func (m *Model) writeScript() tea.Cmd {
	if m.plan == nil {
		m.fail("fix the problems first")
		return nil
	}
	f := filepath.Join(m.env.Project, "build.sh")
	if _, err := os.Stat(f); err == nil {
		m.fail("%s exists already", f)
		return nil
	}
	if err := os.WriteFile(f, []byte(m.plan.Script()), 0o755); err != nil {
		m.fail("%v", err)
		return nil
	}
	m.say("wrote %s", f)
	return nil
}

func (m *Model) onTick() tea.Cmd {
	j := m.job
	if j == nil {
		return nil
	}
	done := j.finished() // read before draining, so no last line is lost
	fresh := j.drain()
	if m.logOff > 0 {
		m.logOff += len(fresh) // keep the view still while scrolled up
	}
	m.log = append(m.log, fresh...)
	if n := len(m.log) - m.set.Scrollback(); n > 0 {
		m.log = m.log[n:]
	}
	if !done {
		return tick()
	}
	if j.seenDone {
		return nil
	}
	j.seenDone = true
	took := j.ended.Sub(j.started).Round(time.Second)
	switch {
	case j.err == nil:
		m.reload()
		m.say("%s finished in %s", j.title, took)
		if j.kind == jobBuild {
			m.toast += "  ·  T boots it"
		}
	case errors.Is(j.err, context.Canceled):
		m.fail("%s stopped", j.title)
	default:
		m.fail("%s failed", j.title)
		m.push(newRecovery(m, j))
	}
	return nil
}

// --- after a failure -------------------------------------------------------------------

type recovery struct {
	*selectEd
	why []string
}

func newRecovery(m *Model, j *job) *recovery {
	ds := diagnose.Scan(m.log)
	r := &recovery{}
	var se *plan.StepError
	if errors.As(j.err, &se) {
		r.why = append(r.why, "Failed step: "+se.Step.Title, "")
	}
	var opts []option
	doc := "troubleshooting"
	if len(ds) == 0 {
		r.why = append(r.why, j.err.Error())
		for i := len(m.log) - 1; i >= 0 && len(r.why) < 8; i-- {
			if t := strings.TrimSpace(m.log[i]); t != "" {
				r.why = append(r.why, "", "Last output: "+t)
				break
			}
		}
	}
	for i, d := range ds {
		r.why = append(r.why, d.Title, "  "+d.Why)
		for _, f := range d.Fixes {
			r.why = append(r.why, "  › "+f)
		}
		r.why = append(r.why, "")
		if d.Key != "" {
			opts = append(opts, option{"key:" + d.Key, "Go to " + d.Key, ""})
		}
		if i == 0 && d.Doc != "" {
			doc = d.Doc
		}
	}
	opts = append(opts, option{"log", "Read the log", ""}, option{"retry", "Try again", ""}, option{"doc:" + doc, "Open the manual: " + doc, ""})
	r.selectEd = menu(j.title+" failed", opts, func(m *Model, v string) tea.Cmd {
		switch {
		case v == "log":
			m.goPage(pgBuild)
		case v == "retry" && j.kind == jobBuild:
			return m.startBuild()
		case v == "retry" && j.kind == jobTest:
			return m.startTest(strings.HasPrefix(j.title, "UEFI"), "")
		case strings.HasPrefix(v, "doc:"):
			m.openDoc(v[4:])
		case strings.HasPrefix(v, "key:"):
			return m.gotoKey(v[4:])
		}
		return nil
	})
	return r
}

func (r *recovery) view(m *Model, w, h int) []string {
	var out []string
	for _, l := range r.why {
		out = append(out, styled(m.st.Silver, wrapLines(l, w))...)
	}
	opts := r.selectEd.view(m, w, len(r.opts)+1)
	if n := h - len(opts) - 1; len(out) > n {
		out = out[:max(0, n)]
	}
	return append(append(out, ""), opts...)
}
