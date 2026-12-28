// Package docs embeds the user documentation. The same markdown is printed by
// `szmelc-iso docs <topic>` and rendered in the TUI's docs browser, so there is
// one source of help text.
package docs

import (
	"embed"
	"sort"
	"strings"
)

//go:embed *.md
var fsys embed.FS

// Topic is one document.
type Topic struct {
	ID      string // file name without .md
	Title   string // first "# " heading
	Summary string // first paragraph line after the heading
	Group   string
}

// order fixes the reading order; unknown files sort after, alphabetically.
var order = []struct{ id, group string }{
	{"index", "Start"}, {"quickstart", "Start"}, {"install", "Start"}, {"tui", "Start"},
	{"distros", "Systems"}, {"outputs", "Systems"}, {"hybrids", "Systems"}, {"snapshot", "Systems"}, {"installer", "Systems"}, {"custom-distros", "Systems"},
	{"config", "Reference"}, {"cli", "Reference"}, {"repos", "Reference"}, {"files", "Reference"}, {"hooks", "Reference"},
	{"local-packages", "Reference"}, {"merge", "Reference"}, {"validation", "Reference"}, {"settings", "Reference"},
	{"testing", "Guides"}, {"recipes", "Guides"},
	{"troubleshooting", "Help"}, {"faq", "Help"}, {"glossary", "Help"},
}

// Topics returns every document in reading order.
func Topics() []Topic {
	entries, _ := fsys.ReadDir(".")
	rank := map[string]int{}
	group := map[string]string{}
	for i, o := range order {
		rank[o.id], group[o.id] = i, o.group
	}
	var ts []Topic
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".md")
		body, _ := fsys.ReadFile(e.Name())
		t := Topic{ID: id, Group: group[id]}
		if t.Group == "" {
			t.Group = "More"
		}
		lines := strings.Split(string(body), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "# ") && t.Title == "" {
				t.Title = strings.TrimPrefix(l, "# ")
				for _, n := range lines[i+1:] {
					n = strings.TrimSpace(n)
					if n != "" && !strings.HasPrefix(n, "#") {
						t.Summary = strings.TrimPrefix(n, "> ")
						break
					}
				}
			}
		}
		if t.Title == "" {
			t.Title = id
		}
		ts = append(ts, t)
	}
	sort.SliceStable(ts, func(i, j int) bool {
		ri, iok := rank[ts[i].ID]
		rj, jok := rank[ts[j].ID]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return ts[i].ID < ts[j].ID
	})
	return ts
}

// Get returns a topic's markdown. Lookup is case-insensitive and accepts a
// unique prefix ("trouble" -> troubleshooting).
func Get(id string) (Topic, string, bool) {
	id = strings.ToLower(strings.TrimSuffix(id, ".md"))
	var match []Topic
	for _, t := range Topics() {
		if t.ID == id {
			match = []Topic{t}
			break
		}
		if strings.HasPrefix(t.ID, id) {
			match = append(match, t)
		}
	}
	if len(match) != 1 {
		return Topic{}, "", false
	}
	b, err := fsys.ReadFile(match[0].ID + ".md")
	return match[0], string(b), err == nil
}

// Search returns topics whose text contains q (case-insensitive), best first.
func Search(q string) []Topic {
	q = strings.ToLower(q)
	var hits []Topic
	type scored struct {
		t Topic
		n int
	}
	var ss []scored
	for _, t := range Topics() {
		_, body, _ := Get(t.ID)
		n := strings.Count(strings.ToLower(body), q)
		if strings.Contains(strings.ToLower(t.Title), q) {
			n += 100
		}
		if n > 0 {
			ss = append(ss, scored{t, n})
		}
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].n > ss[j].n })
	for _, s := range ss {
		hits = append(hits, s.t)
	}
	return hits
}
