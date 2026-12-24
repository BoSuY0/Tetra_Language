# Native compiler and coordinator bootstrap

This Linux x64 comparison path builds a new private release. It never updates
the checkout launchers. It does not yet replace the full self-host suite.
Run from a trusted source root on a quiescent filesystem with procfs, glibc
and the x64 ELF interpreter available. Use a private output parent outside
the source directories. The driver also needs PID descriptors, access to
`/proc/thread-self/children` and permission to become a child subreaper.
Do not treat the driver as a sandbox.

## First driver

Start with the **reviewed raw seed**, not the installed CLI. If only the
compressed seed is available, the initial trust step still needs a trusted
SHA-256 checker and gzip decoder. Verify these pins independently against
the reviewed revision. Stop on **any** mismatch or command failure.

```sh
set -eu
mkdir -p "$PWD/.cache"
work=$(mktemp -d "$PWD/.cache/bootstrap-XXXXXXXX")
seed=tetra-compiler/seed/linux-x64
pins=a787e2313e82dd26251778cede1e9783dcf62fc7d37f02c7250e661c2081c49c
packed=7ac2c7e7d413585fcc0a3a32e266f563572eb8c5800c1a99ed3d40d798f83953
raw=d17f68695f72613b940b9185b79fee0b4ddc2807b06aef759c44d48f1e936975
printf '%s  %s\n' "$pins" "$seed.sha256" | sha256sum -c -
cp "$seed.gz" "$work/seed.gz"
printf '%s  %s\n' "$packed" "$work/seed.gz" | sha256sum -c -
gzip -dc "$work/seed.gz" >"$work/seed"
printf '%s  %s\n' "$raw" "$work/seed" | sha256sum -c -
chmod 500 "$work/seed"
env PATH='' "$work/seed" build --memory-runtime-v2 -I tetra-compiler -I . \
  tools/native_bootstrap/main.t4 -o "$work/driver"
env PATH='' "$work/driver" build "$work/first"
```

The raw seed builds the driver directly. The driver verifies the exact
manifest and compressed bytes, inflates in Tetra and checks the raw hash
before running stage zero. Neither the coordinator nor a reference helper enters
this chain. The driver ignores ambient compiler overrides.

## Subsequent builds and recovery

Use a previously verified driver. Supply a **new** canonical directory name
under an existing parent, without links or `..` components. Keep the prior
release intact. For explicit recovery, supply the prior compiler's approved
digest from independent records, never a hash read from the suspect file.

```sh
env PATH='' "$work/first/bootstrap" build "$work/next"
env PATH='' "$work/first/bootstrap" recover "$work/rebuilt" "$work/first/t" "$approved_sha256"
```

Recovery omits the seed files. It rebuilds from current trusted sources with
the specified prior compiler. To roll back instead, select the previous
verified release by its original path. There is no automatic fallback.
Keep the driver matched to the reviewed seed and toolchain index.

The driver snapshots Tetra sources, pinned providers and two smoke fixtures.
Each child runs with a 30-second group timeout, private temporary and cache
directories and an empty executable search directory. The driver checks the
native ELF layout, the bundled providers, byte equality of stages two and
three and a separate direct rebuild. It checks recursion, exact test output
and the coordinator's acceptance and refusal of real and empty reports.

On success a single no-replace rename publishes `tetra`, `t`, `verify`,
`bootstrap` and `release.sha256`. The hidden sibling printed on stderr
retains the snapshot, stage binaries, hashes, environment, argument lists,
streams and process status records. A status row contains capture status,
wait status, signal and exit code. Keep failed attempts for diagnosis.
If directory sync fails after rename, treat the visible release as unverified.

## Isolated comparison

Use a trusted raw-seed driver from the first step. From the trusted source
root, supply an independently checked baseline and a new proof directory:

```sh
env PATH='' "$work/driver" prove "$work/proof" tools/native_bootstrap/linux-x64.json
```

The baseline binds the compiler to the separate `bootstrap.sh --self-host -o`
reference build after the static island evidence correction. The timed verifier
pin comes from a separate build with the earlier G compiler, which first
reproduced the previous verifier. It uses the same source suite from
receipt `1797521005046053281-3399484`. Its dependency
index includes the compiler identity. When only that identity changes, verify
the prior index digest and substitute the reference build hash in its single
compiler field before hashing the exact bytes. Review changes against the
accepted route. Never refresh these fields from a proof run.
The driver requires Linux namespaces, /usr/bin/bwrap, glibc and the x64
loader. Missing facilities stop the comparison. Run on a quiescent host.

Tetra prepares a read-only build snapshot and another without either seed
input. It checks that the seed cannot link the driver without libc, builds
the driver twice with libc, and runs each in its own clean filesystem.
Recovery uses only the second bootstrap and first compiler with seedless
inputs. A truncated compiler must fail without publishing a release.
Three separate source gates then compare the pinned cases and graph with
fresh result stores. These cases are only the repository source suite.

The destination contains `proof.sha256`, not an installed release. Relative
names refer to the private evidence root printed on stderr. Namespace launch
arguments in `logs/*.argv` are NUL-delimited. Keep that root, including failed
attempts, for inspection. Neither this proof nor an ordinary build changes
the installed launchers or replaces the accepted verification route.

## Minimal installation

Use a release directory from a successful build or recovery. The Tetra host
driver reads the pins and two local fixtures from the trusted source root.
It copies just the approved launcher pair. It never mounts the checkout,
driver, verifier or seed in the installed environment.

```sh
env PATH='' "$work/driver" installed "$work/bare" "$work/rebuilt" \
  tools/native_bootstrap/linux-x64.json
```

Each child runs in a fresh namespace. The project directory persists across
commands. Only the successful desktop link receives the 15 Linux providers
listed in `main.parts/projects.t4`. The driver does not open a display.
All providers are required for this profile. Only the host runs bwrap.

The driver checks both launchers, target ABI reports, a locked app, package
round trip, core import, benchmark, formatting, doctests, editor smoke,
desktop and Web artifacts, shaders and damaged bundle diagnostics. It checks
the good launcher again after testing the damaged copies. Keep the evidence
root printed on stderr with the resulting `installed.sha256` manifest.

## Direct self-host samples

Use the driver from a verified build or build it with the raw seed above.
From the repository root, supply the directory containing the approved
bundled compiler named `tetra`. Keep the result and the private evidence
directory printed on stderr. The destination must be new.

```sh
env PATH='' "$work/driver" samples "$work/check" "$work/first" tools/native_bootstrap/linux-x64.json
```

This command exercises 42 fixtures from `scripts/dev/selfhost.sh` without
running the script. It verifies the compiler against the profile and checks
the source bytes, order, names, modes and expected exits against one pin.
Each of 69 launches uses a 30-second deadline and a separate namespace.
Only the compiler, read-only fixtures, private program directory and
system facilities are present. The driver retains NUL-delimited arguments,
exit details, stdout, stderr and each of the 27 explicitly built programs.
It publishes `samples.sha256` only after the last check.

- Hello must print the exact greeting. The isolation fixture must exit 1
  and print the full four-test transcript with the expected failure.
- Thirteen optimized runs, one cooperative actor run and the no-heap
  frame-view build and execution must succeed.
- The 25 smoke samples must build and return their own expected status.
  These include the non-42 exits for struct construction, globals and ranges.

For controls, replace one source in a disposable copy or supply the raw
seed instead of the installed compiler. Neither may publish a result.
Changes to the roster need independent comparison with the reference
script and original inputs. Do not copy a new pin from a candidate run.
Other self-host loops, platform branches and service checks are separate.

## Regression checks

Use a new private copy of the trusted source tree. Place the seed-built
driver at `./driver`. Start without `./reference`, `./probe` or `proof/`.

```sh
bash scripts/dev/bootstrap.sh --self-host -o "$PWD/reference"
env PATH='' ./reference build -I tetra-compiler -I . testdata/selfhost/native_bootstrap.t4 \
  -o "$PWD/probe"
env PATH='' ./probe
```

The probe checks the reference, damaged manifest and payload, collision,
wrong recovery digest, recovery and preservation of the first release.
For the unequal-stage control, build a separate driver in a disposable
copy with only the third invocation's `--bundle-toolchain` removed.
Expect `compiler differs from stage2: stage3` and no published directory.
Do not add an environment flag that bypasses the real stage check.
