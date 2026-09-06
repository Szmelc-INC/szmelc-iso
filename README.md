# SzmelcISO

A thin, repeatable toolkit over [`archiso`](https://gitlab.archlinux.org/archlinux/archiso):
one TOML config → one `make build` → one bootable Arch ISO.

Not a reinvention of archiso — it drives archiso's own `mkarchiso`, profile
format, `airootfs/` overlay and `file_permissions` mechanism. The toolkit only
owns the config, the merge rules, and the glue.

```
make                 # list targets
make build           # examples/base/szmelc.toml  ->  out/*.iso
make test            # boot the ISO headless in QEMU, assert a login prompt
make validate        # static checks over the active config
make info            # what's configured, what's built, how big
```

Pick a different config with `CONFIG=`:

```
make CONFIG=builds/baseline/szmelc.toml build
make CONFIG=path/to/config.d/          build      # a directory = split config
```

## Requirements

`archiso` (≥ 89), `go`, `qemu` for `make test`. **No root needed, no sudo, no
pkexec** — builds run rootless via `mkarchiso`'s user-namespace path
(`pacstrap -N` + `unshare --map-auto --map-root-user`). Unprivileged user
namespaces must be enabled (`sysctl kernel.unprivileged_userns_clone=1`, and
`/etc/subuid` + `/etc/subgid` entries for your user — the Arch default).

One consequence: a rootless build leaves `work/` owned by mapped sub-uids, so
plain `rm -rf` on it fails. `make clean` handles that (`rmrf` in
`lib/common.sh` re-runs the removal inside a user namespace).

## The config

One `szmelc.toml`, or a `config.d/` directory whose `*.toml` files are
**deep-merged in lexical order**. `make config-merge` / `make config-split`
convert between the two.

Merge semantics:

| kind | rule |
|------|------|
| scalar | last write wins |
| table | deep-merged |
| array | **appended** — unless the key ends in `!` (e.g. `packages!`), which **replaces** |

`!` is not a legal TOML bare-key character, so the replace marker must be
written as a quoted key — `"packages!" = ["only", "these"]`. `make check`
exercises all three rules.

### Sections

```toml
[os]
name      = "SzmelcOS"          # required
label     = "SZMELC"            # ISO volume label, <= 11 chars
edition   = "base"
arch      = "x86_64"            # required
bootmodes = ["bios.syslinux.mbr", "uefi-x64.systemd-boot.esp"]

[pacman]
repos = [ { name = "szmelc", server = "https://repo.szmelc.com/$arch" } ]
packages       = ["base", "linux", "linux-firmware", "networkmanager"]
local_packages = ["szmelc-welcome"]        # built from ./pkgbuilds/<name>/

[[files]]                       # host dev-env -> target rootfs
src  = "etc/skel/.bashrc"       # relative to ./overlay/
dst  = "/etc/skel/.bashrc"      # absolute on target
mode = "0644"                   # becomes archiso file_permissions

[hooks]                         # value = inline script OR path to a .sh
customize_airootfs = "hooks/customize.sh"   # runs in the chroot during build
on_build = '''  echo "building $OS_NAME"  '''   # runs after profile assembly
on_first_boot = '''  systemctl enable NetworkManager  '''  # run-once on live system
```

Hooks get `$OS_NAME`, `$OS_LABEL`, `$OS_EDITION`, `$OS_ARCH` and `$TARGET`
exported. `$TARGET` is the chroot root (`/`) for `customize_airootfs` and
`on_first_boot`, and `profile/airootfs/` for `on_build`.

## How a build works

1. `szmelc-config validate` — refuse to build on any red finding.
2. Assemble `profile/` from the stock `releng` profile, then overwrite:
   `profiledef.sh`, `packages.x86_64`, the repo section of `pacman.conf`,
   the `[[files]]` overlay, the hook artifacts, and a serial console on the
   boot entries (so `make test` is verifiable).
3. Build `local_packages` with `makepkg` into `.build-cache/localrepo/` and
   wire that `file://` repo into the build's `pacman.conf`.
4. Run the `on_build` hook.
5. `mkarchiso -v -w work/ -o out/ profile/`.

## Layout

```
Makefile                 entry point (make help = target list)
bin/szmelc-config/       Go: TOML parse + merge + all derived outputs
lib/*.sh                 bash: pipeline, profile assembly, validate glue, qemu
tests/merge_test.sh      merge-semantics + validator tests (make check)
examples/base/           the anchor config
examples/broken-*/       deliberately invalid — exercises `make validate`
builds/baseline/         smallest config that boots
builds/releng-hyprland/  pre-existing raw archiso profile, kept verbatim
overlay/                 host files mapped onto the target via [[files]]
pkgbuilds/<name>/        local packages
hooks/                   external hook scripts
profile/  work/  out/    generated / scratch / output (gitignored)
```

## Status

Phase 1 (core pipeline) complete: `make build` on `examples/base/szmelc.toml`
produces a bootable ISO; `make test` boots it headless and checks for a login
prompt. `make validate` covers the DESIGN.md red/yellow check list.
Phases 2–3 (config split/merge is already in; squashfs helpers are in; clean
chroot PKGBUILD builds and the TUI) are not done.

### Known deviations from DESIGN.md (per its line 13)

- `examples/base/szmelc.toml` omits the illustrative `repo.szmelc.com` custom
  repo — it does not resolve on a stock machine and pacman aborts DB sync.
  The `[pacman] repos` feature still works; add a reachable repo to use it.
- `local_packages` build with plain rootless `makepkg`, not a clean chroot
  (which needs root). Fine for packages without external makedepends.
- Bootmode names from the anchor (`bios.syslinux.mbr`, `uefi-x64.systemd-boot.esp`)
  are passed through verbatim; archiso ≥ 89 warns they are deprecated aliases
  but still honours them.
