# builds/

Concrete configs to build and test the toolkit against.

| dir | what | build |
|-----|------|-------|
| `baseline/` | Smallest config that still boots. No overlay, no local packages, no custom repos. The control case. | `make CONFIG=builds/baseline/szmelc.toml build` |
| `releng-hyprland/` | Pre-existing hand-written archiso profile (Hyprland desktop, `szmelc` repo, custom `airootfs/`). Kept verbatim as a heavier real-world reference. Legacy layout — build it the archiso way: `mkarchiso -v -w work -o out builds/releng-hyprland`. | see its own `README.md` |

`baseline/` is in the toolkit's own TOML format. `releng-hyprland/` predates the toolkit and is a raw archiso profile — it is not driven by `szmelc-config`.

Notes on `releng-hyprland/`:

- Its `pacman.conf` has the custom `[szmelc]` repo (`packages.szmelc.com`)
  **commented out**, so it builds against stock Arch repos as-is.
- Its `.build-scripts/` use `sudo mkarchiso` into `/var/tmp`. That predates the
  rootless path this toolkit uses; `mkarchiso` ≥ 89 needs neither sudo nor
  pkexec. Building it the rootless way works: `mkarchiso -v -w work -o out
  builds/releng-hyprland`.
- It is kept verbatim as a reference; converting it to a `szmelc.toml` is a
  separate job.
