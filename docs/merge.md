# Split configs (config.d/)

> Many small TOML files, deep-merged in lexical order — with one exact rule set.

Instead of one `szmelc.toml` a project can keep a `config.d/` directory. Its
`*.toml` files are merged in **lexical order** (`10-os.toml` before
`20-desktop.toml`). The two forms are interchangeable.

## The rules

| Value | Rule |
|-------|------|
| scalar (string, number, bool) | **last write wins** |
| table (`[os]`) | **deep-merged** key by key |
| array (`packages = […]`) | **appended** |
| array under `key!` | **replaces** everything before it |

```toml
# config.d/10-base.toml
[pacman]
packages = ["base", "linux"]

# config.d/20-tools.toml
[pacman]
packages = ["git", "htop"]          # -> base, linux, git, htop

# config.d/90-override.toml
[pacman]
"packages!" = ["base", "linux-lts"] # -> base, linux-lts (replaces all)
```

The `!` key must be quoted in TOML: `"packages!" = […]`.

## Convert

```sh
szmelc-iso config split            # szmelc.toml -> config.d/{os,pacman,files,hooks}.toml
szmelc-iso config merge -o one.toml  # config.d/ -> one file
szmelc-iso config show             # what the build actually sees
```

## Layering pattern

Keep a shared base and per-edition overlays, and pick one with `-c`:

```
editions/
  common/10-base.toml
  desktop/  -> symlinks to ../common/*.toml + 50-desktop.toml
  server/   -> symlinks to ../common/*.toml + 50-server.toml
```

```sh
szmelc-iso -c editions/desktop build
```

## How edits behave in config.d/

- `config set` rewrites the key in the **last file that defines it**. For an
  array defined in several files, that file's key becomes `"key!"`, so the
  result really is what you set.
- `config add` appends to the last file that defines the array.
- `config rm` / `unset` remove the element / key from every file.
- A new key goes into the last file that has its `[table]`.

The TUI's detail pane and `config edit <key>` always show the exact file and
line a value comes from.
