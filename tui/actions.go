package main

// The action menu is derived from the Makefile itself — the same `##`
// annotations `make help` reads — so it cannot drift from the CLI. DESIGN.md
// requires every TUI action to map 1:1 to a working make target; deriving the
// list is how that stays true when a target is added.

import (
	"bufio"
	"os"
	"regexp"
	"strings"
)

// Action is one runnable make target.
type Action struct {
	Name  string   // make target
	Desc  string   // text after ##
	Group string   // preceding ##@ heading
	Vars  []string // VAR names the target requires (e.g. SRC for `squash`)
}

// A required variable is documented as VAR=<...>; the same inside [square
// brackets] means optional, so it is not prompted for.
var varRe = regexp.MustCompile(`(\[?)([A-Z][A-Z0-9_]*)=<`)

// parseActions reads the ##-annotated targets out of a Makefile, in file order.
func parseActions(makefile string) ([]Action, error) {
	f, err := os.Open(makefile)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []Action
	group := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for sc.Scan() {
		line := sc.Text()

		if rest, ok := strings.CutPrefix(line, "##@"); ok {
			group = strings.TrimSpace(rest)
			continue
		}

		// target: prereqs ## description
		name, rest, ok := strings.Cut(line, ":")
		if !ok || name == "" || !isTargetName(name) {
			continue
		}
		if strings.HasPrefix(rest, "=") { // a `NAME := value` assignment
			continue
		}
		_, desc, ok := strings.Cut(rest, "##")
		if !ok {
			continue
		}
		desc = strings.TrimSpace(desc)
		if strings.HasPrefix(desc, "(internal)") {
			continue
		}

		a := Action{Name: name, Desc: desc, Group: group}
		for _, m := range varRe.FindAllStringSubmatch(desc, -1) {
			if m[1] == "" { // not bracketed => required
				a.Vars = append(a.Vars, m[2])
			}
		}
		out = append(out, a)
	}
	return out, sc.Err()
}

func isTargetName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}
