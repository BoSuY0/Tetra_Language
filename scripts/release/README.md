# Release checks

On Linux x86-64, run `bash scripts/release/gate.sh --phase9` to build the release
bundles, install the Linux bundle outside the checkout, and run the five reference
projects. See the [portfolio prerequisites](portfolio/README.md).

Run `bash scripts/release/gate.sh` to include the local Actor audit. The external
evidence workflow uses `--external-evidence` and requires reviewed reports.

The release tools also check API changes, binary size, reproducible builds,
security, WASI, and the web runtime. Retired roadmap tools and reports are
available at the `v1.0.0` Git tag.
