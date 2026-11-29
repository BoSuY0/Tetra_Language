# Local native Unicode checker facts

The two existing Unicode 17 exhaustive Go tests can retain per-call
facts from their native checker. This is an opt-in test-only hook. It
does not approve a profile, reconcile a roster, or publish evidence.

The local caller must provide an existing private absolute directory
in `TETRA_UNICODE_FACTS_DIR` and a fresh label (up to 64 ASCII letters,
digits, hyphens and underscores, starting with a letter or digit) in
`TETRA_UNICODE_FACTS_ATTEMPT`. With neither set, no evidence is written.
The hook is available only after the existing exhaustive test guard,
on Linux/amd64 with the Bidi range overrides empty. It does not set
the existing environment switches or affect the corpus, test selection,
checker invocations or assertions. Other Unicode tests do not emit facts.
The local directory and label are not protected job provenance.

Each subject claims a fresh `<attempt>.<subject>` directory under the
local directory. A record in that directory is named by the SHA-256 of
the case ID, a NUL separator, and the control label (empty for a named
batch or named control). The two inline negative calls in each
`failure-status` test use `inline-row-41` and `inline-row-255`; the label
distinguishes invocations without inventing Go subtest terminals.
Files are created exclusively, with mode 0400. Ignore incomplete or
unparseable files rather than treating file presence as success.

Each `tetra.test.unicode-checker-facts.v1` record contains:

- The caller's attempt label, scope, subject, Linux x64 target, exact Go
  case ID and optional inline control label. The mode (`run` or
  `rejection`) comes from the existing assertion, not the observed exit.
- The fixture path and size/SHA-256 of the exact compressed snapshot
  parsed for the frames; the digest is not a later read of the path.
  For the cached LineBreak fixture, the optional snapshot supplies both
  the shared parsed rows and their identity.
- The checker size/SHA-256 from the regular local build output. The file
  stays open across the unmodified path launch; the observer refuses
  detectable inode, size or modification-time changes. This is a local
  file identity under a trusted private build directory, not
  kernel-attested exec or defense against other writers with the same UID.
- The original bytes supplied as stdin (base64 in JSON), plus exact size
  and SHA-256. The recorder does not reconstruct headers or discard
  bytes from malformed, empty, truncated or trailing-input controls.
  It does not witness how many bytes the checker read.
- The actual waited process state, numeric exit code only for a normal
  exit, and whether the context was interrupted. The raw 13-byte
  protocol status is kept only if it matches the stock `P`/`F` grammar.
  Other output is not kept; only stdout and stderr byte counts are
  recorded. A missing process terminal or non-exit command error
  is not a receipt.

The test still checks the exact expected status, empty stderr and the
expected native exit. The receipt neither infers an exit from a Go
terminal nor represents Go PASS/FAIL/SKIP, batch coverage, or a suite
result. A test behind the `tetra_unicode_checker_facts_fixture` build tag
executes the stock native LineBreak checker on one synthetic row and
exercises bad framing, no input and a short body. It is outside the
default suite and does not run or qualify as the whole corpus.

The caller still needs independent plan/source/family pins, an approved
dynamic batch and rejection applicability roster, verified observer and
tested inputs, and protected custody of the directory and exact bytes
before any protected consumer can use these facts. No such consumer
or authority is wired here.
