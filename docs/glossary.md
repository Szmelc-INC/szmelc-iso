# Glossary

> The words used in this manual.

| Term | Meaning |
|------|---------|
| **archiso** | Arch's official tool for building live ISOs; provides `mkarchiso`. |
| **airootfs** | The root filesystem of the live system, before it is squashed. |
| **releng** | archiso's reference profile (the official Arch ISO). szmelc-iso starts from it. |
| **profile** | A directory archiso builds from (`profiledef.sh`, `packages.x86_64`, `airootfs/`…). szmelc-iso generates it into `profile/`. |
| **bootmode** | One way the ISO can boot (BIOS/syslinux, UEFI/systemd-boot, UEFI/GRUB). |
| **config** | `szmelc.toml` or a `config.d/` directory — your distro's description. |
| **config.d** | A directory of TOML files merged in lexical order. |
| **finding** | One validation result: red (broken) or yellow (suspicious). |
| **hook** | Shell run at a build stage (`on_build`, `customize_airootfs`, `on_first_boot`). |
| **local package** | A package built from `pkgbuilds/<name>/PKGBUILD` during the build. |
| **overlay** | `overlay/`: files you ship, mapped into the ISO by `[[files]]`. |
| **project** | The directory holding your config, overlay, pkgbuilds, hooks and outputs. |
| **toolkit** | szmelc-iso's Makefile and `lib/` (the build layer). |
| **rootless** | Building without root via user namespaces and sub-IDs. |
| **squashfs** | The compressed read-only filesystem the live rootfs is packed into. |
| **`key!`** | Array key suffix meaning "replace" instead of "append" when merging. |
