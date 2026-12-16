# Installing Tetra

The self-hosted `v1.0.0` compiler runs on Linux x86-64. Use the installer, container or
Homebrew commands below once the corresponding package is published.

## Build the current native compiler

From a Linux x86-64 checkout, run `bash scripts/dev/bootstrap.sh`. This builds `./tetra` and
`./t` locally from the verified native seed, without Go or a network connection. Run `./t doctor`
to verify the result. See [the compiler guide](../../../tetra-compiler/README.md) for requirements.
The release downloads below are separate from this checkout.

## Linux x64 Release Installer

Use the GitHub Release installer after a matching release exists:

```sh
curl -fsSL https://github.com/BoSuY0/Tetra_Language/releases/download/v1.0.0/install.sh | bash
tetra version
```

The installer downloads `tetra-v1.0.0-linux-x64.tar.gz`, verifies `checksums.txt`, and installs
`tetra` plus the `t` alias into `${HOME}/.local/bin` by default.

For the current private repository, use GitHub CLI authentication so the installer can download
private release assets through the GitHub API:

```sh
GITHUB_TOKEN="$(gh auth token)"
GH_TOKEN="${GITHUB_TOKEN}" gh release download v1.0.0 \
  --repo BoSuY0/Tetra_Language \
  --pattern install.sh \
  --output - |
  GITHUB_TOKEN="${GITHUB_TOKEN}" bash
```

Override the install directory or version with:

```sh
TETRA_INSTALL_DIR="$HOME/bin" TETRA_VERSION=v1.0.0 \
  bash -c "$(
    curl -fsSL \
      https://github.com/BoSuY0/Tetra_Language/releases/download/v1.0.0/install.sh
  )"
```

## Container Image

The release workflow publishes a GHCR image:

```sh
docker run --rm ghcr.io/bosuy0/tetra-language:1.0.0 tetra version
docker run --rm -v "$PWD:/work" ghcr.io/bosuy0/tetra-language:1.0.0 \
  tetra check /work/examples/cli/flow/flow_hello.tetra
```

If the repository or package is private, authenticate to GHCR before pulling.

## Homebrew

The release workflow renders a Homebrew formula for the tap repository `BoSuY0/homebrew-tetra`.

```sh
brew tap BoSuY0/tetra
brew install tetra
tetra version
```

The v1.0.0 formula builds from the source archive with the native Tetra seed on Linux x86-64.
It needs no Go compiler. The workflow can also push
`Formula/tetra.rb` to the tap when `HOMEBREW_TAP_TOKEN` is configured and `update_homebrew_tap` is
enabled.
