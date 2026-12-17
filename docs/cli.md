# Command line

> Every command, its aliases, exit codes and scripting tips.

Run `szmelc-iso <command> --help` for flags and examples of any command.

## Global flags

| Flag                 | Meaning                                                  |
|----------------------|----------------------------------------------------------|
| `-c, --config PATH`  | a `szmelc.toml` file or a `config.d/` directory          |
| `-C, --project DIR`  | a project directory (finds `szmelc.toml` / `config.d/`)  |
| `--share DIR`        | toolkit location (auto-detected)                         |
| `--json`             | machine-readable output (info, validate, config get/keys/show/path, doctor, diagnose, docs) |
| `--no-color`         | plain output (also `NO_COLOR=1`, and automatic when piped) |

Without `-c`/`-C`, szmelc-iso uses the nearest `szmelc.toml` or `config.d/` in
the current directory or above, then `default_project` from your settings.

## Commands

| Command | Aliases | What it does |
|---------|---------|--------------|
| *(none)* | | open the TUI (on a terminal), else print help |
| `init [dir]` | `new` | create a project from a template |
| `tui` | `ui` | open the TUI |
| `info` | `i`, `status` | project summary; `--sizes` adds directory sizes |
| `build` | `b` | build the ISO; `--test` boots it after; `--fs`/`--iso` partial |
| `profile` | | assemble `profile/` only (inspect what mkarchiso receives) |
| `test` | `t`, `boot` | boot the newest ISO in QEMU; `--uefi`, `--timeout`, `--iso` |
| `clean` | `c` | remove `work/` and `profile/`; `--dist` also `out/` and caches |
| `squash`, `unsquash`, `fold` | | squashfs helpers (`docs recipes`) |
| `make <target>` | | run any toolkit make target with the resolved paths |
| `validate` | `v`, `lint`, `check` | static checks; exit 1 on red |
| `config get/set/unset/add/rm` | `cfg` | edit the config without an editor |
| `config keys [key]` | | documentation of every key |
| `config show` | `resolve` | the merged config (TOML, or `--json`) |
| `config edit [key]` | | `$EDITOR` at the line that sets `key` |
| `config path` | | config, project, toolkit, binary and settings paths |
| `config merge`, `config split` | | collapse / explode `config.d/` |
| `docs [topic]` | `doc`, `man`, `guide` | this manual; `--search WORD` |
| `doctor` | `dr`, `preflight` | host checks with fixes |
| `diagnose [log]` | `explain`, `why` | explain a failed build log |
| `settings path/init/show/edit` | | your preferences file |
| `completion bash/zsh/fish` | | shell completion scripts |

## Your own aliases

Define them in the settings file (`szmelc-iso settings edit`):

```toml
[aliases]
bt   = "build --test"
pkgs = "config get pacman.packages"
desk = "-C ~/iso/desktop build"
```

`szmelc-iso bt` then runs `szmelc-iso build --test`. Built-in command names
always win over aliases. The same aliases work in the TUI command bar.

## Exit codes

| Code | Meaning |
|------|---------|
| 0    | success |
| 1    | failure (build/test failed, red findings, bad input) |
| 2    | usage error (unknown command or flag, wrong arguments) |
| 128+N | the build was killed by signal N |

## Scripting

```sh
# fail a CI job on red findings, keep the report
szmelc-iso validate --json > findings.json || exit 1

# list packages, one per line
szmelc-iso config get pacman.packages

# build several projects
for p in ~/iso/*/; do szmelc-iso -C "$p" build || echo "FAILED: $p"; done
```

Edits are atomic: if a `config set` would produce invalid TOML or a different
merged value than requested, nothing is written.
