# SzmelcISO — archiso toolkit

**Goal:** a toolkit that makes building & maintaining custom Arch Linux ISOs (via `mkarchiso`) seamless, configurable, and *repeatable*. One config source of truth → one reproducible build command → a bootable ISO. Thin, well-defined layer over archiso — never a leaky reinvention of it.

---

## Build discipline (read this first, agent)

Do **not** attempt the whole thing in one pass. Build it in the phases below, in order. **Do not start a later phase until the earlier phase's acceptance criterion literally passes.** After each phase, stop and report what works.

The single most important early deliverable is a **QEMU-bootable ISO produced from an example config**. Everything else is worthless until that exists. Prioritize a working thin vertical slice over broad shallow stubs.

If a requirement is ambiguous, pick the simplest option that satisfies it, state the assumption inline in code comments, and keep going — don't stall.

---

## Tech decisions (fixed unless I say otherwise)

- **Config format: TOML.** Reasons: strongest spec of the readable formats (no YAML type/whitespace footguns), comments allowed, splits/merges cleanly along `[tables]`, and multiline literal strings (`'''…'''`) hold shell verbatim with no escaping. Freedom comes from the hook convention below, not from a loose format.
- **Core language: Bash + a `Makefile`.** No Python, no heavy deps. archiso is already shell/pacman glue; stay close to it.
- **TUI: Go, single static binary (Bubble Tea + Lip Gloss).** Chosen over pure-bash because the required behaviour (mouse, scroll, focus movement, live render) is unmanageable and fragile in bash. The TUI is a thin front-end that shells out to the same `make` targets and functions the CLI uses — no logic lives only in the TUI.
- **Target: current Arch archiso `releng` profile** as the baseline to extend.
- **"Reproducible" means repeatable/deterministic** given the same config + package snapshot — **not** bit-for-bit reproducibility. Do not promise more.
- **No secrets in config.** Keys/tokens are referenced by path/env, never inlined.

---

## Phases & acceptance criteria

### Phase 1 — Core pipeline (the only thing that matters at first)
Config engine (parse + single-file), `Makefile`, and the build pipeline that turns a config into a bootable ISO.
- **Acceptance:** `make build` reads `examples/base/szmelc.toml` and produces an ISO in `out/` that **boots to a login/shell in `make test` (QEMU)**. No TUI, no squashfs tooling, no PKGBUILD system yet.

### Phase 2 — Integration features
Config split/merge, host→target file mapping, local PKGBUILD integration, squashfs helpers, validation engine.
- **Acceptance:** an example config split across `config.d/`, pulling in one local PKGBUILD and one mapped overlay file, still produces a bootable ISO; `make validate` catches at least the seeded error cases.

### Phase 3 — TUI/CLI ergonomics
The interactive TUI and the fully-scriptable CLI over everything from phases 1–2.
- **Acceptance:** TUI renders the example config, navigates it, opens the action menu, and every action maps 1:1 to a working `make`/CLI command.

---

## Config spec

- One config = one or more TOML files. A single `szmelc.toml`, **or** a `config.d/` directory whose `*.toml` files are **deep-merged in lexical order**. The two are interchangeable: `make config-merge` collapses `config.d/` → one file; `make config-split` explodes one file → per-section files.
- **Merge semantics (must be explicit and documented):** scalars → last write wins; tables → deep-merged; arrays → **appended**, unless the key ends in `!` (e.g. `packages!`), which means **replace**. This is the whole "interchangeable / gluable" requirement — implement exactly this rule, don't improvise.
- **Hooks:** every hook value is either an inline multiline script *or* a path to an external `.sh`. Build-time hooks get `$TARGET` (rootfs mountpoint) and config-derived env (`$OS_NAME`, etc.) exported.

### Example config (this is the anchor — match it)

```toml
# Any [section] may live in its own file under config.d/ and is
# deep-merged in lexical order. Scalars: last wins. Arrays: append,
# unless the key ends in "!" (then replace).

[os]
name      = "SzmelcOS"
label     = "SZMELC"          # ISO volume label, <= 11 chars
edition   = "base"
arch      = "x86_64"
bootmodes = ["bios.syslinux.mbr", "uefi-x64.systemd-boot.esp"]

[pacman]
repos = [
  { name = "szmelc", server = "https://repo.szmelc.com/$arch" },
]
packages = [
  "base", "linux", "linux-firmware",
  "networkmanager", "sudo", "nano", "git",
]
# built locally from ./pkgbuilds/<name>/
local_packages = ["szmelc-welcome"]

# Host dev-env -> target rootfs. src is relative to ./overlay/,
# dst is absolute on target, mode is the on-target permission.
[[files]]
src  = "etc/skel/.bashrc"
dst  = "/etc/skel/.bashrc"
mode = "0644"

[[files]]
src  = "usr/local/bin/szmelc-hello"
dst  = "/usr/local/bin/szmelc-hello"
mode = "0755"

[hooks]
customize_airootfs = "hooks/customize.sh"   # external file
on_build = '''
  echo "building $OS_NAME"
'''
on_first_boot = '''
  systemctl enable NetworkManager
'''
```

---

## Component specs

### Makefile
Primary entry point. Bare `make` (or `make help`) prints a clean, readable list of targets with one-line descriptions (auto-generated from `## comment` annotations, not hand-maintained). Required targets at minimum:
- `build` (fs + iso), `build-fs`, `build-iso`, `test` (boot in QEMU), `clean` (work), `distclean` (work + out)
- `validate` (run the validation engine over the active config)
- `config-merge`, `config-split`
- `squash`, `unsquash`
- `info` — consolidated report: resolved config path(s), `work/` and `out/` locations + sizes, last ISO name/size/date, package count, enabled bootmodes.

Absorb and improve on whatever is in the current `.build-scripts/`.

### Host → target mapping
Thin layer over archiso's own mechanism: `[[files]]` entries are materialized into the profile's `airootfs/` overlay and their `mode` into archiso's `file_permissions` in `profiledef.sh`. Do not invent a parallel copy mechanism — drive archiso's. One `[[files]]` entry = one overlay file + one permission line. Verify a mapped `0755` binary is actually executable inside the booted ISO as part of Phase 2 acceptance.

### PKGBUILD integration
- Drop a package's `PKGBUILD` (+ sources) into `./pkgbuilds/<name>/`. Listing it in `local_packages` makes the build: build it in a clean chroot, drop the resulting package into a local repo, wire that repo into the build-time `pacman.conf`, and install it into the target like any other package.
- **Concrete case to support:** `pkgbuilds/szmelc-welcome/` contains a `PKGBUILD` that installs `usr/bin/szmelc-welcome`; after build it is present and runnable on the target.
- Also support the "just ship these files, no real PKGBUILD" case via a generated pkgbuild-like wrapper that routes given files/binaries to given target paths.

### squashfs
`make squash` / `make unsquash` helpers, plus the ability to include/overlay files unpacked from an existing squashfs into the build's airootfs (so you can lift content out of another ISO and fold it in).

### Validation engine (`make validate`, also feeds the TUI colors)
Static checks over the resolved config, each emitting **yellow = potential issue** / **red = definitely wrong / will break the build**. Minimum checks:
- **red:** unknown/duplicate keys; missing required (`os.name`, `os.arch`); `[[files]]` src not found under `overlay/`; `local_packages` entry with no `pkgbuilds/<name>/PKGBUILD`; invalid `mode`; hook file path that doesn't exist; label > 11 chars.
- **yellow:** package not resolvable against configured repos; hook that touches a path outside `$TARGET`; repo without HTTPS; large overlay file; empty package list.
Seed a couple of deliberately-broken example configs so the checks are actually testable.

### TUI / CLI (Phase 3)
- **CLI:** every action is scriptable non-interactively (flags/subcommands, exit codes, no prompts). The TUI must not be able to do anything the CLI can't.
- **TUI:** correct render, arrow-key + vim-style keybind + mouse navigation. Default **preview mode** shows key values/details from the active config, scrollable, with focus moving across highlighted elements. Keybinds: reveal verbose detail for the highlighted item; open that item's real config file at the exact line in `$EDITOR` (default `nano`). An **action menu** (toggled on `` ` ``) exposing all Makefile targets/functions. Highlighted items are colored per the validation engine (yellow/red) so problems are visible in-place.
- Keep it lean — correct, navigable, robust > feature-stuffed.

---

## Repo layout (suggested)

```
szmelc-iso/
├── Makefile
├── examples/base/szmelc.toml
├── config.d/                 # optional split config
├── overlay/                  # host dev-env files -> target rootfs
├── pkgbuilds/<name>/         # local packages
├── hooks/                    # external hook scripts
├── profile/                  # archiso releng-derived profile (generated/managed)
├── tui/                      # Go source for the TUI binary
├── lib/                      # bash: config engine, merge, mapping, validation
├── work/                     # build scratch (gitignored)
└── out/                      # built ISOs (gitignored)
```
