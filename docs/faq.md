# FAQ

> Short answers.

**Does it need root?** No. Builds run as root of a private user namespace. The
one exception is `snapshot` of `/`, which must read files only root can read.

**Can it damage my system?** Build steps write to the project directory only.
Hooks are your own shell: `on_build` runs on your machine.

**Where does everything go?** `out/` has the images, `work/` scratch (deleted at
the start of every build), `.build-cache/` downloads.

**How do I free the space?** `szmelc-iso clean`, with `--cache` for downloads
and `--out` for images.

**Why is the second build so much faster?** Packages are cached.

**Is the result bit-for-bit reproducible?** No. The same config and the same
mirror state give the same system, not the same bytes.

**Can I use it on another distribution than Arch?** Yes, as long as the tools
exist there; otherwise install podman and let the build run in a container.

**What is the password?** None: root logs in on the console. Do not expose a
live system's SSH with password logins enabled.
