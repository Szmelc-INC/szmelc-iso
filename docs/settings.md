# Settings

> Your own preferences: editor, colors, aliases, defaults.

Not part of any project — this is about you. Location:
`~/.config/szmelc-iso/config.toml` (or `$XDG_CONFIG_HOME/szmelc-iso/…`, or
`$SZMELC_ISO_SETTINGS`).

```sh
szmelc-iso settings init    # write a commented example
szmelc-iso settings edit    # open it
szmelc-iso settings show    # effective values
```

## Keys

| Key | Default | Meaning |
|-----|---------|---------|
| `editor` | `$VISUAL`, `$EDITOR`, `nano` | editor for `config edit` and the TUI's `e` |
| `default_project` | — | project used when the cwd has no config |
| `confirm` | `true` | TUI asks before clean / distclean |
| `mouse` | `true` | TUI mouse support |
| `log_lines` | `5000` | job log scrollback in the TUI |
| `qemu_memory` | `4G` | RAM for `test` |
| `[aliases]` | — | your own commands (`docs cli`) |
| `[theme]` | house palette | UI colors, hex |

## Theme

```toml
[theme]
accent      = "#105c5c"   # title bar, selection fill
accent_text = "#1f8a8a"   # headings, keys, links
danger      = "#750f0f"   # red-finding badges
danger_text = "#b83a3a"
warn        = "#c9a227"
ok          = "#3f9f6f"
silver      = "#c0c0c0"   # values, secondary text
highlight   = "#7fffd4"   # the one thing that must catch the eye
bg          = "#0b0b0b"
panel       = "#131313"
panel2      = "#1b1b1b"
line        = "#262626"   # borders
muted       = "#6b6b6b"
```

Colors apply to both the TUI and the CLI. `NO_COLOR=1` or `--no-color`
turns them off everywhere.

## Editors and line jumps

szmelc-iso opens files at the right line for nano, vim/neovim, emacs, micro,
kakoune (`+N file`), helix (`file:N`) and VS Code (`--goto file:N`).
