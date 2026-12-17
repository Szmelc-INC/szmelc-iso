#!/usr/bin/env bash
# install.sh DESTDIR PREFIX BIN — lay out an installed szmelc-iso.
# Used by `make install` and the PKGBUILD. Idempotent.
set -euo pipefail

DESTDIR="${1:-}"
PREFIX="${2:-/usr}"
BIN="${3:?usage: install.sh DESTDIR PREFIX BIN}"
SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

root="$DESTDIR$PREFIX"
share="$root/share/szmelc-iso"

# binary + short alias
install -Dm755 "$BIN" "$root/bin/szmelc-iso"
ln -sfn szmelc-iso "$root/bin/sziso"

# toolkit: the build layer the binary drives (read-only once installed)
install -Dm644 "$SRC/Makefile" "$share/Makefile"
for f in "$SRC"/lib/*.sh; do install -Dm644 "$f" "$share/lib/$(basename "$f")"; done
# reference examples (a project is created with `szmelc-iso init`)
( cd "$SRC" && find examples overlay pkgbuilds hooks -type f \
    ! -path '*/pkg/*' ! -path '*/src/*' ! -name '*.pkg.tar.*' ! -name '*.log' -print0 ) |
  while IFS= read -r -d '' f; do install -Dm644 "$SRC/$f" "$share/$f"; done

# docs + license
for f in "$SRC"/docs/*.md; do install -Dm644 "$f" "$root/share/doc/szmelc-iso/$(basename "$f")"; done
install -Dm644 "$SRC/README.md" "$root/share/doc/szmelc-iso/README.md"
install -Dm644 "$SRC/LICENSE" "$root/share/licenses/szmelc-iso/LICENSE"

# shell completions, for both names
comp="$(mktemp -d)"; trap 'rm -rf "$comp"' EXIT
NO_COLOR=1 "$BIN" completion bash > "$comp/bash"
NO_COLOR=1 "$BIN" completion zsh  > "$comp/zsh"
NO_COLOR=1 "$BIN" completion fish > "$comp/fish"
{ cat "$comp/bash"; echo; echo 'complete -o default -F __start_szmelc-iso sziso'; } > "$comp/bash.all"
sed '1s/^#compdef szmelc-iso$/#compdef szmelc-iso sziso/' "$comp/zsh" > "$comp/zsh.all"
{ cat "$comp/fish"; echo; echo 'complete -c sziso -w szmelc-iso'; } > "$comp/fish.all"
install -Dm644 "$comp/bash.all" "$root/share/bash-completion/completions/szmelc-iso"
ln -sfn szmelc-iso "$root/share/bash-completion/completions/sziso"
install -Dm644 "$comp/zsh.all"  "$root/share/zsh/site-functions/_szmelc-iso"
install -Dm644 "$comp/fish.all" "$root/share/fish/vendor_completions.d/szmelc-iso.fish"

echo ":: installed szmelc-iso to $root (toolkit: $share)"
