# Compare and restore declared generator outputs

This Linux x64 tool checks one caller-selected Tetra generator, one or more
outputs and at least one declared asset or fixture. It uses the compiler and
coordinator pins from the [recovery profile](../native_bootstrap/linux-x64.json).
Use a private, quiescent checkout with a trusted generator. Bubblewrap,
user namespaces, glibc and the Linux x64 loader are required. For the
[current compiler](../native_launch/pair.t4), only its paired coordinator
can run. The earlier compilers `TIMED_CC` and `DIAG_CC` require their
original `TIMED_READER`. Historical compilers `OLD_CC` and `PRIOR` require `OLD_READER`
in [main.t4](main.t4). Comparison also accepts `LEGACY` with that reader.
The driver selects the reader from the compiler bytes before launch.
The compiler must also match the verified source attempt.

The coordinator checks the original source attempt before and after
generation. The driver requires a verified passing v2 receipt, a complete
dependency graph and the v2 declared file index. It checks the current
manifest, file bytes and lengths against that index. It does not execute
stored programs or use the recorded output as an input to the generator.

Each launch gets a separate namespace and temporary directory. The project
mount contains the generator and its declared data files, read-only at their
relative paths. A private copy of the pinned compiler runs the generator.
The environment has an empty executable search directory, C locale and UTC.
Each launch has 120 seconds. Both runs must exit zero with empty stderr and
write the recorded bytes to stdout (at most 4 MiB including headers).

With one output the generator writes only its bytes. With multiple outputs,
start with `tetra.generated.v1` and LF. For each generated path in input
manifest order, write the following without extra separators:

1. The exact UTF-8 path and LF.
2. The decimal byte count and LF. Use no sign or leading zeros.
3. Exactly that many bytes. An empty output has a count of zero.

The driver computes headers, offsets and destination paths from the checked
dependency index. It never uses a generator-supplied name to select a file.
Duplicate, missing, extra and reordered frames fail. A simple single-output
comparison retains the v1 receipt. All other operations use v2.

## Reproduce the comparison

From the checkout root, set `release` to the absolute path of the reviewed
release. Set `work` to a new, empty private directory. Build the driver and
stage the one-test fixture. All expected bytes come from the fixture.

```sh
PATH='' "$release/tetra" build -I tetra-compiler -I . \
    tools/native_generation/main.t4 -o "$work/generation"
src=tools/native_generation/testdata
mkdir -p "$work"/{examples,lib,packages,testdata,tools/native_verify}
cp "$release/verify" "$release/tetra" "$work/"
cp "$src/cases.json" "$src/inputs.json" "$work/tools/native_verify/"
cp "$src/test.t4.in" "$work/examples/test.t4"
cp "$src/value.t4.in" "$work/lib/value.t4"
cp "$src/generator.t4.in" "$work/testdata/make.t4"
cp "$src/a.txt" "$work/testdata/first asset"
cp "$src/b.txt" "$work/testdata/second"
cp "$src/a.txt" "$work/testdata/not-declared"
cd "$work"
PATH='' ./verify run --compiler tetra
```

Set `attempt` to the exact relative attempt path from the receipt. Use
the working directory's `./verify`, a relative compiler path without links
or relative steps, the trusted generator path and a new evidence directory:

```sh
PATH='' ./generation "$attempt" tetra testdata/make.t4 result
```

The fixture reads both inputs, checks that the expected output and a
nondeclared file are absent and checks that creation is refused even in
an owner-writable directory. Inspect `result/generation.json` and retain
the whole directory. It includes the source receipt, dependencies,
staged inputs, NUL-separated arguments, stdout, stderr and status rows
(timeout in milliseconds, capture, wait, signal and exit).

## Restore and test four products

In a separate fresh fixture use the same release, driver, registry, asset
and second input as above. Before the reference run, use the following
files instead of the single-output manifest, test and generator. Keep
`lib/value.t4` from the original fixture. Run these setup commands from
the checkout root with the same `src` and the new `work`:

```sh
cp "$src/bundle/inputs.json" "$work/tools/native_verify/inputs.json"
cp "$src/bundle/test.t4.in" "$work/examples/test.t4"
cp "$src/bundle/generator.t4.in" "$work/testdata/make.t4"
cp "$src/bundle/other.t4.in" "$work/lib/other.t4"
cp "$src/b.txt" "$work/testdata/two bytes"
: >"$work/testdata/empty"
cd "$work"
PATH='' ./verify run --compiler tetra
```

Keep that original attempt and its image. In this disposable fixture only,
move the four generated files aside. With `attempt` set to the original
relative path, run:

```sh
PATH='' ./generation restore "$attempt" tetra testdata/make.t4 production
```

`restore` checks the original receipt and the live generator, inputs and
manifest. It does not need the live output files. After two isolated runs
match the reference it writes new files under `production/products/`.
It never replaces working files. Ignore any destination without a valid
`generation.json` and a successful exit.

Independently compare the products with the original fixtures and retain
the SHA-256 of `production/generation.json` as `pin` before testing them.
Restore only the missing files. Keep the original driver at the same path.

```sh
cp -n production/products/lib/other.t4 production/products/lib/value.t4 lib/
cp -n production/products/testdata/empty "production/products/testdata/two bytes" testdata/
PATH='' ./generation prove production "$pin" "$attempt" tetra testdata/make.t4 proof
```

Use `prove` only with **trusted current project sources**. It checks the
pinned production, both streams, the tool and host identities, all listed
products and the original test inputs. It repeats the isolated comparison.
Then it launches a new `./verify run` in the caller's checkout. This source
run is outside the generator namespace. The driver checks the new receipt
through history and requires matching source, registry, dependency, graph
and inventory hashes. Both launches have a 120-second limit. Retain the
production, proof and both source attempts. A new pass alone is insufficient.

This establishes local production and subsequent testing of those exact
bytes. It does not authenticate an author, identify the first producer of
historical files, or prove which physical copy supplied identical bytes.

## Failure controls

Use a new destination for each check. Failed attempts must have no
`generation.json`. Work only in the staged fixture.

To check pairing, stage the bundle twice, once per release. Compare both
with the same driver. Check each receipt's reader and compiler digests
against the two executables. Copy the other release's compiler into each
fixture under a new name. Retry with that name and the original attempt.
Both crossed pairs must exit 2 with `missing or changed input: verify`
before creating `before.argv`.

1. Specify `testdata/second` as the generator. Expect refusal before launch.
2. Replace `testdata/second` with the first asset. The old attempt must
   fail before generation. Record a new passing source run. The generator
   must now exit 7 and the driver must return 2.
3. Restore the second input. Change `return true` to `return 1 == 1` in
   `lib/value.t4`. Record another passing source run. The generator still
   exits zero, but the byte comparison must return 1.

4. In the bundle fixture replace the second frame path with the first,
   omit the last frame or change its payload to `A` and LF. For each change,
   obtain a new passing source reference. Restoration must exit 1 without
   a product directory, even if the generator exited zero.
5. Change the pin or truncate `second.stdout` in a copy of the production.
   Proof must fail before the first generator launch. In the current test
   change 42 to 41, then separately to `40 + 2`. Both proofs must fail,
   including the second run where the test itself still passes.

The driver does not trace all system reads, certify untrusted programs or
replace a required source gate.
