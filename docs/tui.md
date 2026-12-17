# The TUI

> Keyboard-first, installer-style interface over every command.

Open it with `szmelc-iso` (no arguments) or `szmelc-iso tui`.

The current TUI is a config browser with an action menu:

| Key | Action |
|-----|--------|
| `↑↓` / `j k` / mouse | move |
| `Tab` | switch list / detail |
| `v` | verbose detail |
| `e` / `E` | open the config line / referenced file in `$EDITOR` |
| `` ` `` | action menu (every make target) |
| `r` | reload |
| `q` | quit |

Red and yellow rows are validation findings.
