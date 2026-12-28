# Command line

> Every command, exit codes and scripting.

`szmelc-iso <command> --help` has flags and examples. `sziso` is the same
program. Without a command it opens the TUI.

| Command | Aliases | What it does |
|---------|---------|--------------|
| `init [dir]` | `new` | create a project: `--distro`, `--release`, `--output`, `--template` |
| `info` | `i`, `status` | summary of the project |
| `snapshot` | `remaster` | image of an installed system (`docs snapshot`) |
| `tui` | `ui` | the interactive front-end |
| `build` | `b` | build every output; `--test` boots them, `--dry-run` only shows the plan |
| `plan` | | the steps of a build; `-v` with commands, `--script` as one bash script |
| `test [image]` | `t`, `boot` | boot headless and prove it comes up |
| `run [image]` | | boot in a window; QEMU arguments after `--` |
| `clean` | `c` | remove `work/`; `--out`, `--cache`, `--all` |
| `squash`, `unsquash`, `fold` | | squashfs helpers |
| `validate` | `v`, `lint`, `check` | check the config |
| `config …` | `cfg` | `get`, `set`, `unset`, `add`, `rm`, `show`, `keys`, `edit`, `path`, `merge`, `split` |
| `distros` | `distro`, `ls` | what can be built |
| `doctor` | `dr`, `preflight` | check this host, with fixes |
| `diagnose [log]` | `explain`, `why` | explain a failed build |
| `docs [topic]` | `doc`, `man`, `guide` | this manual; `--search WORD` |
| `settings` | | your preferences: editor, colors, aliases |
| `completion` | | bash, zsh, fish |

## Global flags

| Flag | Meaning |
|------|---------|
| `-C, --project DIR` | project directory |
| `-c, --config PATH` | a `szmelc.toml` or a `config.d/` |
| `--json` | machine-readable output |
| `--no-color` | also `NO_COLOR=1`; automatic when piped |

Without `-C` or `-c` the nearest config in this directory or above is used,
then `default_project` from the settings.

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | success |
| 1 | the build or test failed, red findings, bad input |
| 2 | usage error |
| 130 | interrupted |

## Environment

| Variable | Meaning |
|----------|---------|
| `WORK`, `OUT`, `BUILD_CACHE` | other places for `work/`, `out/`, `.build-cache/` |
| `ARCHISO_BASE` | another archiso profile to start from |
| `SOURCE_DATE_EPOCH` | the time used for the version and file dates |
| `SZMELC_CONFIG`, `SZMELC_PROJECT` | defaults for `-c` and the project directory |
| `SZMELC_ISO_SETTINGS` | the settings file |
| `SZMELC_NO_PKGCHECK` | do not check package names against the host's pacman |

## Scripting

```sh
szmelc-iso validate --json > findings.json || exit 1
szmelc-iso plan --json | jq -r '.artifacts[].path'
for p in ~/iso/*/; do szmelc-iso -C "$p" build --test || echo "FAILED: $p"; done
```

## Your own aliases

```toml
# szmelc-iso settings edit
[aliases]
bt   = "build --test"
desk = "-C ~/iso/desktop build"
```

Built-in names win over aliases.
