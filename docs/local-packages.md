# Local packages

> Build your own PKGBUILDs, or AUR packages, into an Arch image.

1. Put the PKGBUILD and its sources in `pkgbuilds/<name>/`.
2. `szmelc-iso config add pacman.local_packages <name>`
3. Build. Each package is built with `makepkg` in a copy of its directory,
   indexed into a throw-away repository, and installed like any other.

```sh
git clone https://aur.archlinux.org/paru-bin.git pkgbuilds/paru-bin
szmelc-iso config add pacman.local_packages paru-bin
```

- Read a PKGBUILD before you build it: it runs as you, on your machine.
- Its `makedepends` must be installed on the host. szmelc-iso never installs
  packages there by itself.
- Only the native Arch builder supports this, and it does not work with
  `build.executor = "podman"`, because makepkg refuses to run as root.

For plain files use `[[files]]` instead (`docs files`).
