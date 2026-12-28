# The TUI

> Every setting, build and manual page, from the keyboard or the mouse.

Run `szmelc-iso` in a project, or anywhere to create or open one.

| Tab | Holds |
|-----|-------|
| 1 Overview | problems, missing tools, finished images, projects |
| 2 System | name, distribution, architecture, outputs, live user |
| 3 Software | packages, services, snaps, flatpaks, repositories |
| 4 Files & hooks | mapped files and the three hooks |
| 5 Layers | grafted distributions |
| 6 Build | the plan as a live checklist, and the log |
| 7 Docs | this manual |

The list is on the left; the right side explains the selected row: its value,
what it means, what is allowed and where it is set.

## Keys

| Key | Does |
|-----|------|
| `:` | command palette: type part of an action, a setting or a manual page |
| `1`–`7`, `tab` | switch tabs |
| `enter` | edit or run |
| `a` / `d` | add / remove an entry |
| `u` | undo the last change |
| `e` | open the config in your editor at that line |
| `n` / `N` | next / previous problem |
| `/` | filter the list |
| `b` | build |
| `t` / `T` | boot test with BIOS / UEFI |
| `s` | stop the running job |
| `c` / `o` | create / open a project |
| `r` | reload from disk |
| `?` | all keys |

The palette also runs any command line, for example `config set os.name X`.
Your aliases from the settings work there too.

A failed build opens a menu with the likely cause, the setting to change, the
log and the manual page. Colors, editor and mouse support are in the settings
(`docs settings`).
