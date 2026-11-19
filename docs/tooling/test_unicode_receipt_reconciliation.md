# Local Unicode receipt reconciliation

`tools/internal/verify/unicodefacts.Reconcile` reconciles named calls
from the [SWO-75 checker receipts](test_unicode_checker_facts.md).
It reads local files on Linux. It does not run a test, checker, compiler
or command; the protected summary, producer, parity and profiles do not
call it.

## Inputs

The caller supplies a private absolute receipt directory and an
expected `Scope`: a fresh attempt label, scope kind, Linux x64 target,
candidate commit and tree, independently pinned source-revision and
effective-environment SHA-256 values, and the three Unicode switches.
Whole-file scope requires the exhaustive switch to be `1` and both
Bidi bounds empty. Fixture scope is distinct and requires those fields
empty. The environment digest and source-revision digest name caller
inputs; the reconciler does not compute them by reading the candidate.

Each `Expectation` names one subject, exact Go case and optional inline
call, run/rejection mode, fixture path, and independently expected
fixture, checker and frame size/SHA-256. It also names the exact expected
native status, including the row/count and check code. Each `Binding`
comes from independent custody of one receipt: it binds that case, the
same full scope and the size/SHA-256 of the original complete receipt
bytes. These are distinct inputs. Calling the reader on old files or
deriving a binding and an expectation from the same unchecked file
does not independently establish anything about the execution.

The reader handles at most 64 explicit cases and bindings. It derives
the exact SWO-75 filename under the appropriate attempt/subject
directory. It does not discover other rows from disk, expand a parent
result, or count unrelated files. Each selected file must be regular,
read-only (0400), at most 384 KiB, and match its independent binding.
It must have the exact SWO-75 JSON encoding, including the final LF;
unknown fields, duplicate keys, missing zero-valued fields and
reformatted receipts are refused. Embedded frame bytes are size-
and hash-checked against the expected pin. For a positive frame,
the tag, lengths, row count and window must agree; whole-file batch
labels are checked against the frame's inclusive window. Rejection
frames can intentionally be malformed, empty or short, so their
exact independent bytes are checked without trying to repair them.
The two inline rejection calls are checked as separate calls of
`failure-status`, not as a parent result.

## Outcomes

- `LOCAL_MATCH` means the expected status equals the parsed, locally
  bound terminal. A valid run pairs exit 42 with `P`, a positive count
  and zero check; an explicit rejection pairs exit 1 with the exact
  expected `F` row and nonzero check. Matching either is not Go PASS.
- `LOCAL_MISMATCH` means the inputs are bound and there is a consistent
  native terminal, but its exact status differs. This includes an
  unexpected accept/reject or the wrong row, count or rejection check.
  The parsed terminal remains available if unrelated rows, files or
  bindings go missing.
- `INCOMPLETE` means no qualifying terminal: missing or duplicate
  binding, file or byte mismatch, wrong context or mode, missing or
  interrupted process, invalid status/stream lengths, diagnostics on
  stderr, or an inconsistent status/exit pair. Generic nonzero and
  ordinary exit zero are not native protocol terminals. Invalid
  expectations, duplicate expected IDs, unexpected bindings and an
  invalid root refuse the request rather than emitting a result.

These are per-call local findings only. SWO-75 does not itself record
candidate revision or effective environment, so the reader can compare
those fields only across the caller's independent inputs; it cannot
recover them from a receipt. Fixture and checker hashes in a receipt
are local claims, not kernel-attested bytes. The reader does not verify
that the process consumed every stdin byte, authenticate a caller,
establish custody, approve the dynamic batch or applicability roster,
or claim corpus completeness. There is no report-wide PASS or
automatic accepted path from existing pins.
