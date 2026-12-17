# Local packages

> Build your own PKGBUILDs (or AUR packages) into the ISO.

1. Put the PKGBUILD (and its sources) in `pkgbuilds/<name>/`.
2. List the name: `szmelc-iso config add pacman.local_packages <name>`.
3. Build. szmelc-iso runs `makepkg` for each, indexes the results into a local
   repository (`.build-cache/localrepo`), adds that repo to the build's
   `pacman.conf`, and installs the packages like any other.

## AUR packages

```sh
git clone https://aur.archlinux.org/paru-bin.git pkgbuilds/paru-bin
rm -rf pkgbuilds/paru-bin/.git
szmelc-iso config add pacman.local_packages paru-bin
```

## How it builds

- First `makepkg --nodeps` (fast, no root); if that fails, `makepkg -s`
  (installs missing makedepends on the host — this one may ask for your
  password via pacman).
- Packages are built on the host, not in a clean chroot. Keep PKGBUILDs
  honest about their dependencies.
- Package name in `local_packages` = directory name under `pkgbuilds/`.

## Just files, no real package?

Use `[[files]]` (`docs files`) — it is the "ship these files to these paths"
mechanism.

## When it fails

szmelc-iso shows the makepkg error and suggests the next step. Reproduce by
hand with `cd pkgbuilds/<name> && makepkg -f`.
