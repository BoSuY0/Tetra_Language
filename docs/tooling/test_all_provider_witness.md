# Protected provider witness boundary

The test-all summary validator has an inactive GitHub witness input boundary.
It has no CLI flag, configured trust root, authenticated provider client or
publisher. Existing SWO-55 captures and verifier receipts remain local
evidence. An upload, an Actions environment variable, and a candidate-created
summary are not proof of custody or execution.

## The independently supplied inputs

1. A protected caller supplies the expected repository ID, source URI/ref
   and source commit, the exact authorized signer workflow identity and
   commit, and the expected run/job/attempt and observer revision. The tested
   commit, base and tree can differ from the orchestration source in the
   certificate. The caller retains the raw approved plan and contract pins,
   test target and environment identity, and the authorized time window.
2. A trusted adapter verifies the retained witness **as an artifact subject**
   and the matching Sigstore bundle. The inactive Linux adapter described
   below uses [GitHub CLI attestation verification][gh] with independently
   pinned verifier and trust-root bytes. Don't read verification output from
   the candidate or look up a signer or root named by the witness.
3. From **one** verified result, normalize the subject SHA-256, certificate
   issuer, numeric source repository identifier, source URI/ref/commit,
   signer workflow URI/commit, and run invocation URI. Supply a trusted log
   or timestamp-authority time from that result, not a predicate timestamp.
   [Fulcio's certificate fields][fulcio] include a run invocation URI, but
   that URI identifies the run attempt, not a particular job.
4. Independently bind that same witness and bundle digest to the exact job,
   repository, run and attempt, and the actual observer revision. The
   [Actions jobs endpoint for a run attempt][jobs] can verify membership;
   it does not establish which job held those bytes. An isolated authorized
   observer or protected evidence store must supply that link. It must be
   inaccessible to candidate steps, including signing capability. Don't
   substitute a job ID copied from the signed predicate or a sibling job.

The `githubWitnessVerifier` interface requires both the verified certificate
and this separate custody link. Reconciliation compares them with the
independent policy and then decodes those exact witness bytes. The CLI adapter
implements only the attestation half and cannot satisfy that interface.
An unavailable verifier, unsigned witness, loose job association, stale
attempt, or mismatching pin yields incomplete.

## Inactive offline GitHub CLI adapter

The adapter targets [GitHub CLI v2.102.1][gh-release], which uses
[sigstore-go v1.3.0][sigstore-result]. A protected caller must supply the
exact executable and trust-root JSONL bytes, their independently expected
SHA-256 digests, and a private scratch directory. The adapter checks the
version, stages the witness and bundle byte-for-byte with those inputs, and
uses fixed offline arguments and an isolated configuration environment.
It doesn't use GitHub credentials, an inherited host, TUF downloads, or a
bundle lookup. A deployment still needs a separate protected execution
identity, candidate-inaccessible storage and network isolation. Directory
permissions alone don't protect against a process running as the same user.
The authority that supplies the trust-root pin must also manage rotation
and revocation; an offline verifier cannot discover those updates.

The fixed flags select github.com, the source repository/ref/commit, exact
signer workflow and digest, the GitHub OIDC issuer, SHA-256 artifact digest,
and SLSA v1. The CLI handles signature, trust and subject verification.
From its direct `--format=json` output the adapter requires one verified
result, a structurally matching echo of the one staged v0.3 DSSE bundle,
and one signed witness subject with the exact SHA-256. JSONL lists of
bundles, older layouts, and ambiguous or unbounded results are refused.
The echo is only an association check; raw bundle custody is a separate
digest over the supplied bytes.

The verified certificate must also match the independent source repository
ID, initiating workflow URI and digest (`buildConfigURI/buildConfigDigest`),
signer SAN, signer URI and digest, and exact run-attempt URI. The numeric ID
comes from the signed certificate string, not the repository name.
Only verified log or timestamp-authority timestamps are used; all must be
within the expected window, and the earliest bounds the witness. Missing
certificate extensions, including the optional run invocation URI, are
refusals. No predicate value supplies a certificate field, clock, or job ID.

## Witnessed execution facts

The decoder belongs to the protected observer, not the candidate. It maps
independently observed terminal facts, actual input and revision digests, and
start/end times to the reconciliation core. Missing facts stay absent. Don't
derive them from expected inputs, artifact mtimes, job-level timing, or
candidate summary fields. An attestation time limits the observations it can
cover; it is not a test timestamp. Retain the first witnessed required
failure with its identity and terminal facts even if report artifacts are lost.

Artifacts are supplied as bytes from the same retained evidence root. The
consumer checks the witnessed name and digest, then requires the independent
semantic validator for that unit. A verified artifact digest is not a runtime
observation. The v2 bridge covers only wrapper obligations; nested family IDs,
approved Go rosters, native reports and cgo group/leaf evidence need the
separate v3 consumer. A cgo leaf with no observed exit must not inherit the
group's exit.

Tests use a stub CLI and synthetic verified-result JSON to exercise flags,
staging, parser bounds and refusals. They do not verify a GitHub bundle,
establish protected custody, exercise shadow parity, or grant permission
to publish status.

[gh]: https://cli.github.com/manual/gh_attestation_verify
[gh-release]: https://github.com/cli/cli/blob/v2.102.1/pkg/cmd/attestation/verify/verify.go
[sigstore-result]: https://github.com/sigstore/sigstore-go/blob/v1.3.0/pkg/verify/signed_entity.go
[fulcio]: https://github.com/sigstore/fulcio/blob/main/docs/oid-info.md
[jobs]: https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt
