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
   and the matching Sigstore bundle. Use
   [GitHub CLI attestation verification][gh] with an independently pinned
   binary and Sigstore trust root, the repository, exact signer certificate
   identity and signer commit, source ref and commit, and SLSA v1 predicate.
   For a local bundle use the documented `--bundle` and
   `--custom-trusted-root` inputs. Don't read verification output from the
   candidate or look up a certificate, signer, or root named by the witness.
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

The `githubWitnessVerifier` interface returns the verified certificate and
this separate custody link. The validator compares them with the independent
policy and then decodes those exact witness bytes into `providerWitness`. It
doesn't parse a caller-supplied attestation verdict, run commands, or handle
credentials. An unavailable verifier, unsigned witness, loose job association,
stale attempt, or mismatching pin yields incomplete.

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

The current tests simulate the trusted verifier's return values. They
demonstrate comparison and refusal behavior, not a verified GitHub bundle,
protected custody, real shadow parity, or permission to publish status.

[gh]: https://cli.github.com/manual/gh_attestation_verify
[fulcio]: https://github.com/sigstore/fulcio/blob/main/docs/oid-info.md
[jobs]: https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt
