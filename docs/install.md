# Install

> Package, source build, dependencies and the rootless sandbox.

## Arch package

```sh
git clone https://github.com/sernik77/szmelc-iso && cd szmelc-iso
makepkg -si
```

Run from a checkout, the PKGBUILD packages that checkout's committed `HEAD`
(commit first; uncommitted edits are not included). Copied elsewhere, it
clones GitHub. It installs `/usr/bin/szmelc-iso` (plus the short alias `sziso`), the toolkit in
`/usr/share/szmelc-iso`, these docs in `/usr/share/doc/szmelc-iso`, and shell
completions for bash, zsh and fish.

## From a checkout (no install)

```sh
make bin                      # -> build/szmelc-iso
./build/szmelc-iso doctor
make install PREFIX=~/.local  # optional: binary + toolkit + completions
```

Inside a checkout the bundled `examples/base/szmelc.toml` is the default
config, so `./build/szmelc-iso validate` works immediately.

## Nix

```sh
nix run github:sernik77/szmelc-iso -- --help
nix develop                    # go, make, archiso tooling for hacking
```

## Dependencies

| Needed for          | Package                     | Required |
|---------------------|-----------------------------|----------|
| building ISOs       | `archiso` (>= 89), `make`   | yes      |
| rootless sandbox    | `util-linux` (`unshare`)    | yes      |
| local packages      | `pacman` (`makepkg`, `repo-add`) | if you use `local_packages` |
| squashfs helpers    | `squashfs-tools`            | for `squash`/`unsquash`/`fold` |
| boot tests          | `qemu-base`, `edk2-ovmf`    | for `test` / `test --uefi` |

`szmelc-iso doctor` checks all of this and prints the install command for
anything missing.

## The rootless sandbox

Builds never use sudo. archiso >= 89 runs `pacstrap` inside an unprivileged
user namespace (`unshare --map-auto --map-root-user`). That needs:

1. user namespaces enabled (default on Arch);
2. a sub-UID and sub-GID range for your user in `/etc/subuid` and
   `/etc/subgid`:

```sh
grep $USER /etc/subuid /etc/subgid
pkexec usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $USER
```

A side effect: `work/` ends up owned by mapped IDs. `szmelc-iso clean` removes
it through the same namespace, so you never need root to clean up either.

## Shell completions

The package installs them. For a manual install:

```sh
szmelc-iso completion zsh  > "${fpath[1]}/_szmelc-iso"
szmelc-iso completion bash > ~/.local/share/bash-completion/completions/szmelc-iso
szmelc-iso completion fish > ~/.config/fish/completions/szmelc-iso.fish
```

Completions know config keys, allowed values, templates and docs topics.
