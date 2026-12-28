#!/usr/bin/env bash
# install.sh DESTDIR PREFIX BIN: lay out an installed szmelc-iso.
set -euo pipefail
dest=${1-} prefix=${2:-/usr/local} bin=${3:?usage: install.sh DESTDIR PREFIX BIN}
src=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
root=$dest$prefix

[ "$bin" -ef "$root/bin/szmelc-iso" ] || install -Dm755 "$bin" "$root/bin/szmelc-iso"
ln -sfn szmelc-iso "$root/bin/sziso"
install -Dm644 "$src/LICENSE" "$root/share/licenses/szmelc-iso/LICENSE"
install -Dm644 "$src/README.md" "$root/share/doc/szmelc-iso/README.md"
for f in "$src"/docs/*.md; do install -Dm644 "$f" "$root/share/doc/szmelc-iso/${f##*/}"; done
( cd "$src" && find examples -type f -print0 ) | while IFS= read -r -d '' f; do
  mode=644; [ -x "$src/$f" ] && mode=755
  install -Dm$mode "$src/$f" "$root/share/doc/szmelc-iso/$f"
done
install -Dm644 "$src/packaging/szmelc-iso.desktop" "$root/share/applications/szmelc-iso.desktop"
install -Dm644 "$src/packaging/icons/szmelc-iso.svg" "$root/share/icons/hicolor/scalable/apps/szmelc-iso.svg"
for s in 48 128 256; do
  install -Dm644 "$src/packaging/icons/szmelc-iso-$s.png" "$root/share/icons/hicolor/${s}x$s/apps/szmelc-iso.png"
done

tmp=$(mktemp -d); trap 'rm -r "$tmp"' EXIT
export NO_COLOR=1
for sh in bash zsh fish; do "$bin" completion $sh > "$tmp/$sh"; done
echo 'complete -o default -F __start_szmelc-iso sziso' >> "$tmp/bash"
sed -i '1s/^#compdef szmelc-iso$/#compdef szmelc-iso sziso/' "$tmp/zsh"
echo 'complete -c sziso -w szmelc-iso' >> "$tmp/fish"
install -Dm644 "$tmp/bash" "$root/share/bash-completion/completions/szmelc-iso"
ln -sfn szmelc-iso "$root/share/bash-completion/completions/sziso"
install -Dm644 "$tmp/zsh" "$root/share/zsh/site-functions/_szmelc-iso"
install -Dm644 "$tmp/fish" "$root/share/fish/vendor_completions.d/szmelc-iso.fish"
echo "installed szmelc-iso to $root"
