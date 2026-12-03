{
  description = "Control the AKG N9 Hybrid headphones through the 2.4 GHz USB dongle";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      supportedSystems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
    in
    {
      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          buildGoModule = pkgs.buildGoModule.override { go = pkgs.go_1_27; };
        in
        rec {
          n9ctrl = buildGoModule {
            pname = "n9ctrl";
            version = "0.0.1";

            src = ./.;
            subPackages = [ "cmd/n9ctrl" ];
            vendorHash = "sha256-qByFVWsUKgHv6/F2mHPEIEiG17OKHVllydsSDVsyDUs=";

            ldflags = [ "-s" "-w" ];

            meta = with pkgs.lib; {
              description = "Control AKG N9 Hybrid headphones through the USB dongle";
              homepage = "https://github.com/fosiodev/n9ctrl";
              license = licenses.mit;
              mainProgram = "n9ctrl";
              platforms = platforms.linux;
            };
          };

          default = n9ctrl;
        }
      );

      devShells = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            packages = with pkgs; [
              go_1_27
              gopls
              gotools
              golangci-lint
              git
            ];

            shellHook = ''
              echo "n9ctrl development shell"
              go version
            '';
          };
        }
      );

      nixosModules.default = { config, lib, pkgs, ... }:
        let
          cfg = config.hardware.n9ctrl;
        in
        {
          options.hardware.n9ctrl = {
            enable = lib.mkEnableOption "N9Ctrl support (package + udev rules)";

            package = lib.mkOption {
              type = lib.types.package;
              default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
              description = "The N9Ctrl package to install.";
            };
          };

          config = lib.mkIf cfg.enable {
            environment.systemPackages = [ cfg.package ];

            services.udev.extraRules = ''
              KERNEL=="hidraw*", ATTRS{idVendor}=="0ecb", ATTRS{idProduct}=="20d9", MODE="0660", GROUP="input", TAG+="uaccess"
            '';
          };
        };

      nixosModules.n9ctrl = self.nixosModules.default;
    };
}
