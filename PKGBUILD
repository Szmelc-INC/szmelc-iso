# Maintainer: Szmelc-INC <https://github.com/sernik77>
#
# VCS package. Run from a checkout (makepkg -si) it builds that checkout's
# committed HEAD; copied elsewhere (e.g. an AUR-style repo) it clones GitHub.
pkgname=szmelc-iso-git
_pkgname=szmelc-iso
pkgver=r0.0000000
pkgrel=1
pkgdesc="Config-driven archiso toolkit: one TOML config -> a bootable Arch ISO, with a full CLI and an installer-style TUI"
arch=('x86_64' 'aarch64')
url="https://github.com/sernik77/szmelc-iso"
license=('MIT')
depends=('archiso' 'make' 'bash' 'util-linux' 'pacman')
makedepends=('go' 'git')
optdepends=(
  'qemu-base: boot tests (szmelc-iso test)'
  'edk2-ovmf: UEFI boot tests (szmelc-iso test --uefi)'
  'squashfs-tools: squash / unsquash / fold helpers'
)
provides=("$_pkgname")
conflicts=("$_pkgname")
if [[ -e "$startdir/.git" ]]; then
  source=("$_pkgname::git+file://$startdir")
else
  source=("$_pkgname::git+$url.git")
fi
sha256sums=('SKIP')

pkgver() {
  cd "$_pkgname"
  printf "r%s.%s" "$(git rev-list --count HEAD)" "$(git rev-parse --short=7 HEAD)"
}

build() {
  cd "$_pkgname"
  export CGO_ENABLED=0
  export GOFLAGS="-buildmode=pie -trimpath -mod=readonly -modcacherw"
  go build -ldflags "-X main.version=$pkgver" -o build/szmelc-iso ./cmd/szmelc-iso
}

check() {
  cd "$_pkgname"
  SZMELC_NO_PKGCHECK=1 go test ./...
}

package() {
  cd "$_pkgname"
  bash scripts/install.sh "$pkgdir" /usr build/szmelc-iso
}
