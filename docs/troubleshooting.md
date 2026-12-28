# Troubleshooting

> When a build or a boot fails.

Start with the last lines of `out/build.log`, or let szmelc-iso read it:

```sh
szmelc-iso diagnose out/build.log
szmelc-iso doctor
```

## missing host tools

The message names the packages. Or install podman and build in a container.

## Package not found

Names differ between distributions (`sshd` is in `openssh` on Arch and in
`openssh-server` on Debian and Fedora). For Arch also check that your databases
are current: `pkexec pacman -Syu`.

## A signature could not be verified

The repository needs its key (`docs repos`). If the distribution's own key is
missing, update `distribution-gpg-keys`, or the Debian or Ubuntu keyring
package: a new release has a new key.

## unshare: … Operation not permitted

User namespaces are disabled or your user has no subordinate ids.
`szmelc-iso doctor` prints the fix.

## No space left on device

A build needs several GiB next to the project. Move the scratch directory with
`WORK=/big/disk/work szmelc-iso build`.

## The live medium is not found at boot

The initramfs waits 30 seconds for the medium, then opens a rescue shell. Copy
the ISO to the stick as a raw image; tools that unpack it do not work.

## The boot test finds no login prompt

Look at the serial log named in the message. Slow or emulated machines need
`--timeout`. A failed `on_first_boot` hook is reported as such.

## A UEFI boot menu freezes in your own QEMU command

On some hosts the firmware loses timer interrupts. Add
`-machine q35,kernel-irqchip=split`, as `szmelc-iso test` does.

## An old image of a project from before version 2

`make`, the `lib/` scripts and `--share` are gone; `szmelc-iso` does everything.
Configs work unchanged, except that extra repositories must now be signed or
say `sig = "optional"`.
