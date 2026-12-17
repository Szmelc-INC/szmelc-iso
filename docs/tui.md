# The TUI

> An installer-style menu plus a command bar — every setting, action and doc one keystroke away.

Open it with `szmelc-iso` (no arguments, in a terminal) or `szmelc-iso tui`.
Without a project it starts on a welcome screen that creates or opens one.

```
 szmelc-iso  SzmelcOS · base · ~/iso/szmelcos                      ✓ clean
╭─ Configuration ──────────────────────╮╭─ Packages ─────────────────────────╮
│ IDENTITY ─────────────────────────── ││ pacman.packages  ·  list            │
│   Name            SzmelcOS           ││ base, linux, linux-firmware, …      │
│   ISO label       SZMELC             ││                                     │
│ ! Boot modes      bios.syslinux      ││ Packages from the configured repos… │
│ SOFTWARE ─────────────────────────── ││ set in szmelc.toml:22               │
│   Packages        7 packages         ││ enter edit · e open in editor       │
│ …                                    ││ CLI: szmelc-iso config add|rm …     │
╰──────────────────────────────────────╯╰─────────────────────────────────────╯
╭─ Log ─────────────────────────────────────────────────────────────────────╮
│ $ szmelc-iso build                                                        │
╰───────────────────────────────────────────────────────────────────────────╯
› /add pacman.packages htop
```

## The layout

- **Header** — project name, edition, location; validation badges
  (`✓ clean`, `✗ 2` red, `! 1` yellow); a spinner and timer while a job runs.
- **Menu** (left) — like an installer: every setting with its current value,
  then build actions, project tools and help. Rows with a red finding are
  marked `✗`, yellow ones `!`.
- **Preview** (right) — the highlighted item in full: value, findings, what it
  means, allowed values, the file and line that set it, and the equivalent CLI
  command.
- **Log** (bottom, `l` toggles) — output of running and finished jobs.
- **Command bar** — `/` opens it.
- **Footer** — the keys that work right now, or the last result.

## Editing

Press **enter** on a setting. The editor fits the setting:

| Setting | Editor |
|---------|--------|
| name, label, edition | text field (the label shows a live `n/11` counter) |
| architecture | single choice |
| boot modes | checkboxes (`space` toggles; deprecated names are pre-mapped) |
| packages, local packages | list: type names + `enter` to add, `tab` completes from the sync DB / `pkgbuilds/`, `ctrl+d` removes the selected one |
| repositories | list: `name=https://server/$arch` |
| overlay files | list: `src [dst] [mode]`, `tab` suggests files in `overlay/` that are not mapped yet, `ctrl+e` edits the mode |
| hooks | your editor: file hooks open the script, inline hooks round-trip through a temp file |

Every save goes through the same code as `szmelc-iso config set/add/rm`:
comments survive, and an invalid value is refused with the reason shown in the
editor — nothing is written.

Other keys on a setting: **e** opens your editor at the exact line, **d**
removes the setting (asks first), **!** jumps to the next problem.

## Running things

**b** build · **t** test · **v** validate · **i** info — or pick the action in
the menu. Output streams into the log; the header shows a spinner and the
elapsed time; **ctrl+c** interrupts the whole build (asks first).

When a job fails, a **recovery menu** opens with the diagnosis (what went
wrong, the line that proves it, commands that fix it) and choices:

- **Fix: edit <key>** — opens the editor for the setting at fault (for a
  validation failure: one entry per red finding);
- **Retry**, or **Retry in the terminal** (for anything interactive, e.g.
  makepkg asking for your password);
- **Show the full log**, **Read: docs <topic>**, **Close**.

## The command bar

Press **/** (or **:**) and type a szmelc-iso command line:

```
/build --test
/set os.label MYDISTRO          (= config set …)
/add pacman.packages htop btop  (= config add …)
/rm pacman.packages nano
/docs troubleshooting
/edit hooks.on_build
/make profile
/!build                         run in the terminal instead of the log
```

**tab** completes commands, config keys, allowed values, package names,
overlay files, docs topics and make targets; **↑↓** pick a suggestion or walk
the history; **esc** closes. Your own aliases from the settings file work
here too.

## Keys

| Key | Action |
|-----|--------|
| `↑↓` `j k` wheel | move |
| `enter` `space` `→` | edit / run |
| `e` | open in your editor at the line |
| `d` `del` | remove the setting |
| `!` | next red/yellow finding |
| `b` `t` `v` `i` | build · test · validate · info |
| `r` | reload from disk |
| `l` | show / hide the log · `tab` focuses it |
| `/` `:` | command bar |
| `?` | keys & commands |
| `F1` | the manual |
| `q` | quit · `ctrl+c` cancels a running job |

Mouse: click selects, a second click opens; the wheel scrolls the menu, the
log and the manual. Turn it off with `mouse = false` in the settings.

## Projects

**New project…** opens a wizard (directory, name, label — it follows the name
until you edit it —, template, edition) and switches to the result. **Open
another project…** takes a directory, `szmelc.toml` or `config.d/`.

## Troubleshooting the TUI

- Too small? It needs 64×18; it tells you when the terminal is smaller.
- Colors: `NO_COLOR=1`, or your own palette (`docs settings`).
- Recording what it receives: `SZMELC_TUI_DEBUG=/tmp/tui.log szmelc-iso`
  appends every event to that file.
