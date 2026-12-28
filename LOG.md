# Log

> Development history of version 1 (bash + make). Version 2 replaced that build
> layer; see DESIGN.md for the current architecture.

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
- `config.d/` end-to-end: **verified** — `make check` builds the profile from
  both the single file and the split form and diffs them; they are identical,
  so the resulting ISO is too (without spending 12 minutes proving it twice).
- squashfs helpers (`make squash` / `unsquash` / `fold`): **done**, not tested.
- validation engine: **done**, covers the DESIGN.md red/yellow list, exercised
  by `examples/broken-red/` and `examples/broken-yellow/`.

## Phase 3 — TUI / CLI

**Done.** `make tui` (`tui/`, Bubble Tea + Lip Gloss). Acceptance — renders the
example config, navigates it, opens the action menu, every action maps 1:1 to a
working make command — is asserted mechanically, not by eye:

- `tui/model_test.go` drives the model directly (`Update` in, `View` out): 20
  tests covering render, vim/arrow/mouse navigation and clamping, list
  scrolling and click mapping in a scrolled window, column alignment, the
  action menu, the variable prompt, verbose detail, and the editor jump. No
  TTY needed, which is the only way this is checkable from CI or a background
  job.
- The real binary was also run end-to-end in a pty (`script` with an explicit
  `stty` size — script gives the pty no window size otherwise, and the TUI
  correctly renders its "terminal too small" guard instead): it starts,
  renders the anchor config, and exits 0 on `q`.
- `tests/actions_test.sh` asserts every entry in `szmelc-tui --list-actions` is
  a resolvable make target and that the menu covers everything `make help`
  documents (currently 22 each way).
- The suite was mutation-checked rather than trusted: breaking the
  unplaced-findings block, the mouse row mapping, the scroll offset, cursor
  movement, the label column cap, or the root pass-through each produces a
  failure. Two tests were rewritten because the first version could not fail —
  one compared a screen row against the same constant the code used, the other
  matched text the detail pane echoed. Both now derive positions from the
  rendered output.

Design decisions worth knowing:

- The TUI computes nothing. Rows come from `szmelc-config outline` (JSON:
  value, verbose detail, validation level, and the file+line that set the key);
  actions are parsed from the Makefile's `##` annotations. That is what makes
  "the TUI cannot do anything the CLI can't" structural rather than a promise.
- `outline`'s line numbers come from a line scanner, not a second parse — the
  TOML library exposes no positions. It tracks array-of-table indices (which
  carry across files, since arrays append), skips `'''…'''` hook bodies whose
  shell text contains `=`, and handles quoted keys such as `"packages!"`.
- For a `config.d/` config each key resolves to the *last* file that set it,
  matching the merge rules.
- Findings whose key names an absent value (`os.name is required`) have no row
  to colour, so they render in an `[unplaced]` section — otherwise the TUI
  would hide errors `make validate` reports.
- Actions and `$EDITOR` both run via `tea.ExecProcess`, suspending the TUI. A
  build takes minutes; showing mkarchiso's real output beats a scrollback pane.
- The TUI passes its `--root` to the engine as `SZMELC_ROOT`. Without it the
  engine falls back to walking up from the config, so a config kept outside
  the checkout resolved `overlay/` and `pkgbuilds/` against the wrong tree and
  showed reds the CLI did not. Regression-tested.

## Not done / caveats

- Clean-chroot PKGBUILD builds (need root).
- `customize_airootfs.sh` is archiso-deprecated (still runs on v89, warns).
- `mkinitcpio` warns about missing `ipconfig`/`nbd-client`/`nfsmount` when the
  package list omits net-boot helpers — non-fatal, ISO still boots.

## Phase 4 — szmelc-iso (CLI + installer-style TUI)

- One binary, `szmelc-iso` (cobra CLI + Bubble Tea TUI + config engine);
  toolkit (`/usr/share/szmelc-iso`) separated from projects; `init` templates;
  comment-preserving edit API with verification and rollback; failure
  diagnosis; doctor; embedded manual; PKGBUILD / flake / completions.
- E2E: `init` → `build --test` from a fresh project outside the repo: ISO in
  145 s, QEMU login in 39 s. The run found the `install_dir` dash bug.
- TUI rewritten: archinstall-style menu with per-kind editors, preview/help
  pane, command bar with completion that runs CLI command lines as streamed
  jobs, recovery menu on failure, docs browser, new-project wizard. Verified
  headless (model tests) and in a real terminal via tmux (`send-keys` +
  `capture-pane`). `script` is unsuitable for that: it starts the user's
  interactive shell, which swallows the keystrokes.
