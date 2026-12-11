{
  fetchurl,
  gitUpdater,
  installShellFiles,
  makeWrapper,
  patchelf,
  stdenv,
  versionCheckHook,
  lib,
  buildGoModule,
  pkg-config,
  cairo,
  libei,
  libxkbcommon,
  wayland,
  wayland-protocols,
  libx11,
  libxext,
  libxfixes,
  libxrandr,
  libxrender,
  libxtst,
  libxi,
  fontconfig,
  # tesseract backs the `vision` hint strategy and vim mode's text reading on
  # Linux. neru loads libtesseract with dlopen at first use, so it is not a
  # needed library of the binary, and dontPatchELF below keeps its directory on
  # the run path. The language data ships in the same derivation, at
  # $out/share/tessdata, and the wrapper below is what points neru at it, since
  # a Nix store path is not somewhere the runtime search of /usr/share could find.
  tesseract,
  # pipewire is how KDE Plasma sessions read the screen. KWin implements no
  # screencopy protocol, so capture there goes through xdg-desktop-portal's
  # ScreenCast session and its frames arrive over PipeWire. It is required
  # rather than optional: neru links libpipewire-0.3 dynamically, so a
  # missing library stops the daemon before any neru code runs, whatever desktop
  # it was started on.
  pipewire,
  version ? "main",
  useZip ? false,
  commitHash ? null,
  writableTmpDirAsHomeHook,
  nix-update-script,
  unzip,
  apple-sdk_15 ? null,
}:
if useZip then
  let
    appName = "Neru.app";

    # Determine architecture-specific details
    archInfo =
      {
        "aarch64-darwin" = {
          url = "https://github.com/y3owk1n/neru/releases/download/v${version}/neru-darwin-arm64.zip";
          sha256 = "sha256-DtxVDkZsOrKQccEKh8vegCS6y1A8A1NZrFFKhFkynk4=";
        };
        "x86_64-darwin" = {
          url = "https://github.com/y3owk1n/neru/releases/download/v${version}/neru-darwin-amd64.zip";
          sha256 = "sha256-SnCtHS0QzTfmgCW5Ah31Ynh1KnVSKZDLvVwcZV/e0MM=";
        };
        "aarch64-linux" = {
          url = "https://github.com/y3owk1n/neru/releases/download/v${version}/neru-linux-arm64.zip";
          sha256 = "sha256-GfYHC8MZCX12css7csiuIlFCKDVqY5Djl1qT/3g5ba8=";
        };
        "x86_64-linux" = {
          url = "https://github.com/y3owk1n/neru/releases/download/v${version}/neru-linux-amd64.zip";
          sha256 = "sha256-hiW+PaRCRdsHR7FnkB+8Snj0tz+JPorvbXJbqwVF95I=";
        };
      }
      .${stdenv.hostPlatform.system} or (throw "Unsupported system: ${stdenv.hostPlatform.system}");

    linuxLibs = [
      cairo
      libei
      libxkbcommon
      wayland
      wayland-protocols
      libx11
      libxext
      libxfixes
      libxrandr
      libxrender
      libxtst
      libxi
      fontconfig
      tesseract
      pipewire
    ];
  in
  stdenv.mkDerivation {
    pname = "neru";

    inherit version;

    src = fetchurl {
      url = archInfo.url;
      sha256 = archInfo.sha256;
    };

    unpackPhase = ''
      unzip $src
    '';

    nativeBuildInputs = [
      installShellFiles
      unzip
    ]
    ++ lib.optionals stdenv.hostPlatform.isLinux [
      patchelf
      makeWrapper
    ];

    buildInputs = lib.optionals stdenv.hostPlatform.isLinux linuxLibs;

    installPhase = ''
      runHook preInstall
      ${
        if stdenv.hostPlatform.isDarwin then
          ''
            mkdir -p $out/Applications
            mv ${appName} $out/Applications
            cp -R bin $out
            mkdir -p $out/share/man/man1
            mv share/man/man1/*.1 $out/share/man/man1/
          ''
        else
          ''
            mkdir -p $out/bin
            mv bin/neru $out/bin/neru

            # autoPatchelfHook sets the interpreter before the rpath. With
            # patchelf 0.19.2 that order leaves .dynamic in a read-only
            # segment, and the loader segfaults before neru runs. See
            # NixOS/patchelf#674. Setting the rpath first, in a separate call,
            # avoids the bug.
            patchelf --set-rpath ${lib.makeLibraryPath linuxLibs} $out/bin/neru
            patchelf --set-interpreter "$(cat $NIX_CC/nix-support/dynamic-linker)" $out/bin/neru
            mkdir -p $out/share/man/man1
            mv share/man/man1/*.1 $out/share/man/man1/
          ''
      }
      runHook postInstall
    '';

    # The release binary is already stripped (go build -s -w), so strip has
    # nothing to remove. It still rewrites the program headers. On x86_64 with
    # patchelf 0.15.2 that leaves the patched .dynstr outside every LOAD
    # segment, and the loader segfaults before neru runs.
    dontStrip = stdenv.hostPlatform.isLinux;

    # Fixup shrinks the run path to the binary's needed libraries. neru loads
    # libtesseract with dlopen, so that would drop its directory.
    dontPatchELF = stdenv.hostPlatform.isLinux;

    # only install completions on macOS
    # unable to make it work on Linux (do it manually please, sorry)
    postInstall = ''
      if ${
        lib.boolToString (
          stdenv.buildPlatform.canExecute stdenv.hostPlatform && stdenv.hostPlatform.isDarwin
        )
      }; then
        installShellCompletion --cmd neru \
              --bash <($out/Applications/Neru.app/Contents/MacOS/neru completion bash) \
              --fish <($out/Applications/Neru.app/Contents/MacOS/neru completion fish) \
              --zsh <($out/Applications/Neru.app/Contents/MacOS/neru completion zsh)
      fi
    ''
    + lib.optionalString stdenv.hostPlatform.isLinux ''
      # --set-default, so a user who exports their own TESSDATA_PREFIX (a
      # tessdata_fast checkout, another language) keeps it.
      wrapProgram $out/bin/neru \
        --set-default TESSDATA_PREFIX ${tesseract}/share/tessdata
    '';

    doInstallCheck = true;
    nativeInstallCheckInputs = [
      versionCheckHook
    ];

    passthru.updateScript = gitUpdater {
      url = "https://github.com/y3owk1n/neru.git";
      rev-prefix = "v";
    };

    meta = with lib; {
      description = "Navigate macOS without touching your mouse";
      homepage = "https://github.com/y3owk1n/neru";
      license = licenses.mit;
      platforms = platforms.darwin ++ platforms.linux;
      mainProgram = "neru";
    };
  }
else
  let
    shortHash = if commitHash != null then lib.substring 0 7 commitHash else null;

    pversion = "${version}${if shortHash != null then "-${shortHash}" else ""}";
  in
  # Build from source
  buildGoModule (finalAttrs: {
    pname = "neru";
    version = pversion;

    # Fixup shrinks the run path to the binary's needed libraries. neru loads
    # libtesseract with dlopen, so that would drop its directory.
    dontPatchELF = stdenv.hostPlatform.isLinux;

    src = lib.cleanSource ../.;

    # scripts/update-nix-hashes.sh writes this, and the four zip hashes above.
    # The nix-hashes workflow runs it after every push to main.
    vendorHash = "sha256-rDwwVI0V3XLeGiAxDfORPKYwBQB6AxlJKpOR1wUsuio=";

    ldflags = [
      "-s"
      "-w"
      "-X github.com/y3owk1n/neru/internal/buildinfo.Version=${finalAttrs.version}"
    ]
    ++ lib.optionals (commitHash != null) [
      "-X github.com/y3owk1n/neru/internal/buildinfo.GitCommit=${commitHash}"
    ];

    subPackages = [ "cmd/neru" ];

    nativeBuildInputs = [
      installShellFiles
      writableTmpDirAsHomeHook
    ]
    ++ lib.optionals stdenv.hostPlatform.isLinux [
      pkg-config
      makeWrapper
    ];

    buildInputs =
      lib.optionals stdenv.hostPlatform.isLinux [
        cairo
        libei
        libxkbcommon
        wayland
        wayland-protocols
        libx11
        libxext
        libxfixes
        libxrandr
        libxrender
        libxtst
        libxi
        fontconfig
        tesseract
        pipewire
      ]
      ++ lib.optionals stdenv.hostPlatform.isDarwin [
        apple-sdk_15
      ];

    # pipewire's libspa-0.2.pc carries `-fno-strict-overflow` in its Cflags, and
    # libpipewire-0.3 pulls it in via Requires. cgo refuses any pkg-config flag
    # outside its allowlist, and that one is not on it, so the linux adapter
    # fails to build until cgo is told the flag is safe.
    env = lib.optionalAttrs stdenv.hostPlatform.isLinux {
      CGO_CFLAGS_ALLOW = "-fno-strict-overflow";
    };

    # Build with the toolchain nixpkgs ships, never a downloaded one. go.mod
    # carries a `toolchain` line pointing at a Go patch release newer than
    # nixpkgs has, so that everyone building with a network — contributors, CI,
    # the release workflow — picks up the fixed standard library. This sandbox
    # has no network, so honouring that line would fail the build outright
    # rather than silently fall back. `local` ignores it and uses the nixpkgs
    # Go, which still satisfies the `go` directive (the actual floor). Nix
    # builds therefore track nixpkgs' Go patch level, as they always have, and
    # pick the fixed standard library up when nixpkgs does.
    preBuild = ''
      export GOTOOLCHAIN=local
    '';

    postInstall = ''
      # generate man pages
      mkdir -p $out/share/man/man1
      go run -ldflags="-X github.com/y3owk1n/neru/internal/buildinfo.Version=${finalAttrs.version}" ./cmd/genman $out/share/man/man1

      # install shell completions
      if ${lib.boolToString (stdenv.buildPlatform.canExecute stdenv.hostPlatform)}; then
      	installShellCompletion --cmd neru \
      	--bash <($out/bin/neru completion bash) \
      	--fish <($out/bin/neru completion fish) \
      	--zsh <($out/bin/neru completion zsh)
      fi
    ''
    + lib.optionalString stdenv.hostPlatform.isLinux ''
      # tesseract resolves its language data at run time, and it lives in a
      # store path no filesystem search would find. --set-default, so a user who
      # exports their own TESSDATA_PREFIX keeps it.
      wrapProgram $out/bin/neru \
        --set-default TESSDATA_PREFIX ${tesseract}/share/tessdata
    ''
    + lib.optionalString stdenv.hostPlatform.isDarwin ''
      # Create a simple .app bundle on the fly for macOS source builds.
      mkdir -p $out/Applications/Neru.app/Contents/{MacOS,Resources}

      cp $out/bin/neru $out/Applications/Neru.app/Contents/MacOS/neru

      cp ${finalAttrs.src}/resources/icon.icns $out/Applications/Neru.app/Contents/Resources/icon.icns
      cp ${finalAttrs.src}/resources/Neru.entitlements $out/Applications/Neru.app/Contents/Resources/Neru.entitlements

      SRC_PLIST=${finalAttrs.src}/resources/Info.plist.template

      sed "s|VERSION|${finalAttrs.version}|g" $SRC_PLIST > $out/Applications/Neru.app/Contents/Info.plist

      echo "✅ Neru.app bundle created at $out/Applications/Neru.app"
    '';

    passthru = {
      updateScript = nix-update-script { };
    };

    meta = with lib; {
      description = "Keyboard-driven navigation tool for macOS and Linux";
      homepage = "https://github.com/y3owk1n/neru";
      license = licenses.mit;
      platforms = platforms.darwin ++ platforms.linux;
      mainProgram = "neru";
    };
  })
