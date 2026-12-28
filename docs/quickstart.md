# Quick start

> From nothing to a booted image.

```sh
szmelc-iso doctor                       # is this machine ready?
szmelc-iso init my-os --distro alpine   # or arch, nixos, fedora, debian, …
cd my-os
szmelc-iso build --test                 # build, then boot it in QEMU
```

The image is in `out/`, with a `.sha256` next to it and the full log in
`out/build.log`. Write an ISO to a USB stick with any tool that copies raw
images, or use it at once:

```sh
szmelc-iso run            # QEMU window
```

Root logs in on the console without a password, as on the Arch ISO.

## Change something

```sh
szmelc-iso config add software.packages htop
szmelc-iso config set live.user me
szmelc-iso validate
```

or run `szmelc-iso` without arguments for the TUI.

## See before you build

```sh
szmelc-iso plan                # the steps
szmelc-iso plan -v             # with every command
szmelc-iso plan --script       # the same build as one bash script
```
