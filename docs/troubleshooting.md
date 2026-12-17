# Troubleshooting

> Every failure szmelc-iso recognises, why it happens, and what to run.

When a build or test fails, szmelc-iso scans the output and prints a
diagnosis like the ones below; in the TUI they appear in a recovery menu
(retry, jump to the config key, open the log, read this page). You can also
feed any log to it:

```sh
szmelc-iso diagnose build.log
some-command 2>&1 | szmelc-iso diagnose -
```

First stop for anything odd: `szmelc-iso doctor`.

## Package not found

`error: target not found: foo` — pacman does not know `foo`.

- typo or renamed: `pacman -Ss foo`
- AUR-only: build it locally (`docs local-packages`)
- stale host DB: `pkexec pacman -Sy`
- remove it: `szmelc-iso config rm pacman.packages foo`

## Package conflict

`:: a and b are in conflict` — two listed packages cannot coexist (e.g.
`pipewire-jack` vs `jack2`). Remove one.

## File conflict

`/path exists in filesystem` — two packages (or a package and your overlay
file) own the same path. Drop one, or map your overlay file elsewhere.

## Cannot reach a mirror

`failed to synchronize all databases`, `failed retrieving file`,
`Could not resolve host` — network or mirror trouble, or a custom repo URL
that does not resolve. Check `ping archlinux.org`, refresh the mirrorlist
(`reflector`), and `szmelc-iso config get pacman.repos`.

## Signature problems

`signature from … is unknown trust`, `invalid or corrupted package (PGP
signature)` — update the keyring: `pkexec pacman -Sy archlinux-keyring`. For a
custom repo, import its key.

## Rootless sandbox unavailable

`unshare: … Operation not permitted`, `newuidmap`, `subuid` — builds need user
namespaces and a sub-ID range for your user:

```sh
grep $USER /etc/subuid /etc/subgid
pkexec usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $USER
```

Log out and back in after changing sub-IDs.

## Disk full

`No space left on device` — a build needs ~5–10 GiB in `work/`. Run
`szmelc-iso clean`, or build on a bigger disk:
`WORK=/big/disk/work szmelc-iso build`.

## Missing tool

`missing required tool: X` — install it; `szmelc-iso doctor` prints the
package name for every tool.

## Config has errors

`validation failed` — the build will not start with red findings. Run
`szmelc-iso validate` or open the TUI; red rows say exactly what is wrong.

## Overlay file missing

`[[files]] src missing: overlay/X` — create the file or remove the mapping
(`szmelc-iso config rm files X`).

## No PKGBUILD for a local package

`local package 'X' has no pkgbuilds/X/PKGBUILD` — add it, or
`szmelc-iso config rm pacman.local_packages X`.

## makepkg failed

`==> ERROR: …` — reproduce with `cd pkgbuilds/<name> && makepkg -f`. Missing
makedepends on the host are the usual cause.

## Nothing to test

`no ISO in out/` — build first: `szmelc-iso build --test`.

## ISO did not reach a login prompt

`did not observe a login prompt within Ns` — read `out/last-test-serial.log`.
Without KVM the boot is slow: `QEMU_TIMEOUT=900 szmelc-iso test`. Try the
other firmware (`--uefi`) and make sure a matching boot mode is enabled.

## Deprecated boot mode

`The 'X' boot mode is deprecated` — archiso still works but rewrites it. Swap
it for the new name (`szmelc-iso config keys os.bootmodes`).

## Step needs root

`must be run as root` — your archiso is too old for rootless builds
(`pacman -Q archiso`, need >= 89).

## mkarchiso error

`[mkarchiso] ERROR: …` — mkarchiso rejected the generated profile. Run
`szmelc-iso profile` and inspect `profile/`; validate the config.

## Still stuck

- `szmelc-iso info` and `szmelc-iso config show` — what the build sees
- `szmelc-iso profile` — inspect the exact archiso profile
- run `make -C "$(szmelc-iso config path --json | jq -r .Share)" build` for
  the raw, unwrapped pipeline output
