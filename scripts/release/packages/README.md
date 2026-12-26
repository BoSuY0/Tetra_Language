# scripts/release/packages

Release packaging helpers for installable Tetra distributions.

- `build-release-archives.sh` takes both archives from Git HEAD. It builds
  the Linux x86-64 binaries from that tree's native seed in a private directory,
  ignores `TETRA_STAGE0` and reads the version from the resulting compiler
  unless given `--version`. It never installs the binaries in the checkout.
  Use `bash scripts/dev/bootstrap.sh --self-host -o FILE` for uncommitted code.
  Before a release run `bash scripts/dev/bootstrap.sh --second-seed`. It shows that an older seed
  gives the same compiler.
- `render-homebrew-formula.sh` renders a Linux x86-64 Homebrew formula from a
  release source archive URL and SHA256. The formula runs the native bootstrap.

The GitHub Actions workflow `.github/workflows/release-packages.yml` wires these
helpers into GitHub Releases, GHCR image publishing, and optional Homebrew tap
updates.

Surface package distribution evidence is produced separately by
`scripts/release/surface/package-gate.sh`. That gate creates the scoped
`surface-linux-tar-v1` app package report and keeps Windows/macOS signing,
macOS notarization, and auto-update production as explicit nonclaims until
target-specific evidence exists.
