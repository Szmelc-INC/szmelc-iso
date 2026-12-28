package engine

// `szmelc-config outline` — the structured view of a config that the TUI
// renders. Everything the TUI shows (rows, values, verbose detail, validation
// colour, and the file+line to open in $EDITOR) is computed here, so the TUI
// stays a pure front-end and the CLI can produce the identical data.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// srcLoc is where a key was last written.
type srcLoc struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// OutlineItem is one navigable row.
type OutlineItem struct {
	ID       string    `json:"id"`      // "os.name", "files[0]", "hooks.on_build"
	Section  string    `json:"section"` // "os" | "pacman" | "files" | "hooks"
	Label    string    `json:"label"`   // shown in the left column
	Value    string    `json:"value"`   // one-line summary
	Detail   string    `json:"detail"`  // verbose view (may be multi-line)
	File     string    `json:"file"`    // config file that last set this key
	Line     int       `json:"line"`    // 1-based line within that file
	RefFile  string    `json:"refFile"` // external file this row points at, if any
	Level    string    `json:"level"`   // "ok" | "yellow" | "red"
	Findings []finding `json:"findings"`
}

// Outline is the whole document.
type Outline struct {
	Config  string        `json:"config"`
	Sources []string      `json:"sources"`
	Items   []OutlineItem `json:"items"`
	Orphans []finding     `json:"orphans"` // findings with no row to attach to
	Reds    int           `json:"reds"`
	Yellows int           `json:"yellows"`
}

func cmdOutline(args []string) error {
	if len(args) != 1 {
		return usageErr("usage: outline <path>")
	}
	o, err := buildOutline(args[0])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(o)
}

func buildOutline(path string) (*Outline, error) {
	cfg, files, err := resolveConfig(path)
	if err != nil {
		return nil, err
	}
	findings, _, err := collectFindings(path)
	if err != nil {
		return nil, err
	}
	loc := scanLocations(files)
	root := projectRoot(path)
	anchorDir := filepath.Dir(files[0])

	o := &Outline{Config: path, Sources: files}
	add := func(it OutlineItem) {
		if l, ok := loc[it.ID]; ok {
			it.File, it.Line = l.File, l.Line
		}
		o.Items = append(o.Items, it)
	}

	// --- [os] -------------------------------------------------------------
	for _, k := range []string{"name", "label", "edition", "arch"} {
		if v, ok := getString(cfg, "os."+k); ok {
			add(OutlineItem{ID: "os." + k, Section: "os", Label: k, Value: v})
		}
	}
	if bm := getStringSlice(cfg, "os.bootmodes"); len(bm) > 0 {
		add(OutlineItem{
			ID: "os.bootmodes", Section: "os", Label: "bootmodes",
			Value:  fmt.Sprintf("%d: %s", len(bm), strings.Join(bm, ", ")),
			Detail: strings.Join(bm, "\n"),
		})
	}

	// --- [pacman] ---------------------------------------------------------
	for i, r := range getTableSlice(cfg, "pacman.repos") {
		name, _ := r["name"].(string)
		server, _ := r["server"].(string)
		add(OutlineItem{
			ID:      fmt.Sprintf("pacman.repos[%d]", i),
			Section: "pacman", Label: "repo " + name,
			Value:  server,
			Detail: fmt.Sprintf("name   = %s\nserver = %s", name, server),
		})
	}
	if pkgs := getStringSlice(cfg, "pacman.packages"); len(pkgs) > 0 {
		add(OutlineItem{
			ID: "pacman.packages", Section: "pacman", Label: "packages",
			Value:  fmt.Sprintf("%d — %s", len(pkgs), abbrev(pkgs, 4)),
			Detail: strings.Join(pkgs, "\n"),
		})
	} else {
		// Empty is a yellow finding; still give it a row so the warning lands.
		add(OutlineItem{ID: "pacman.packages", Section: "pacman", Label: "packages", Value: "(none)"})
	}
	if lp := getStringSlice(cfg, "pacman.local_packages"); len(lp) > 0 {
		add(OutlineItem{
			ID: "pacman.local_packages", Section: "pacman", Label: "local_packages",
			Value:  fmt.Sprintf("%d — %s", len(lp), abbrev(lp, 4)),
			Detail: strings.Join(lp, "\n"),
		})
	}

	// --- everything else the registry knows, in registry order -------------
	for _, ki := range registry {
		sec, _, _ := strings.Cut(ki.Key, ".")
		switch sec {
		case "pacman", "files", "files[]", "layers[]", "hooks", "distros", "layers":
			continue
		}
		switch ki.Key {
		case "os.name", "os.label", "os.edition", "os.arch", "os.bootmodes":
			continue
		}
		v, ok := getPath(cfg, ki.Key)
		if !ok {
			continue
		}
		it := OutlineItem{ID: ki.Key, Section: sec, Label: strings.TrimPrefix(ki.Key, sec+"."), Value: fmt.Sprint(v)}
		switch ki.Kind {
		case KindList, KindMulti:
			xs := toStrings(v)
			it.Value, it.Detail = fmt.Sprintf("%d — %s", len(xs), abbrev(xs, 4)), strings.Join(xs, "\n")
		case KindRepos:
			rs := toRepos(v)
			names := make([]string, len(rs))
			for i, r := range rs {
				names[i] = r.Name
				it.Detail += r.Name + "  " + r.Server + "\n"
			}
			it.Value = fmt.Sprintf("%d — %s", len(rs), abbrev(names, 4))
		}
		add(it)
	}
	for i, l := range getTableSlice(cfg, "layers") {
		f := func(k string) string { s, _ := l[k].(string); return s }
		add(OutlineItem{ID: fmt.Sprintf("layers[%d]", i), Section: "layers", Label: f("name"),
			Value:  strings.TrimSpace(f("distro") + " " + f("release") + " · " + firstNonEmpty(f("mode"), "strata")),
			Detail: "packages: " + strings.Join(toStrings(l["packages"]), " ") + "\nexpose: " + strings.Join(toStrings(l["expose"]), " ")})
	}
	if ds, ok := cfg["distros"].(map[string]any); ok {
		for _, id := range sortedKeys(ds) {
			add(OutlineItem{ID: "distros." + id, Section: "distros", Label: id, Value: "custom distribution"})
		}
	}

	// --- [[files]] --------------------------------------------------------
	for i, fe := range getTableSlice(cfg, "files") {
		src, _ := fe["src"].(string)
		dst, _ := fe["dst"].(string)
		mode, _ := fe["mode"].(string)
		ref := filepath.Join(root, "overlay", src)
		if _, err := os.Stat(ref); err != nil {
			ref = ""
		}
		add(OutlineItem{
			ID:      fmt.Sprintf("files[%d]", i),
			Section: "files", Label: src,
			Value:   fmt.Sprintf("→ %s  (%s)", dst, mode),
			Detail:  fmt.Sprintf("src  = %s\ndst  = %s\nmode = %s\n\nhost path: %s/overlay/%s", src, dst, mode, root, src),
			RefFile: ref,
		})
	}

	// --- [hooks] ----------------------------------------------------------
	if hv, ok := getPath(cfg, "hooks"); ok {
		if hm, ok := hv.(map[string]any); ok {
			names := make([]string, 0, len(hm))
			for k := range hm {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, hn := range names {
				raw, _ := hm[hn].(string)
				body, berr := resolveHook(cfg, hn, files[0])
				detail := body
				value := firstLine(body)
				ref := ""
				if looksLikePath(raw) {
					value = raw
					for _, b := range []string{root, anchorDir} {
						p := filepath.Join(b, raw)
						if _, e := os.Stat(p); e == nil {
							ref = p
							break
						}
					}
					if filepath.IsAbs(raw) {
						ref = raw
					}
					detail = "→ " + raw + "\n\n" + body
				}
				if berr != nil {
					detail = "unresolved: " + berr.Error()
				}
				add(OutlineItem{
					ID: "hooks." + hn, Section: "hooks", Label: hn,
					Value: value, Detail: detail, RefFile: ref,
				})
			}
		}
	}

	// --- attach findings --------------------------------------------------
	attached := make([]bool, len(findings))
	for i := range o.Items {
		it := &o.Items[i]
		it.Level = "ok"
		for j, f := range findings {
			if !ownsFinding(it.ID, f.Key) {
				continue
			}
			attached[j] = true
			it.Findings = append(it.Findings, f)
			// red wins over yellow wins over ok
			if f.Level == "red" {
				it.Level = "red"
			} else if it.Level == "ok" {
				it.Level = "yellow"
			}
		}
	}
	// Findings about absent or unknown keys have no row — surface them
	// separately rather than dropping them, so the TUI never hides an error
	// that `make validate` would report.
	for j, f := range findings {
		if !attached[j] {
			o.Orphans = append(o.Orphans, f)
		}
	}
	o.Reds, o.Yellows = countLevels(findings)
	return o, nil
}

// ownsFinding reports whether the row `id` is the natural home for a finding
// keyed `key` — an exact match, or a sub-key of the row (files[0].mode).
func ownsFinding(id, key string) bool {
	if key == "" || id == "" {
		return false
	}
	return key == id ||
		strings.HasPrefix(key, id+".") ||
		strings.HasPrefix(key, id+"[")
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			if len(strings.Split(strings.TrimSpace(s), "\n")) > 1 {
				return t + " …"
			}
			return t
		}
	}
	return ""
}

func abbrev(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:n], ", ") + ", …"
}

// ---------------------------------------------------------------------------
// Source locations
// ---------------------------------------------------------------------------

// scanLocations walks the config's source files in merge order and records the
// last file+line that wrote each dotted key. Deliberately a line scanner rather
// than a second parse: the TOML library exposes no positions, and this only has
// to be right about where a key *appears*.
//
// Three things it must get right, all of which occur in the anchor config:
//   - array-of-tables: `[[files]]` repeats `src =`, so entries are numbered,
//     and the counter carries across files (arrays append when merged).
//   - multiline strings: a hook body between ”' delimiters is shell text that
//     may itself contain "=" — those lines must not be read as keys.
//   - quoted keys: `"packages!" = [...]` is the array-replace marker.
//
// Known limit: if a later file uses `files!` to *replace* an array of tables,
// the carried index no longer matches the merged result. Replacing an
// array-of-tables is not something the toolkit's own examples do.
func scanLocations(files []string) map[string]srcLoc {
	loc := map[string]srcLoc{}
	aot := map[string]int{} // array-of-table name -> next index, across files

	for _, f := range files {
		data, err := configFileBytes(f)
		if err != nil {
			continue
		}
		section := ""
		inMulti := false
		delim := ""

		for n, line := range strings.Split(string(data), "\n") {
			lineNo := n + 1

			if inMulti {
				if strings.Contains(line, delim) {
					inMulti = false
				}
				continue
			}

			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}

			// [[array.of.tables]]
			if strings.HasPrefix(t, "[[") {
				if end := strings.Index(t, "]]"); end > 2 {
					name := strings.TrimSpace(t[2:end])
					id := fmt.Sprintf("%s[%d]", name, aot[name])
					aot[name]++
					section = id
					loc[id] = srcLoc{f, lineNo}
				}
				continue
			}
			// [table]
			if strings.HasPrefix(t, "[") {
				if end := strings.Index(t, "]"); end > 1 {
					section = strings.TrimSpace(t[1:end])
					loc[section] = srcLoc{f, lineNo}
				}
				continue
			}

			eq := strings.Index(t, "=")
			if eq < 0 {
				continue
			}
			key := stripBangs(unquoteKey(strings.TrimSpace(t[:eq])))
			if key == "" {
				continue
			}
			full := key
			if section != "" {
				full = section + "." + key
			}
			loc[full] = srcLoc{f, lineNo}

			// Does the value open a multiline string that runs past this line?
			rhs := strings.TrimSpace(t[eq+1:])
			for _, d := range []string{"'''", `"""`} {
				if strings.HasPrefix(rhs, d) &&
					!(len(rhs) >= 2*len(d) && strings.HasSuffix(rhs, d)) {
					inMulti, delim = true, d
					break
				}
			}
		}
	}
	return loc
}

func unquoteKey(k string) string {
	if len(k) >= 2 {
		if (k[0] == '"' && k[len(k)-1] == '"') || (k[0] == '\'' && k[len(k)-1] == '\'') {
			return k[1 : len(k)-1]
		}
	}
	return k
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
