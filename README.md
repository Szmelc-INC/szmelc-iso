# szmelc-iso

[![License: MIT](https://img.shields.io/badge/license-MIT-105c5c.svg)](LICENSE)
![Arch Linux](https://img.shields.io/badge/Arch-archiso%20%E2%89%A5%2089-1f8a8a.svg)
![Go](https://img.shields.io/badge/Go-1.24%2B-1f8a8a.svg)
![Rootless](https://img.shields.io/badge/builds-rootless-3f9f6f.svg)

> **One TOML config → one command → a bootable, repeatable Arch Linux live ISO.**
> A thin, honest layer over `mkarchiso`, with a scriptable CLI and an
> installer-style TUI.

```sh
szmelc-iso init my-distro && cd my-distro
szmelc-iso                       # TUI: walk the menu, edit, build, test, read docs
szmelc-iso build --test          # or script it: build, then boot in QEMU
```

## Features

- **One config, one truth** — `szmelc.toml` (or a `config.d/` directory,
  deep-merged with exact rules) describes name, boot modes, packages, local
  PKGBUILDs, overlay files and hooks.
- **Rootless builds** — archiso ≥ 89 + user namespaces. No sudo, ever;
  `clean` removes sub-UID-owned scratch through the same sandbox.
- **Edits that keep your comments** — `szmelc-iso config set/add/rm/unset`
  patch the TOML in place, re-parse, verify the merged result, and roll back
  on any surprise. The TUI edits through the same API.
- **Validation** — red (will break) / yellow (suspicious) findings: unknown
  keys, label length, missing overlay files and PKGBUILDs, deprecated or
  unknown boot modes, packages missing from the sync DBs, plain-HTTP repos…
- **Failure diagnosis** — a failed build is scanned for pacman, makepkg,
  mkarchiso, sandbox and QEMU error shapes; you get the cause and the next
  command, not a wall of log. `szmelc-iso diagnose` does it for any log.
- **Boot tests** — `szmelc-iso test` boots the ISO headless (BIOS or UEFI)
  and waits for a login prompt.
- **Help everywhere** — a built-in manual (`szmelc-iso docs`, 17 topics),
  documented keys (`config keys`), colored per-command help with examples,
  `doctor` preflight checks with fix commands, shell completions that know
  keys, values, templates and topics.
- **Yours** — settings file for editor, theme colors and command aliases.

## Install

```sh
git clone https://github.com/sernik77/szmelc-iso && cd szmelc-iso
makepkg -si                 # Arch package: szmelc-iso-git (+ alias `sziso`)
# or without packaging:
make bin && ./build/szmelc-iso doctor
```

Requirements: `archiso` ≥ 89, `make`, a sub-UID/GID range for your user.
Optional: `qemu-base` + `edk2-ovmf` (tests), `squashfs-tools`.
`szmelc-iso doctor` checks everything and prints the fix for anything missing.
Details: [`docs/install.md`](docs/install.md).

## Commands

| | |
|---|---|
| `init [dir]` | new project from a template (`base`, `minimal`, `desktop`) |
| *(no args)* / `tui` | the TUI |
| `info` | identity, counts, paths, last ISO |
| `validate` | red/yellow findings; exit 1 on red |
| `build [--test]` | build the ISO (and boot it) |
| `test [--uefi]` | headless QEMU boot check |
| `config get/set/add/rm/unset/keys/show/edit` | read & edit the config |
| `clean [--dist]`, `profile`, `squash`, `unsquash`, `fold`, `make` | build helpers |
| `docs [topic]`, `doctor`, `diagnose`, `settings`, `completion` | help & tools |

Everything has `--help` with examples; `--json` on everything that reports.
Full reference: [`docs/cli.md`](docs/cli.md).

## Config at a glance

```toml
[os]
name      = "SzmelcOS"
label     = "SZMELC"                       # <= 11 chars
arch      = "x86_64"
bootmodes = ["bios.syslinux", "uefi.systemd-boot"]

[pacman]
packages       = ["base", "linux", "linux-firmware", "networkmanager"]
local_packages = ["szmelc-welcome"]         # from pkgbuilds/<name>/

[[files]]                                   # overlay/ -> ISO
src  = "usr/local/bin/szmelc-hello"
dst  = "/usr/local/bin/szmelc-hello"
mode = "0755"

[hooks]
customize_airootfs = "hooks/customize.sh"   # in the chroot
on_first_boot = '''
  systemctl enable --now NetworkManager
'''
```

Reference: [`docs/config.md`](docs/config.md) · merging:
[`docs/merge.md`](docs/merge.md) · recipes: [`docs/recipes.md`](docs/recipes.md).

## Layout

```
cmd/szmelc-iso/      the binary (CLI + TUI + config engine)
internal/engine/     TOML load/merge, validation, outline, comment-preserving edits
internal/cli/        cobra commands          internal/tui/      Bubble Tea UI
internal/diagnose/   failure patterns        internal/doctor/   preflight checks
internal/scaffold/   project templates       docs/              the manual (embedded)
lib/*.sh, Makefile   the build layer over mkarchiso (installed to /usr/share/szmelc-iso)
examples/            anchor config + deliberately broken ones for the validator
```

A **project** (your distro) is separate from the **toolkit**: it holds
`szmelc.toml`, `overlay/`, `pkgbuilds/`, `hooks/`, and the outputs `work/`,
`out/`.

## Development

```sh
make bin        # build/szmelc-iso
make check      # go vet + go test + engine/merge/action/profile suites
make help       # every make target
```

Design notes: [`DESIGN.md`](DESIGN.md) · build history: [`LOG.md`](LOG.md).

## Szmelc-INC (SAUR)

Verified builds are published to the **Szmelc-INC** (Software Application &
Release Infrastructure) git host, org `szmelc-iso`, repo `szmelc-iso`.

**The model.** Szmelc-INC is a git-based release host. A *branch* (`main`) is a
release channel — consumers `git pull` to track it; a *tag* (`rel-*`) is a
named release. Every pushed artifact is a real git commit, so history, diffs
and rollbacks come for free. The PKGBUILD `pkgver` stays **static** (`0.1.0`);
the revision lives in `pkgrel`, which the release workflow bumps once per push
(the new SHA is tracked in the PKGBUILD, so a repeat run of the same commit is
a no-op). SAUR consumers therefore always see a strictly newer build — no
manual version bumps.

**How to use it** (as an Arch PKGBUILD or by hand):

```sh
# track the channel
SZMELCINC=https://szmelcinc.szmelc.local   # or your Szmelc-INC host
git clone ${SZMELCINC}/szmelc-iso/szmelc-iso.git && cd szmelc-iso

# what's current on the channel
git log -1 --format='%h %cd %s' --date=short
ls *.pkg.tar.zst

# consume the newest build (pacman)
pacman -U szmelc-iso-0.1.0-<pkgrel>-x86_64.pkg.tar.zst

# or pin a named release
git checkout rel-0.1.0
```

`source = ("${SZMELCINC}/szmelc-iso/szmelc-iso.git#ref=main")` works as a
`git` source in a consumer PKGBUILD; `sha256sums` are then the hashes of the
artifacts committed at that ref (record them with `git ls-tree`).

**CI.** `.github/workflows/release.yml` runs on every push to `main` (and on
`rel-*` tags): `make check` in an `archlinux:latest` container, `makepkg` of
`packaging/arch/PKGBUILD`, the PKGREL bump, and a push of the finished
`*.pkg.tar.zst` into the Szmelc-INC repo. One secret: `SZMELCINC_TOKEN` (a
write token for the INC host).

**Reproducibility.** The same source tree + Go toolchain + `makepkg` flags
produce the same binaries. The PKG tarball itself may carry machine-specific
timestamps/metadata — cosmetic only; the payload (and `sha256sums` of the
files) is what SAUR consumers pin.

### Known deviations from DESIGN.md (per its line 13)

- `examples/base/szmelc.toml` omits the illustrative `repo.szmelc.com` custom
  repo — it does not resolve on a stock machine and pacman aborts DB sync.
  The `[pacman] repos` feature still works; add a reachable repo to use it.
- `local_packages` build with plain rootless `makepkg`, not a clean chroot
  (which needs root). Fine for packages without external makedepends.
- Bootmode names from the anchor (`bios.syslinux.mbr`, `uefi-x64.systemd-boot.esp`)
  are passed through verbatim; archiso ≥ 89 warns they are deprecated aliases
  but still honours them.

## License

MIT
