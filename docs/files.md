# Overlay files

> Ship your own files with exact paths and permissions.

Put files under the project's `overlay/` directory, then map them:

```toml
[[files]]
src  = "etc/motd"        # overlay/etc/motd
dst  = "/etc/motd"
mode = "0644"

[[files]]
src = "theme"            # a whole directory; modes are kept
dst = "/usr/share/themes/mine"
```

Everything arrives owned by root.

```sh
szmelc-iso config add files 'src=usr/local/bin/mytool mode=0755'   # dst defaults to /src
szmelc-iso config rm files usr/local/bin/mytool
szmelc-iso config set files[1].mode 0600
```

Files outside `[[files]]` are not shipped, even when they are in `overlay/`.

## Lifting files out of another image

```sh
szmelc-iso fold airootfs.sfs etc/skel
```

unpacks that path into `overlay/fold-airootfs/` and maps the directory onto `/`.
