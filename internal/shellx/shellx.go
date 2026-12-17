// Package shellx holds the small shell-ish helpers the CLI and the TUI share:
// splitting a command line and opening an editor at a line.
package shellx

import (
	"fmt"
	"strings"
)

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

// EditorLineArgs returns the arguments that open path at line for editor:
// "+N file" for nano, vi/vim/nvim, emacs, micro, kak; "file:N" for helix and
// zed; "--goto file:N" for VS Code.
func EditorLineArgs(editor, path string, line int) []string {
	if line <= 0 {
		return []string{path}
	}
	base := editor[strings.LastIndexByte(editor, '/')+1:]
	switch base {
	case "code", "codium":
		return []string{"--goto", fmt.Sprintf("%s:%d", path, line)}
	case "hx", "helix", "zed":
		return []string{fmt.Sprintf("%s:%d", path, line)}
	}
	return []string{fmt.Sprintf("+%d", line), path}
}
