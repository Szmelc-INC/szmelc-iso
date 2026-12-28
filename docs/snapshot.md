# Snapshots

> Turn an installed system into a bootable image.

```sh
szmelc-iso snapshot                           # this machine
szmelc-iso snapshot --root /mnt/other         # a mounted system
szmelc-iso snapshot --mode clone -o disk --disk-size 64G
szmelc-iso snapshot --dry-run                 # look first
```

Works for any distribution. The source is only read. Capturing `/` needs root
and asks through pkexec. The copy needs about as much free space as the system
uses; `--dir` says where `work/` and `out/` go.

## reset (default)

For images you give to others. Left out or removed:

- every account with a UID from 1000 up, their homes, group memberships, sudo
  rules and display-manager autologins that name them
- every password hash; root logs in without a password on the live console
- root's home, SSH host keys, machine id, logs, mail, cron jobs
- NetworkManager, iwd, wpa_supplicant, netctl and netplan connections, Bluetooth pairings
- WireGuard, OpenVPN, IPsec, Tailscale and ZeroTier state
- private TLS keys, Kerberos keytabs, Samba passwords, pacman's private keyring
- databases, containers and virtual machines under `/var/lib`

`--user live` creates a fresh passwordless user.

This covers the usual places. Secrets kept elsewhere, for example in a config
file under `/etc` or `/opt`, are copied. Look for them, and leave them out with
`--exclude /opt/app/secret.conf`.

## clone

A personal copy with accounts, homes and passwords. The image contains all
your secrets and is written with mode 0600. Do not share it.

## Never copied

Caches, swap files, `/tmp`, `/mnt`, `/media`, snapshots, and filesystems
mounted from the network or removable media. `fstab` and `crypttab` are
emptied so the image does not look for the original disks.
