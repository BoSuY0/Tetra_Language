# scripts/release/v0_4_0

`gate.sh` is the v0.4.0 release gate entrypoint.
`helpers.sh` contains only shared summary, step recording, and artifact hash
helpers used by that entrypoint.

`security-review.sh` owns the v0.4.0 security-review validation boundary.

Keep v0.4.0-specific release behavior in this directory. Do not add
root-level compatibility wrappers under `scripts/`.
