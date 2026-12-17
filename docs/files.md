# Overlay files

> Ship your own files into the ISO with exact paths and permissions.

Put the file anywhere under the project's `overlay/` directory, then map it:

```toml
[[files]]
src  = "etc/motd"        # overlay/etc/motd on the build host
dst  = "/etc/motd"       # where it lands in the live system
mode = "0644"            # its permission there
```

Each entry becomes one file under the archiso profile's `airootfs/` plus one
`file_permissions` line in `profiledef.sh` — archiso's own mechanism, nothing
parallel.

## From the shell

```sh
mkdir -p overlay/usr/local/bin
cp ~/bin/mytool overlay/usr/local/bin/
szmelc-iso config add files 'src=usr/local/bin/mytool mode=0755'   # dst defaults to /src
szmelc-iso config rm files usr/local/bin/mytool                    # by src
szmelc-iso config unset files[0]                                   # by index
szmelc-iso config set files[1].mode 0600
```

## Rules the validator enforces

- `src` must exist under `overlay/` (red).
- `dst` must be absolute (red).
- `mode` must be octal like `0644` / `0755` (red).
- very large files are flagged yellow — consider a package instead.

## Lifting files from another ISO

```sh
szmelc-iso fold other.iso.sfs etc/skel   # unpack a subtree into overlay/
```

See `docs recipes` for the full squashfs workflow.
