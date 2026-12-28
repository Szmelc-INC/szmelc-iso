# builds/

| Directory | What |
|-----------|------|
| `baseline/` | the smallest Arch config that boots: `szmelc-iso -C builds/baseline build --test` |
| `releng-hyprland/` | a hand-written archiso profile from before this tool, kept as it was: `mkarchiso -v -w work -o out builds/releng-hyprland` |

`releng-hyprland/airootfs/root/szmelcinstall` and
`releng-hyprland/airootfs/szmelc/szmelcinstall` are recorded as gitlinks to
separate repositories, so they are empty in a fresh clone.
