# Validation

> Red means the build will break. Yellow means look again.

```sh
szmelc-iso validate          # human report; exit 1 if any red
szmelc-iso validate --json   # for scripts and CI
```

The build refuses to start while anything is red. In the TUI the same findings
colour the exact rows they concern, and `!` jumps to the next problem.

## Red — definitely wrong

| Check | Example |
|-------|---------|
| unknown or duplicate key | `os.flavour`, a key set twice in one file |
| required key missing | `os.name`, `os.arch` |
| label too long | `os.label` over 11 characters |
| unknown boot mode | `os.bootmodes = ["bios"]` |
| overlay file missing | `[[files]] src` not under `overlay/` |
| bad file mapping | relative `dst`, non-octal `mode` |
| local package without PKGBUILD | `pkgbuilds/<name>/PKGBUILD` absent |
| hook file missing | `customize_airootfs = "hooks/nope.sh"` |
| invalid TOML | syntax errors, with file and line |

## Yellow — probably wrong

| Check | Why |
|-------|-----|
| deprecated boot mode | archiso rewrites it and warns |
| no UEFI boot mode | will not boot on UEFI-only machines |
| non-x86_64 arch | releng only builds x86_64 |
| package not found in the host's sync DBs | typo, AUR-only, or from a custom repo |
| repo without https | packages fetched in the clear |
| hook touching host paths | `on_build` runs on your machine |
| very large overlay file | consider a package |
| empty package list | the ISO will be useless |
| unknown hook name | it is exported but never run |

## Fixing

Each finding names its key. In the TUI press `Enter` on the red row to edit
it, or `e` to jump to the line in your editor. From the shell:

```sh
szmelc-iso config keys os.bootmodes      # what is allowed
szmelc-iso config edit os.label          # open the line
```
