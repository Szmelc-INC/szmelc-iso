# Quickstart

> From nothing to a booting ISO in five commands.

## 1. Check the host

```sh
szmelc-iso doctor
```

Every `✗` comes with a `fix:` line. The usual ones: install `archiso`, and give
your user a sub-ID range (needed for rootless builds):

```sh
pkexec pacman -S --needed archiso qemu-base edk2-ovmf squashfs-tools
pkexec usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $USER
```

## 2. Create a project

```sh
szmelc-iso init my-distro --name "My Distro"
cd my-distro
```

Templates: `base` (default — networking, a local package, overlay files, all
hooks), `minimal`, `desktop` (Xfce). `szmelc-iso init --list` shows them.

## 3. Make it yours

Open the TUI and walk the menu top to bottom — like an installer:

```sh
szmelc-iso
```

…or edit from the shell:

```sh
szmelc-iso config set os.label MYDISTRO
szmelc-iso config add pacman.packages htop neovim
szmelc-iso config add files 'src=etc/motd dst=/etc/motd mode=0644'
echo "Welcome to My Distro" > overlay/etc/motd
```

## 4. Validate and build

```sh
szmelc-iso validate        # red = will break, yellow = suspicious
szmelc-iso build           # ~2–10 min, ISO lands in out/
```

## 5. Boot it

```sh
szmelc-iso test            # headless QEMU, waits for the login prompt
szmelc-iso test --uefi     # same, via UEFI firmware
```

To try it interactively, write it to a USB stick (`dd`, Ventoy) or run
`qemu-system-x86_64 -enable-kvm -m 4G -cdrom out/*.iso`.

## When something fails

szmelc-iso reads the failed output and tells you what went wrong and what to
run next. The full catalogue: `szmelc-iso docs troubleshooting`.
