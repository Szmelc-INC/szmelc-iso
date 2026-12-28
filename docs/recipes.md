# Recipes

> Short answers to common tasks.

## Debian with Docker's repository

```toml
[software]
packages = ["docker-ce"]
repos = [ { name = "docker", server = "https://download.docker.com/linux/debian",
            suite = "trixie", components = ["stable"], key = "keys/docker.asc" } ]
```

## A container and an ISO of the same system

```toml
[build]
distro  = "alpine"
outputs = ["iso", "oci"]
```

## An ARM image on a PC

```toml
[os]
arch = "aarch64"
[build]
distro = "alpine"
```

## A desktop that logs in by itself

```sh
szmelc-iso init desk --template desktop
szmelc-iso config set live.user me
szmelc-iso config set live.autologin true
```

## The same build elsewhere, without szmelc-iso

```sh
szmelc-iso plan --script > build.sh
```

Paths in the script are absolute, so run it on the same directory layout.

## Several variants of one config

Split it (`szmelc-iso config split`), then keep the differing files in separate
`config.d/` directories. See `docs merge`.

## The same version every time

Set `os.version`. Without it the date is used; `SOURCE_DATE_EPOCH` is honoured.
Package versions still follow the mirrors: point `build.mirror` at a snapshot
to pin them, for example `https://snapshot.debian.org/archive/debian/20261201T000000Z`.
