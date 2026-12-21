# Native memory workloads

The [allocator worker](worker.t4) belongs to the
[bounded allocator comparison](../native_frontend/README.md#allocator-lifecycle).
Use the separate [soak driver](soak/main.t4) for the historical Linux x64
memory tests. It does not change Verify, CI, the compiler or the allocator.

## Plans and source bytes

Use a verified recovery compiler and an empty private working directory.
Start in the checkout root. Keep the two CI inventories and `templates/`
together. No Go sources or helper executables are required for a native run.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_memory/soak/main.t4 -o "$work/soak"
PATH='' "$work/soak" plan direct
PATH='' TETRA_MEMORY_SOAK_TIER=full "$work/soak" stage direct "$work/full"
PATH='' TETRA_MEMORY_SOAK_TIER=short "$work/soak" stage direct "$work/short"
PATH='' TETRA_MEMORY_SOAK_TIER=full "$work/soak" stage cold "$work/light"
```

Each plan includes the policy, caller setting, resolved tier, loop bound
and observer. Each of 36 rows binds the full case ID, both limits in KiB,
the historical full sample expectation and the rendered source hash.
The historical column is never a measurement. Staging needs a new output
directory. It writes the same plan and the exact sources for inspection.

- Direct mode defaults to light for an absent or empty variable. Other
  accepted values are `light`, `short` and `full`. Unknown values fail.
- Cold mode uses the checked-in light policy even if the caller requests
  full. Light adds the observable boundary before the return. Short uses
  the same 200,000 rounds without the marker. Full restores the original
  folded expressions and 2,000,000 rounds.
- Exact cold refuses before staging because the profile has four unresolved
  requirements. No argument permits a local override. Measuring an exact
  resident peak in direct mode does not admit the exact cold profile.

The templates were frozen from the reference source expressions before
rendering. Their names replace the parent/child separator with a period.
Map pins use the ordered fully qualified case ID, tab, lowercase file
SHA-256 and LF. A profile or source change needs an independent review
of all maps. There is no expectation update command.

## Check resident samples

The [offline comparison](smaps.t4) tests the [Linux x64 reader](resident.t4).
Run it with a new directory under the private working directory:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_memory/smaps.t4 -o "$work/smaps"
PATH='' "$work/smaps" "$work/samples" >"$work/samples.tsv"
```

Check both exit status and output. The driver verifies three independently
pinned blocks: 30 TOTAL and REFRESH rows, 19 ROLLUP rows and six STATUS
rows. Each row contains the group, case name, flags, measurements in KiB and
the SHA-256 of the input bytes. Fields use tabs and each row ends in LF.
The first two blocks measure Rss, Pss and AnonHugePages.

- TOTAL reports whether the parser rejected the sample. Rejections carry
  zero totals.
- REFRESH has no flags. It rereads one descriptor after growth and shrinkage.
  Changing the grown sample to 4097 KiB must make the comparison fail.
- ROLLUP reports layout reuse, then rejection. The first 12 rows use the
  original names. The seven unnamed learning cases use zero-based indices.
  In a private copy, seed only `different values` with the moved mapping.
  The check must fail even though all numeric totals still match.
- STATUS reports validity and VmHWM. Zero is a parsed value. A missing
  field or invalid amount has a false flag and a zero placeholder. Change
  the validity comparison to reject zero in a private copy. Only the zero
  row should change and the command must exit 1.

The reader prefers `smaps_rollup`. Only absence permits fallback to `smaps`.
It reads to EOF at each sample and rejects a full buffer, even when the
prefix parses. For fixed-width kernel records the reader copies the header
and labels after full validation. It reads all values anew. If a label,
range, unit or column changes shape, it falls back to the full parser.
No descriptor shares a layout with another descriptor.
The driver allows 16 KiB per synthetic sample. The live control allows 1 MiB.

## Measure the light workloads

The host needs Bubblewrap, private Linux namespaces, procfs, glibc, the
x64 loader, child observation and syscall notifications. The two cap
controls use the system's `/bin/true` as in the original tests. Run on a
quiescent host, with the compiler from the pinned recovery:

```sh
PATH='' "$work/soak" run cold "$work/native" "$compiler"
```

Compilation uses the explicit v2 allocator. Each compilation and launch
gets a new namespace, an empty executable search path and a 30-second
deadline. The observer only follows its own freshly forked fixture. It
checks the executable identity, applies and reads back the address-space
limit and refuses process creation during the light loop. At the only
marker write it checks the allocator ABI, provider and layout digests,
live count and logical bytes. At exit it checks VmHWM and the return code.
The live check requires positive VmHWM and VmPeak. VmPeak is a separate
virtual-memory measurement. Before running light cases, the observer must
reject a successful exit without the marker and a fixture that tries to
fork. Check the separate `missing-boundary` and `fork` launch records.
Each must exit 2 with its own diagnostic and empty stdout.

The RSS refusal control checks terminal RSS and huge pages against the full per-mapping sum
between two reads at the same stop. Terminal RSS is a lower bound,
not a full peak trace.

The second launch keeps the original 1,000,000 KiB negative control.
If the native executable still succeeds, the driver records a failure
and also tests a 12,288 KiB cap. This extra measurement cannot turn the
failure into a pass. The current native allocator uses less virtual
space than the reference. Expect exit 1 on this difference.

Keep the whole directory, including the per-launch NUL-separated argv,
stdout, stderr, status (deadline, capture, wait, signal and exit), plan,
programs and `observations.tsv`. Inspect `failed.sha256` for a complete
comparison with cap failures. Only a passing native run can produce
`evidence.sha256`. Treat incomplete directories as failures.

For an independent observer control, use the previously reviewed **data
set of subject executables** from the reference build, one `.t4.bin`
per light program. The reference mode checks the entire ordered binary
map before execution and writes a separate `reference.sha256`. It cannot
authorize the native build or a cold run.

```sh
PATH='' "$work/soak" reference cold "$work/reference" "$reference_bin"
```

For negative tests, alter one template byte in a private copy or substitute
one reference binary from the native run. Both must fail before executing
a workload. Neither can publish a success manifest.

## Measure short and full resident peaks

Use the same host and recovery compiler as for light. These direct
comparisons can take several minutes per program. Each measurement has
a 600-second supervisor deadline. Compilations and other launches retain
the 30-second deadline. This is not the shared 300-second exact cold gate.

```sh
case_id=./compiler/tests/memory/TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap
PATH='' TETRA_MEMORY_SOAK_TIER=short "$work/soak" run direct "$work/s" "$compiler" "$case_id"
PATH='' TETRA_MEMORY_SOAK_TIER=full "$work/soak" run direct "$work/f" "$compiler" "$case_id"
```

Use `reference` instead of `run` with the independent directory of
36 executables for that tier instead of the compiler. The reference
check verifies the entire product map before running a single case.
Use the full ID from the plan. A prefix or unknown name fails before
staging. Omit the ID for the entire roster. Cold does not accept selection.
An explicit selection keeps the complete plan, records `selected.txt` and
produces only `partial.sha256` or `partial-failed.sha256`. Check the exit
status and every row. Missing or incomplete evidence is a failure.

The [observer](soak/main.parts/peak.t4) follows only its own newly forked
fixture. After exec it verifies the file, sets and reads back the address
limit, and measures before the first instruction. It reads the resident
totals at each memory syscall entry. A successful return can be omitted
only with matching Linux x64 register and syscall evidence that the call
cannot grow residency. A mapping with unproven behavior or an attempt to
lock memory disables this optimization. It retains both edges thereafter.
It refuses a second image, thread or process and incomplete event evidence.
These are single-process comparisons. They do not cover the threaded cases.

The report records actual samples, peak Rss, Pss and AnonHugePages in KiB,
layout reuse and proven omissions. Full measurements are compared to the
historical full count, even if the live reference differs. The short form
does not borrow this expectation. Both forms keep the tight address-space
control. A failed count or cap comparison exits 1. The short and full
controls also touch 4 MiB, optionally remove access and discard the pages.
They require a peak of at least 4 MiB before a smaller terminal sample.

To retain the optional original for the full branch-arm case, set
`TETRA_MEMORY_NATIVE_RECEIPT_DIR` to an existing private absolute directory
and `TETRA_MEMORY_NATIVE_RECEIPT_ATTEMPT` to a unique attempt ID. Use a
different directory per run. The selected path is the actual
`/branch-arm-release-proof` in the private namespace. The driver records
an observation only after verifying exit and empty program streams. It
applies the resident bound separately and still runs the tight control
after a sample count difference. Never infer a pass from the receipt.

## Check branch-arm receipt encoding

The [writer](receipt.t4) preserves the optional full-tier observation
format. The [comparison](receipt_check.t4) produces **synthetic fixtures**
in a new private directory. Do not submit them as observations of a run.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_memory/receipt_check.t4 \
  -o "$work/check"
PATH='' "$work/check" "$work/synthetic"
```

The command checks the exact bytes and mode of three files against the
reference writer. It prints the attempt, size and SHA-256 of each file.
Reusing the destination must fail. The writer checks the attempt, source
digest, subject, cap, counters, wait status and combined stream bound.
An empty captured stream is distinct from a missing capture.

The writer needs the compiler string pool and the shared output buffer.
Call it only on the full branch-arm path after waiting for the child.
It publishes with no replacement in a private directory owned by the caller.
It does not infer executed rounds or an image digest from the selected
path. A resident peak above the limit still belongs in the receipt. The
caller must evaluate the limit independently. No light run uses this writer.

## Read a pinned original

The [Linux x64 reader](readback.t4) implements the options of
`validate-test-all-summary read-branch-arm-memory`. It takes absolute
paths. The original must be a local, owner-only file (0600) in a private
directory (0700) owned by the reader. Use an independently pinned
expectation. Never derive the expected digest from the file being checked.

For the synthetic example above, use an absolute `$work` and run:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_memory/readback.t4 -o "$work/read"
PATH='' "$work/read" \
  --receipt "$work/synthetic/branch-arm-memory-ordinary-fixture.json" \
  --expectation "$PWD/tools/native_memory/ordinary.expected.json" \
  --expectation-sha256 5fbfcc3d2d1c92355a71ad7c0e6a745a197d8a8ce6c738cd931adbff12a73e02
```

The checked-in expectation applies only to the synthetic ordinary fixture.
The example must return `bytes_verified`, three stdout bytes and eight
stderr bytes. Substitute `branch-arm-memory-empty.json` without changing
the expectation. The command must exit 2 with a size diagnostic and no
report. A successful report still lists eight unavailable facts. It cannot
establish actual rounds, the executed image or a parent verdict.

The Tetra reader rejects a symbolic link as the receipt directory. It
checks exact field order, canonical separators and standard padded base64.
Some malformed encodings can give a different refusal diagnostic than
Go's decode-and-reencode path. No required caller has switched.
