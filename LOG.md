# Build log / project status

## Phase 1 — core pipeline

**Done.** `make build` reads `examples/base/szmelc.toml`, assembles an archiso
profile, builds the `szmelc-welcome` local package, runs the hooks, and calls
`mkarchiso` **rootless** (no sudo, no pkexec) to produce `out/*.iso`.
`make test` boots it headless in QEMU over a serial console and asserts a
login prompt.

Verified builds (both rootless, both boot):

| config | ISO | mkarchiso | boot to `archiso login:` |
|--------|-----|-----------|--------------------------|
| `examples/base/szmelc.toml` | `szmelcos-…-x86_64.iso`, 1.27 GB | 101 s | 45 s |
| `builds/baseline/szmelc.toml` | `baselineos-…-x86_64.iso`, 1.24 GB | 104 s | 45 s |

Key environment facts established during bring-up:

- `archiso` 89 supports rootless builds via `pacstrap -N` + `unshare
  --map-auto --map-root-user`. `fakechroot` is **not** required. This machine
  has unprivileged userns enabled and `/etc/subuid`/`/etc/subgid` populated.
- A rootless `mkarchiso` leaves `work/` owned by mapped sub-uids; `make clean`
  removes it via `unshare --map-auto --map-root-user -- rm -rf` (see
  `rmrf` in `lib/common.sh`).
- The stock `releng` boot entries have no serial console; the toolkit injects
  `console=ttyS0,115200` so `make test` can watch the boot on stdio.

## Phase 2 — integration features

Partly present, not acceptance-tested:

- config split/merge: **done** (`make config-split` / `config-merge`,
  `szmelc-config` deep-merge with the `key!` replace rule). `make check`
  covers append / replace / last-wins / deep-merge / round-trip.
- `[[files]]` host→target mapping: **done**, drives archiso `file_permissions`.
- local PKGBUILD integration: **basic** — plain rootless `makepkg`, not a clean
  chroot.
- squashfs helpers (`make squash` / `unsquash` / `fold`): **done**, not tested.
- validation engine: **done**, covers the DESIGN.md red/yellow list, exercised
  by `examples/broken-red/` and `examples/broken-yellow/`.

## Phase 3 — TUI / CLI

Not started. `szmelc-config` already gives the TUI everything it needs
(`resolve` → JSON, `validate` → findings), so the TUI stays a thin front-end.

## Not done / caveats

- Clean-chroot PKGBUILD builds (need root).
- `customize_airootfs.sh` is archiso-deprecated (still runs on v89, warns).
- `mkinitcpio` warns about missing `ipconfig`/`nbd-client`/`nfsmount` when the
  package list omits net-boot helpers — non-fatal, ISO still boots.
