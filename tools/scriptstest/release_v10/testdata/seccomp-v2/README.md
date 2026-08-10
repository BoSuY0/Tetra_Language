# Seccomp v2 negative fixtures

These files are intentionally invalid inputs for the closed V1-041P parser boundary. They are fixtures only and are never policy or object byte authority.

- `duplicate-key.json` proves duplicate member rejection.
- `floating-number.json` proves floating JSON number rejection.
- `trailing-lf.json` proves the no-trailing-LF JCS boundary.
