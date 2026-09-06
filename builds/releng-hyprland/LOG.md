    upower: Battery Status API support [installed]
(765/765) installing pacman-contrib                                                                    [#############################################################] 100%
Optional dependencies for pacman-contrib
    diffutils: for pacdiff [installed]
    fakeroot: for checkupdates
    findutils: for pacdiff --find [installed]
    mlocate: for pacdiff --locate
    plocate: faster mlocate alternative
    perl: for pacsearch [installed]
    sudo: privilege elevation for several scripts [installed]
    vim: default diff program for pacdiff [installed]
    neovim: default diff program for pacdiff if EDITOR=nvim [installed]
:: Running post-transaction hooks...
( 1/28) Generating the configured locale...
Generating locales...
Generation complete.
( 2/28) Configuring dynamic linker run-time bindings...
( 3/28) Creating iconv module configuration cache...
( 4/28) Creating system user accounts...
Creating group 'brlapi' with GID 970.
Creating group 'polkitd' with GID 102.
Creating group 'seat' with GID 969.
Creating group 'alpm' with GID 968.
Creating user 'alpm' (Arch Linux Package Management) with UID 968 and GID 968.
Creating group 'avahi' with GID 967.
Creating user 'avahi' (Avahi mDNS/DNS-SD daemon) with UID 967 and GID 967.
Creating group 'named' with GID 40.
Creating user 'named' (BIND DNS Server) with UID 40 and GID 40.
Creating group 'brltty' with GID 966.
Creating user 'brltty' (Braille Device Daemon) with UID 966 and GID 966.
Creating group 'dhcpcd' with GID 965.
Creating user 'dhcpcd' (dhcpcd privilege separation) with UID 965 and GID 965.
Creating group 'dnsmasq' with GID 964.
Creating user 'dnsmasq' (dnsmasq daemon) with UID 964 and GID 964.
Creating group 'git' with GID 963.
Creating user 'git' (git daemon user) with UID 963 and GID 963.
Creating group 'nbd' with GID 962.
Creating user 'nbd' (Network Block Device) with UID 962 and GID 962.
Creating group 'openvpn' with GID 961.
Creating user 'openvpn' (OpenVPN) with UID 961 and GID 961.
Creating group 'partimag' with GID 110.
Creating user 'partimag' (Partimage user) with UID 110 and GID 110.
Creating group 'pcscd' with GID 960.
Creating user 'pcscd' (PC/SC Smart Card Daemon) with UID 960 and GID 960.
Creating user 'polkitd' (User for polkitd) with UID 102 and GID 102.
Creating group 'rpc' with GID 32.
Creating user 'rpc' (Rpcbind Daemon) with UID 32 and GID 32.
Creating group 'rpcuser' with GID 34.
Creating user 'rpcuser' (RPC Service User) with UID 34 and GID 34.
Creating group 'usbmux' with GID 140.
Creating user 'usbmux' (usbmux user) with UID 140 and GID 140.
( 5/28) Creating temporary files...
( 6/28) Updating journal message catalog...
( 7/28) Updating udev hardware database...
( 8/28) Applying kernel sysctl settings...
  Skipped: Running in chroot.
( 9/28) Reloading system manager configuration...
  Skipped: Running in chroot.
(10/28) Reloading user manager configuration...
  Skipped: Running in chroot.
(11/28) Updating the MIME type database...
(12/28) Reloading device manager configuration...
  Skipped: Running in chroot.
(13/28) Arming ConditionNeedsUpdate...
(14/28) Updating fontconfig configuration...
(15/28) Rebuilding certificate stores...
(16/28) Updating module dependencies...
(17/28) Updating linux initcpios...
==> Building image from preset: /etc/mkinitcpio.d/linux.preset: 'archiso'
==> Using configuration file: '/etc/mkinitcpio.conf.d/archiso.conf'
  -> -k /boot/vmlinuz-linux -c /etc/mkinitcpio.conf.d/archiso.conf -g /boot/initramfs-linux.img
==> Starting build: '7.1.8-arch1-3'
  -> Running build hook: [base]
  -> Running build hook: [udev]
  -> Running build hook: [microcode]
  -> Running build hook: [modconf]
  -> Running build hook: [kms]
==> WARNING: Possibly missing firmware for module: 'ast'
  -> Running build hook: [memdisk]
  -> Running build hook: [archiso]
  -> Running build hook: [archiso_loop_mnt]
  -> Running build hook: [archiso_pxe_common]
==> WARNING: Possibly missing firmware for module: 'adf7242'
==> WARNING: Possibly missing firmware for module: 'mlxsw_spectrum'
==> WARNING: Possibly missing firmware for module: 'liquidio'
==> WARNING: Possibly missing firmware for module: 'nfp'
==> WARNING: Possibly missing firmware for module: 'cassini'
==> WARNING: Possibly missing firmware for module: 'qed'
==> WARNING: Possibly missing firmware for module: 'bna'
==> WARNING: Possibly missing firmware for module: 'softing_cs'
  -> Running build hook: [archiso_pxe_nbd]
  -> Running build hook: [archiso_pxe_http]
  -> Running build hook: [archiso_pxe_nfs]
  -> Running build hook: [block]
==> WARNING: Possibly missing firmware for module: 'bfa'
==> WARNING: Possibly missing firmware for module: 'qla2xxx'
==> WARNING: Possibly missing firmware for module: 'wd719x'
==> WARNING: Possibly missing firmware for module: 'aic94xx'
==> WARNING: Possibly missing firmware for module: 'qla1280'
==> WARNING: Possibly missing firmware for module: 'xhci_pci_renesas'
  -> Running build hook: [filesystems]
  -> Running build hook: [keyboard]
==> Generating module dependencies
==> Creating xz-compressed initcpio image: '/boot/initramfs-linux.img'
  -> Early uncompressed CPIO image generation successful
==> Initcpio image generation successful
(18/28) Reloading system bus configuration...
  Skipped: Running in chroot.
(19/28) Checking for old perl modules...
(20/28) Updating fontconfig cache...
(21/28) Updating GIO module cache...
(22/28) Compiling GSettings XML schema files...
(23/28) Probing GTK3 input method modules...
(24/28) Updating icon theme caches...
(25/28) Uncommenting all mirrors in /etc/pacman.d/mirrorlist...
(26/28) Updating the desktop file MIME type cache...
(27/28) Updating Vim help tags...
(28/28) Work around FS#49347 by removing custom pacman hooks that are only required during ISO build...
[mkarchiso] INFO: Done! Packages installed successfully.
[mkarchiso] INFO: Creating version files...
[mkarchiso] INFO: Done!
[mkarchiso] INFO: Copying /etc/skel/* to user homes...
[mkarchiso] INFO: Done!
[mkarchiso] INFO: Running customize_airootfs.sh in '/var/tmp/work/x86_64/airootfs' chroot...
[mkarchiso] WARNING: customize_airootfs.sh is deprecated! Support for it will be removed in a future archiso version.
==> WARNING: /var/tmp/work/x86_64/airootfs is not a mountpoint. This may have undesirable side effects.
+ echo 'AIROOTFS CUSTOM SCRIPT...'
AIROOTFS CUSTOM SCRIPT...
+ cp -a /szmelc/skel/. /etc/skel/
+ cat
+ cat /tmp/szmelc-aur.conf
+ rm /tmp/szmelc-aur.conf
+ pacman -Sy
:: Synchronizing package databases...
 core is up to date
 extra                                                                       8.4 MiB  6.36 MiB/s 00:01 [#############################################################] 100%
 szmelc.db failed to download
error: failed retrieving file 'szmelc.db' from packages.szmelc.com : SSL: no alternative certificate subject name matches target hostname 'packages.szmelc.com'
error: failed to synchronize all databases (failed to retrieve some files)
  ____                      _      _
 / ___|___  _ __ ___  _ __ | | ___| |_ ___ _
| |   / _ \| '_ ` _ \| '_ \| |/ _ \ __/ _ (_)
| |__| (_) | | | | | | |_) | |  __/ ||  __/_
 \____\___/|_| |_| |_| .__/|_|\___|\__\___(_)
                     |_|
bsdtar: Error opening archive: Failed to open '/var/tmp/out/*.iso'
