# FAQ

> Short answers to the questions people actually ask.

**Do I need root?**
No. Builds are rootless (archiso >= 89 + user namespaces). The only thing
that may want your password is `makepkg -s` installing missing makedepends.

**Is the ISO bit-for-bit reproducible?**
No — *repeatable*: the same config and the same package versions give the
same system. Package mirrors move, so pin versions with your own repo if you
need stronger guarantees.

**Why TOML?**
Comments, a strict spec, clean table merging, and `'''…'''` strings that hold
shell scripts without escaping.

**Will the TUI or `config set` destroy my comments?**
No. Edits patch the text in place and are verified by re-parsing; if anything
else would change, nothing is written.

**Can I still use plain `make`?**
Yes: `make -C /usr/share/szmelc-iso build CONFIG=$PWD/szmelc.toml`. The CLI
adds config discovery, diagnoses and the TUI on top of the same targets.

**Where does the ISO go?**
`out/` in your project. `szmelc-iso info` shows the newest one.

**Why does every build start from scratch?**
mkarchiso skips stages it thinks are done; with a changed config that would
silently ignore your edits. A clean `work/` is the price of correctness.

**How big will it be?**
A base CLI ISO is ~1.2 GB; desktops 2–3 GB. Most of it is `linux-firmware`.

**Other architectures?**
archiso's releng profile builds x86_64 only.

**Can I use archiso's own profile features (pacman hooks, airootfs tweaks)?**
Yes — anything under `overlay/` lands in `airootfs/`; `szmelc-iso profile`
shows the generated profile so you can see what archiso receives.
