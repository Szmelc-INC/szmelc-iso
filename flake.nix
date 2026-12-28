{
  description = "szmelc-iso — system image builder (CLI + TUI)";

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
          doCheck = false; # tests need user namespaces; they run in `make check`
          postInstall = ''
            bash packaging/install.sh "" "$out" "$out/bin/szmelc-iso"
          '';
          meta = {
            description = "Build images of any Linux distribution from one TOML config";
            homepage = "https://github.com/Szmelc-INC/szmelc-iso";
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
          shellHook = ''echo "szmelc-iso dev shell — make build && ./build/szmelc-iso doctor"'';
        };
      });
    };
}
