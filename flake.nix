{
  description = "szmelc-iso — config-driven archiso toolkit (CLI + TUI)";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      version = self.shortRev or self.dirtyShortRev or "dev";
    in
    {
      packages = forAll (pkgs: rec {
        szmelc-iso = pkgs.buildGoModule {
          pname = "szmelc-iso";
          inherit version;
          src = ./.;
          # NAR hash of `go mod vendor`; refresh after go.mod changes with
          # `nix build` (it prints the expected hash on mismatch).
          vendorHash = "sha256-MkgIdVnODlWXJdT71gR9AbG5zig6DOMNbxycZ1N0rjU=";
          subPackages = [ "cmd/szmelc-iso" ];
          ldflags = [ "-s" "-w" "-X main.version=${version}" ];
          env.CGO_ENABLED = 0;
          nativeBuildInputs = [ pkgs.makeWrapper ];
          # Tests shell out to pacman/make; they run in `make check` instead.
          doCheck = false;
          postInstall = ''
            ln -s szmelc-iso $out/bin/sziso
            share=$out/share/szmelc-iso
            install -Dm644 Makefile $share/Makefile
            install -Dm644 -t $share/lib lib/*.sh
            cp -r examples overlay pkgbuilds hooks $share/
            install -Dm644 -t $out/share/doc/szmelc-iso docs/*.md README.md
            install -Dm644 LICENSE $out/share/licenses/szmelc-iso/LICENSE
            for sh in bash zsh fish; do
              NO_COLOR=1 $out/bin/szmelc-iso completion $sh > szmelc-iso.$sh
            done
            install -Dm644 szmelc-iso.bash $out/share/bash-completion/completions/szmelc-iso
            install -Dm644 szmelc-iso.zsh  $out/share/zsh/site-functions/_szmelc-iso
            install -Dm644 szmelc-iso.fish $out/share/fish/vendor_completions.d/szmelc-iso.fish
            wrapProgram $out/bin/szmelc-iso --set-default SZMELC_SHARE $share \
              --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.gnumake pkgs.bash ]}
          '';
          meta = {
            description = "Build custom Arch Linux live ISOs from one TOML config";
            homepage = "https://github.com/sernik77/szmelc-iso";
            license = pkgs.lib.licenses.mit;
            mainProgram = "szmelc-iso";
            platforms = pkgs.lib.platforms.linux;
          };
        };
        default = szmelc-iso;
      });

      apps = forAll (pkgs: rec {
        szmelc-iso = {
          type = "app";
          program = "${self.packages.${pkgs.system}.szmelc-iso}/bin/szmelc-iso";
        };
        default = szmelc-iso;
      });

      devShells = forAll (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [ go gopls gnumake bash squashfsTools qemu libisoburn ];
          shellHook = ''echo "szmelc-iso dev shell — make bin && ./build/szmelc-iso doctor"'';
        };
      });
    };
}
