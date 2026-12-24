{
  description = "kaketus: phones as gamepads for local multiplayer games";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            golangci-lint
            bun
            # svelte-check's TypeScript 7 content mapper is started with `node`.
            nodejs
            pre-commit
            gnumake
            evtest
          ];
          env.CGO_ENABLED = "0";
          shellHook = ''
            [ -f .git/hooks/pre-commit ] || pre-commit install >/dev/null 2>&1 || true
          '';
        };
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
