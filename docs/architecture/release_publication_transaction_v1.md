# Tetra v1 Release Publication Transaction

Status: `DECIDED`

Decision ID: `TD-013-P`

Contract ID: `tetra.release-publication-transaction.v1`

Decision date: 2026-07-14

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This is a child decision of TD-010, TD-011 and TD-013. It freezes the technical
publication transaction. It does not authorize an RC or final publication,
grant credentials, supply a private signing key, provide legal advice or create
a legal or human signature.

## 1. Problem and observed state

The repository's current package workflow builds and publishes in one
privileged path, starts on a version-shaped tag, permits replacement and does
not bind one immutable authorization to every destination. The repository was
private at the audit snapshot, so ordinary public Sigstore signing is itself an
identity-disclosure event. Existing checksum, release and package reports are
historical inputs, not publication grants.

The previous architecture also left three causal cycles:

1. a pre-A7 intent attempted to name a future Sigstore bundle;
2. certificate identity depended on a tag that could not exist before signing;
3. a release root was described as the signed grant even though it did not bind
   the platform A7 event, legal-evidence disposition or destination order.

This decision removes all three cycles. `PublicationIntentV1` contains no
future signature material. The tag object is computed locally and signed as a
subject before its ref exists. The cryptographic grant is the canonical
`PublicationAuthorizationV1` in-toto Statement.

Audit snapshot:

- repository: `BoSuY0/Tetra_Language`;
- repository ID: `1128440217`;
- owner ID: `129595369`;
- default branch: `main`;
- HEAD: `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`;
- state at audit: private repository and preserved user-owned dirty overlay;
- selected v1 names: `v1.0.0-rc.N` and `v1.0.0`;
- final tap: `BoSuY0/homebrew-tetra`;
- OCI repository: `ghcr.io/bosuy0/tetra-language`.

## 2. Hard constraints

1. Technical proof and package production occur without publication credentials
   or public signing.
2. There is exactly one platform A7 pause for an RC attempt and exactly one for
   a final attempt. No later step may introduce another approval pause.
3. `A7-RC` and `A7-FINAL` are external go/no-go events. All schema, signing,
   trust-root, visibility, destination and failure decisions are frozen here.
4. The protected publisher consumes sealed bytes and never builds, normalizes,
   patches, creates a candidate/package/evidence archive or repackages them.
   The separate publication-archive job stores only already frozen receipt
   bytes through the section 9.1 primitive.
5. A `NO_GO` performs zero signing, visibility, tag, release, package, tap or
   public-attestation mutation. An append-only no-go receipt is allowed.
6. A `GO` authorizes only one exact intent, root, attempt and ordered destination
   set. Authorization is neither transferable nor wildcarded.
7. Every external mutation is create-only or an explicitly frozen monotonic
   state transition. Deletion, force, clobber and visibility rollback are
   forbidden.
8. Partial publication is evidence. It is retained and may be resumed only with
   the identical intent and sealed subject bytes.
9. No secret, credential URL, OIDC token, legal document or private key is
   stored in a canonical receipt or command line.
10. All encodings, bounds, clocks, digests, failure outcomes and invalidation
    rules are machine-checkable.
11. A reusable workflow may only reduce the caller job's permission map. A
    called job that requests a permission absent from, or stronger than, the
    caller ceiling fails before environment entry.
12. Evidence archival, publication-receipt archival, GitHub platform API,
    main-repository mutation, tap mutation and Sigstore signing use distinct
    workload identities. Tokens are minted just in time, are never forwarded
    to another authority, and are removed before the next identity is acquired.
13. `A7` observation is tri-state. Only an authenticated, unambiguous `GO`
    event releases publication authority. Explicit rejection is `NO_GO`; every
    missing, cancelled, timed-out, conflicting or unverifiable observation is
    `UNDECIDED`. Neither non-GO outcome permits a public side effect.
14. The only terminal success is the graph outcome `publication_complete`
    issued by the V1-145 anonymous verifier. `GO`, a successful publisher job
    and a complete mutation receipt chain are necessary inputs, never success.

## 3. Affected modules and compatibility boundary

This decision governs:

- `.github/workflows/release-prove.yml`;
- `.github/workflows/release-publish.yml`;
- `.github/workflows/release-publisher.yml`;
- protected environments `release-rc` and `release-final`;
- the six disjoint credential/identity profiles defined in section 6.1;
- release-root, intent, A7, authorization and receipt schemas;
- Git tag creation, repository visibility and release settings;
- GitHub Release assets and attestations;
- `ghcr.io/bosuy0/tetra-language`;
- `BoSuY0/homebrew-tetra`;
- Sigstore TUF, Fulcio, Rekor and signing-configuration inputs;
- Go binary, archive, installer and OCI producers.

The compatibility boundary begins at canonical `FINAL_UNSIGNED` bytes and ends
at a V1-145 passing `RemoteVerificationReceiptV1` plus its valid
`ReleasePublicProjectionV1`. Existing v0.x tags, packages,
checksums, workflows and reports remain readable historical material with
`promotable:false`; they cannot be wrapped, restamped or imported into this
transaction.

## 4. Alternatives and weighted decision matrix

Weights follow the project adjudication order: memory/correctness 20, security
20, complete v1 semantics 10, single ownership 10, bounded failure 10, migration
10, machine proof 10, performance 3, maintainability 5 and cost 2.

| Alternative | Weighted total |
| --- | ---: |
| Tag-triggered monolithic publisher | 43 |
| Long-lived key and manually ordered steps | 62 |
| Sign release root, then infer destinations | 74 |
| Signed authorization plus receipt chain | **96** |

Selected design: signed authorization plus an append-only destination receipt
chain. The other alternatives are `REJECTED`.

## 5. Exact invariants, canonical encoding and scalar rules

All `V1` objects in this contract use UTF-8 RFC 8785 JSON with no BOM and no
trailing line feed. JSON numbers are integers. Timestamps are UTC RFC 3339 with
whole seconds and a terminal `Z`. SHA-256 fields are 64 lower-case hexadecimal
characters without a prefix unless the field explicitly names an OCI digest.
SHA-1 is allowed only for the Git object ID in this repository's SHA-1 object
format. Byte sizes are unsigned decimal integers.

Every object has `schema` and `schema_digest`. `schema` is the exact contract ID
listed below. `schema_digest` is the SHA-256 of its canonical JSON Schema. The
schema is closed: undeclared fields, duplicate keys, non-NFC strings, floats,
negative sizes, null outside an explicitly nullable field and non-canonical
bytes fail.

IDs are deterministic:

- `transaction_key` is
  `BoSuY0/Tetra_Language|<channel>|<version>|<release_root_sha256>`;
- `attempt_id` is `github:<run_id>:<run_attempt>`;
- `intent_id` is `intent:<sha256>` over the canonical intent core before the
  `intent_id` field is inserted;
- `authorization_id` is `authorization:<sha256>` over
  `transaction_key || NUL || intent_sha256 || NUL || a7_record_sha256`;
- receipt IDs are `<attempt_id>:<schema-short-name>:<sequence>`.

The intent core is the complete object except `intent_id`. The ID is computed,
inserted and then the final `intent_sha256` is computed over the whole object.
No object contains its own digest.

## 6. PublicationIntentV1

Schema: `tetra.publication-intent.v1`.

All fields below are required and appear exactly once:

```text
PublicationIntentV1 {
  schema, schema_digest, intent_id, created_at, expires_at,
  channel, transaction_key, candidate, source, release_root, repository,
  ordered_destinations, ordered_destinations_sha256, visibility_plan,
  tag_object, policy_pins, publisher, expected_identity,
  required_preconditions, resume, failure_policy, nonclaims
}
```

Closed nested shapes:

```text
candidate {
  version, semver_major, semver_minor, semver_patch,
  prerelease_kind, prerelease_counter
}
source {
  commit_sha, tree_sha, committer_epoch, clean_tree_sha256,
  source_archive_sha256, source_archive_size
}
release_root {
  schema, sha256, size, subject_set_sha256
}
repository {
  full_name, repository_id, owner_id, default_branch,
  expected_prepublication_visibility
}
destination {
  sequence, destination_id, kind, locator_template,
  subject_selector, create_policy, required
}
visibility_plan {
  mode, initial_visibility, terminal_visibility,
  repository_id, owner_id, full_name,
  require_classic_default_branch_protection,
  sealed_public_push_ruleset_sha256,
  require_immutable_releases, prohibit_private_reversion
}
tag_object {
  version, ref, source_commit_sha, committer_epoch,
  raw_size, raw_sha256, object_format, object_id
}
publisher {
  dispatcher_path, dispatcher_ref, dispatcher_sha,
  reusable_workflow_path, reusable_workflow_ref,
  reusable_workflow_sha, environment_name, concurrency_group,
  caller_permission_ceiling, callee_permission_request,
  credential_profile_set_sha256, execution_profile_set_sha256
}
expected_identity {
  issuer, certificate_identity, repository, repository_id,
  repository_owner_id, workflow, ref, trigger, environment,
  dispatcher_sha, job_workflow_ref, job_workflow_sha
}
resume {
  policy, require_identical_intent, require_identical_root,
  require_identical_subjects, require_fresh_a7,
  require_fresh_authorization, prohibit_cleanup
}
failure_policy {
  terminal_on_no_go, burn_public_rc_before_first_mutation,
  retain_partial_publication, prohibit_delete, prohibit_replace
}
```

`channel` is `rc` or `final`. For final, `prerelease_kind` and
`prerelease_counter` are the empty string and zero. For RC they are `rc` and a
positive, non-reused, non-leading-zero integer.

`created_at` is the intent write time. `expires_at` is exactly 24 hours later.
An expired intent is never extended or rewritten; a new intent gets a new
transaction identity and new preflight evidence.

`ordered_destinations` contains only plans and selectors. It never contains a
future certificate, Rekor entry, signature, bundle or receipt digest. The array
is ordered by consecutive `sequence` values starting at zero. Its digest is the
SHA-256 of the canonical array bytes.

`required_preconditions` is a sorted array of closed rows:

```text
{precondition_id, producer, evidence_sha256, maximum_age_seconds,
 required_outcome, invalidation_inputs_sha256}
```

The final element of `nonclaims` states that the intent is not a publication
grant. `PublicationIntentV1` is produced without credentials and without an
external write other than the already authorized evidence archive.

### 6.1 Permission ceiling, identities and execution profiles

The `workflow_call` edge is fail-closed. The caller job in
`release-publish.yml` declares this complete permission ceiling; omitted
permissions are `none`:

```text
actions:read
attestations:write
contents:read
deployments:read
id-token:write
packages:write
checks:none
issues:none
models:none
pages:none
pull-requests:none
security-events:none
statuses:none
```

The called `release-publisher.yml` declares a set-equal or strictly weaker map.
Its policy validator compares both parsed YAML maps and rejects an implicit
default, organization-level elevation, `secrets:inherit`, a write permission
not named above, or any callee request stronger than the caller. Main repository
and tap writes are deliberately absent: installation tokens for those domains
are independent capabilities, never `GITHUB_TOKEN` authority.

The six credential profiles are exhaustive:

1. `aws-evidence-archive-v1` uses AWS STS OIDC audience
   `sts.amazonaws.com`. It has conditional Put/Get/Head on the two evidence
   prefixes and no publication-prefix or GitHub/Sigstore operation.
2. `aws-publication-archive-v1` uses the same audience but different roles. It
   has conditional Put/Get/Head on the two publication-receipt prefixes and no
   evidence-production or GitHub/Sigstore operation.
3. `github-job-v1` is the job-scoped `GITHUB_TOKEN`. It has GHCR push/read and
   supplemental-attestation create/read, but no repository settings, refs,
   Releases, tap or signing operation.
4. `main-repository-app-v1` is one GitHub App installation token for repository
   ID `1128440217`. It has visibility/ruleset, tag-ref and Release create/read,
   but no package, attestation, tap or signing operation.
5. `homebrew-tap-app-v1` is a different GitHub App installation token for
   `BoSuY0/homebrew-tetra`. It has Git-object create/read and one exact-parent
   branch update, but no main-repository, package, attestation or signing access.
6. `sigstore-publication-v1` is Actions OIDC audience `sigstore`. It has Fulcio
   signing for the two declared payload classes and no AWS, GitHub API, GHCR or
   tap mutation.

The evidence archive identity is used only by the separate pre-A7 archive job.
The publication archive identity is first minted after `GO`. The two AWS
profiles use distinct role ARNs in each archive account. Role ARNs, App IDs,
installation IDs and bucket ARNs are protected external inputs; their canonical
digests are required intent fields and are not implementation choices.

Every credential-consuming command runs in an empty-environment subprocess
whose allowlist names exactly one profile. The credential is supplied on an
inherited descriptor or provider SDK channel, never argv, disk or a canonical
receipt. The subprocess and descendants are joined, its environment is erased,
and a credential-leak scan passes before another profile is minted. Concurrent
possession of two profiles is forbidden.

`ExecutionProfileV1` is a closed RFC 8785 object with exactly:

```text
{schema, profile_id, workflow_sha256, job_id, runner_image_digest,
 argv_allowlist_sha256, environment_name_allowlist_sha256,
 egress_policy_sha256, permission_map, credential_profile_id,
 timeout_seconds, process_limit, file_descriptor_limit}
```

`execution_profile_sha256` is SHA-256 of those canonical bytes. The intent
contains exactly one profile for each enabled authorization subject and a
canonical disabled profile for an RC tap. Workflow, image, permission, argv,
environment or egress drift changes the hash and invalidates the intent.

## 7. The single A7 platform gate and tri-state observation

The protected environment is the only external human go/no-go mechanism. Its
technical configuration is frozen:

- RC environment: `release-rc`;
- final environment: `release-final`;
- required reviewer user ID: `129595369`;
- required reviewers: exactly one platform rule;
- prevent self review: `false`;
- administrator bypass: disabled;
- branch/ref: `refs/heads/main` at the intent's exact dispatcher SHA.

This platform event is evidence of a gate result. It is not a cryptographic or
legal signature and no human name is synthesized from the numeric ID.

The publication-credential-free `observe-a7` job is the sole classifier. Its
callee map narrows `github-job-v1` to `actions:read`, `contents:read` and
`deployments:read`; every write and `id-token` permission is `none`. It receives
the sealed deployment ID and reads the platform deployment, environment, review
events, workflow run and job records into immutable API response snapshots. It
emits one closed `A7ObservationV1`:

```text
A7ObservationV1 {
  schema, schema_digest, attempt_id, channel, transaction_key,
  intent_sha256, deployment_id, environment_id,
  environment_config_sha256, protection_rules_sha256,
  observed_at, observation_deadline, decision,
  deployment_snapshot_sha256, review_event_set_sha256,
  run_snapshot_sha256, job_snapshot_sha256, failure_code
}
```

The decision function is exhaustive and ordered:

1. `GO` requires exactly one unambiguous approval event by numeric user ID
   `129595369`, the expected deployment/environment/run/job tuple, unchanged
   protection digests, and platform release of that exact protected job.
2. `NO_GO` requires one explicit rejection event for that tuple, no approval
   event and no released protected job.
3. `UNDECIDED` is every other state, including a missing event, pending gate at
   the 24-hour intent deadline, cancellation, timeout, API truncation, duplicate
   or conflicting events, changed protection, identity mismatch or an approval
   event without release of the exact job.

Classification never infers `GO` from a successful workflow conclusion and
never infers `NO_GO` from cancellation or timeout. After the read-only token is
discarded and the observer process joins, the separate evidence-archive job
archives the snapshots and record with `aws-evidence-archive-v1`. No process
holds both identities. `NO_GO` and `UNDECIDED` are terminal zero-mutation
outcomes for the attempt.

Schema: `tetra.a7-record.v1`. This schema records only a released `GO` gate.

```text
A7RecordV1 {
  schema, schema_digest, attempt_id, decision, channel, transaction_key,
  intent_sha256, release_root_sha256, repository_full_name, repository_id,
  repository_owner_id, environment_name, environment_id,
  environment_config_sha256, protection_rules_sha256,
  run_id, run_attempt, job_id, deployment_id,
  a7_observation_sha256,
  dispatcher_ref, dispatcher_sha,
  reusable_workflow_ref, reusable_workflow_sha,
  gate_released_at, signing_must_begin_by,
  platform_approval, legal_evidence,
  post_gate_preflight_sha256, prior_attempt_receipt_sha256
}
platform_approval {
  kind, reviewer_user_id, review_event_id, review_event_sha256
}
legal_evidence {
  mode, policy_sha256, token_sha256
}
```

`decision` is exactly `GO`. `platform_approval.kind` is exactly
`single-required-reviewer-platform-gate`; `reviewer_user_id` is `129595369`.

`gate_released_at`, `signing_must_begin_by`, all platform event IDs,
the post-gate preflight digest and legal-evidence disposition are nonempty.
`signing_must_begin_by` is exactly five minutes after `gate_released_at`.
The post-gate destination preflight must have completed no more than ten minutes
before signing begins.

`legal_evidence.mode` is `none` or `external_token`. `none` is legal only when
the sealed technical license policy says no external token is required;
`token_sha256` then hashes canonical bytes `{"mode":"none"}`. An
`external_token` stores only the digest of externally supplied evidence. The
publisher neither creates nor interprets a legal signature.

`NO_GO` uses the separate closed schema `tetra.a7-no-go-record.v1`:

```text
A7NoGoRecordV1 {
  schema, schema_digest, attempt_id, decision, channel, transaction_key,
  intent_sha256, release_root_sha256, repository_full_name, repository_id,
  repository_owner_id, environment_name, environment_id,
  environment_config_sha256, protection_rules_sha256,
  run_id, run_attempt, job_id, deployment_id,
  a7_observation_sha256,
  dispatcher_ref, dispatcher_sha,
  reusable_workflow_ref, reusable_workflow_sha,
  gate_decided_at, platform_event_sha256, prior_attempt_receipt_sha256,
  zero_mutation_attestation_sha256
}
```

Its `decision` is exactly `NO_GO`. It contains no approval identity, signing
deadline, post-gate preflight, OIDC or legal-token field. The no-go record is
written create-only to the evidence archive, and its zero-mutation attestation
binds a credential-free audit of signing, visibility, tag, release, package,
tap and attestation calls. No OIDC request or publication mutation may follow
it.

`UNDECIDED` uses the separate closed schema
`tetra.a7-undecided-record.v1`:

```text
A7UndecidedRecordV1 {
  schema, schema_digest, attempt_id, decision, channel, transaction_key,
  intent_sha256, release_root_sha256, deployment_id, environment_id,
  observer_sha256, observation_sha256, observed_at,
  observation_deadline, failure_code, zero_mutation_attestation_sha256
}
```

Its `decision` is exactly `UNDECIDED`; `failure_code` is one of
`A7_PENDING_EXPIRED`, `A7_CANCELLED`, `A7_PLATFORM_INCOMPLETE`,
`A7_EVENT_CONFLICT`, `A7_POLICY_DRIFT` or `A7_IDENTITY_MISMATCH`. It contains no
approval, reviewer, legal-token, signing, OIDC or destination field. A later
publication attempt requires a fresh intent and a new A7 observation; no
undecided record can be converted or amended.

## 8. PublicationAuthorizationV1

Schema: in-toto Statement v1 with predicate schema
`tetra.publication-authorization-predicate.v1`.

The fixed subject order is:

1. `release-root.json` with SHA-256;
2. `publication-intent.json` with SHA-256;
3. `git-tag-object/<version>` with SHA-1 and SHA-256;
4. `oci-manifest/<version>` with the sealed OCI manifest SHA-256.

The exact shape is:

```json
{
  "_type": "https://in-toto.io/Statement/v1",
  "subject": [
    {"name": "release-root.json", "digest": {"sha256": "<64hex>"}},
    {"name": "publication-intent.json", "digest": {"sha256": "<64hex>"}},
    {
      "name": "git-tag-object/<version>",
      "digest": {"sha1": "<40hex>", "sha256": "<64hex>"}
    },
    {"name": "oci-manifest/<version>", "digest": {"sha256": "<64hex>"}}
  ],
  "predicateType":
    "https://tetra-lang.org/attestations/publication-authorization/v1",
  "predicate": {
    "schema": "tetra.publication-authorization-predicate.v1",
    "schema_digest": "<64hex>",
    "authorization_id": "authorization:<64hex>",
    "attempt_id": "github:<run-id>:<attempt>",
    "issued_at": "<UTC-seconds>",
    "first_destination_mutation_deadline": "<UTC-seconds>",
    "transaction_key": "<transaction-key>",
    "intent_sha256": "<64hex>",
    "release_root_sha256": "<64hex>",
    "a7_record_sha256": "<64hex>",
    "post_gate_preflight_sha256": "<64hex>",
    "legal_evidence_sha256": "<64hex>",
    "candidate": "<candidate-object>",
    "repository": "<repository-object>",
    "tag_object": "<tag-object>",
    "oci_manifest": "<oci-manifest-object>",
    "ordered_destinations": "<destination-array>",
    "ordered_destinations_sha256": "<64hex>",
    "authorization_subjects": "<authorization-subject-array>",
    "execution_profile_set_sha256": "<64hex>",
    "visibility_grant": "<visibility-plan-object>",
    "publisher": "<publisher-object>",
    "expected_identity": "<expected-identity-object>",
    "policy_pins": "<policy-pin-object>",
    "resume": "<resume-object>",
    "failure_policy": "<failure-policy-object>",
    "nonclaims": "<sorted-string-array>"
  }
}
```

Quoted placeholders above denote the closed nested JSON values defined by the
intent schema, not JSON strings in the emitted object. The implementation
schema enforces their object or array types.

The predicate has exactly four ordered `authorization_subjects` rows in this
order: `github_release`, `ghcr_oci`, `homebrew_tap`, `sigstore_bundle`. Each row
has the closed shape:

```text
{subject_id, authorization_mode, operation_set, resource_selector,
 input_selector_sha256, execution_profile_sha256,
 credential_profile_id, first_public_role}
```

`authorization_mode` is `required` except that `homebrew_tap` is `forbidden`
for RC and `required` for final. A forbidden row is still present and binds the
canonical disabled execution profile. `operation_set` is one sorted array below;
no other operation is legal:

1. `github_release` uses `main-repository-app-v1`. Its operations are
   `immutable_releases_enable`, `release_asset_create_if_absent`,
   `release_draft_create`, `release_publish_once`,
   `repository_private_to_public`, `ruleset_create_exact` and
   `tag_create_if_absent`. `first_public_role` is `state_transition` for the
   first RC and `none` otherwise.
2. `ghcr_oci` uses `github-job-v1`. Its operations are
   `manifest_push_if_absent`, `manifest_readback`,
   `semantic_tag_create_if_absent` and
   `supplemental_attestation_create_if_absent`. Its first-public role is `none`.
3. `homebrew_tap` uses `homebrew-tap-app-v1`. For final its operations are
   `blob_tree_commit_create`, `branch_exact_parent_fast_forward` and
   `formula_readback`; for RC the array is empty. Its first-public role is
   `none`.
4. `sigstore_bundle` uses `sigstore-publication-v1`. Its operations are
   `authorization_sign`, `fulcio_chain_verify`, `oci_manifest_sign` and
   `rekor_inclusion_verify`. Its first-public role is `identity_disclosure`.

`resource_selector` binds numeric repository/owner IDs or the exact registry/tap
repository. `input_selector_sha256` binds the exact release asset set, OCI
manifest, formula bytes, or signing policy and payload class without naming a
future signature, certificate, Rekor entry or bundle. This avoids a signing
self-reference. `execution_profile_sha256` is computed as section 6.1; a
missing, duplicate, reordered, disabled-when-required or profile-mismatched row
rejects before signing.

`ghcr_oci` grants package object/tag creation only. It does not grant or prove
the first public identity disclosure, repository visibility change, tag/ref or
GitHub Release mutation. The `sigstore_bundle` Rekor receipt is the first
intentional public disclosure; the following `github_release` visibility
receipt proves the one-way private-to-public state change. GHCR mutation cannot
start until both receipts are frozen and read back.

`issued_at` is not earlier than the post-gate preflight and not later than
`signing_must_begin_by`. `first_destination_mutation_deadline` is exactly 15
minutes after `issued_at`. Missing that deadline invalidates the authorization
for a first mutation. It is never edited or extended.

The authorization is the object signed with keyless Sigstore. The release root
alone is never accepted as a publication grant. The exact signing argv is:

```text
cosign sign-blob --yes --bundle <bundle> --trusted-root <trusted-root> \
  --signing-config <signing-config> <canonical-authorization.json>
```

The command receives no long-lived key. Wildcard certificate identity, regular
expression identity and every `--insecure-ignore-*` option are forbidden.
Signing starts only from the protected job after `A7RecordV1` and fresh
preflight validate.

Expected identity is exact:

- issuer: `https://token.actions.githubusercontent.com`;
- certificate identity:
  `https://github.com/BoSuY0/Tetra_Language/.github/workflows/release-publish.yml@refs/heads/main`;
- repository: `BoSuY0/Tetra_Language`;
- repository ID: `1128440217`;
- owner ID: `129595369`;
- trigger: `workflow_dispatch`;
- ref: `refs/heads/main`;
- environment: `release-rc` or `release-final`;
- dispatcher and reusable-workflow paths and full SHAs: exact intent values.

Verification requires Fulcio chain, SCT, Rekor body binding, inclusion promise,
inclusion proof, checkpoint, integrated time and offline verification against
the candidate-pinned trusted root. A valid unrelated Rekor entry is rejected.

## 9. PublicSignedReceiptV1

Schema: `tetra.public-signed-receipt.v1`.

```text
PublicSignedReceiptV1 {
  schema, schema_digest, receipt_id, transaction_key,
  intent_sha256, release_root_sha256, a7_record_sha256,
  authorization_sha256, authorization_size,
  authorization_subject_set_sha256, execution_profile_set_sha256,
  bundle_sha256, bundle_size, bundle_media_type,
  certificate, transparency, tsa, tuf_snapshot,
  verification, nonclaims
}
certificate {
  sha256, size, serial_number, subject, issuer, san_uri,
  not_before, not_after, sct_sha256,
  repository_id, repository_owner_id,
  workflow_ref, job_workflow_ref, source_repository_digest
}
transparency {
  log_id, log_index, integrated_time,
  canonicalized_body_sha256, signed_entry_timestamp_sha256,
  inclusion_proof_sha256, checkpoint_sha256
}
tsa {
  mode, token_sha256, token_size, authority
}
tuf_snapshot {
  bootstrap_root_sha256, terminal_root_version,
  terminal_root_sha256, timestamp_version, timestamp_sha256,
  snapshot_version, snapshot_sha256, targets_version, targets_sha256,
  trusted_root_sha256, signing_config_sha256
}
verification {
  online_verdict, offline_verdict, identity_verdict,
  subject_verdict, rekor_body_verdict,
  verifier_sha256, policy_sha256, verified_at
}
```

`tsa.mode` is `none` or `rfc3161`; for `none`, other TSA values are empty or
zero as required by the closed schema. The receipt locates and proves the signed
authorization; it is not itself a substitute authorization and it does not
enter the authorization's subject set.

`PublicSignedReceiptV1` contains no archive locator, version ID, readback,
archive receipt or digest of a future sidecar. Embedding its own WORM receipts
would make its digest depend on objects whose keys depend on that digest. The
closed schema rejects `worm_receipts`, `archive_receipts`, `sidecar_sha256` and
every undeclared equivalent.

After the receipt bytes and digest are frozen, the publication-archive job
writes those exact bytes independently to both publication archive accounts and
read-verifies them. It then emits the separate closed sidecar
`PublicReceiptArchiveBindingV1`:

```text
PublicReceiptArchiveBindingV1 {
  schema, schema_digest, binding_id, transaction_key, attempt_id,
  public_signed_receipt_sha256, public_signed_receipt_size,
  authorization_sha256, bundle_sha256,
  archive_profile_sha256, archive_objects, archive_object_set_sha256,
  created_at, verifier_sha256, verdict, nonclaims
}
archive_object {
  archive_id, account_id_hash, bucket_arn_hash, region, object_key,
  version_id, etag, checksum_sha256, content_length,
  object_lock_mode, retain_until, head_response_sha256,
  get_readback_sha256, readback_completed_at
}
```

`archive_objects` contains exactly two rows sorted by `archive_id`, with
different account and region hashes, the same receipt digest/size and compliance
retention. `archive_object_set_sha256` hashes the canonical array. The sidecar
is sealed as an input of the next evidence envelope and destination receipt; it
does not claim its own archive location. Any later archive durability receipt
binds the sidecar from outside, preserving an acyclic evidence graph.

The Sigstore bundle is at most 4 MiB. The authorization and every receipt are at
most 1 MiB. Oversize output fails before a destination mutation.

### 9.1 Publication archive write primitive

Every publication archive object is at most 4,294,967,296 bytes. Each account
receives one S3 `PutObject` request with an explicit content length,
`If-None-Match: *`, SHA-256 checksum, `ObjectLockMode=COMPLIANCE` and the sealed
retain-until value. Multipart upload, `CreateMultipartUpload`, copy-as-upload,
overwrite, delete, governance bypass and an SDK retry that can send a second
logical create are forbidden. A timeout is resolved only by `HeadObject` and
full `GetObject`: exact bytes become `created`; absent becomes a retained failed
attempt; different bytes become a collision. The publisher never retries a
blind PUT.

## 10. Remote publication receipts

Each external step emits a create-only
`RemotePublishStepReceiptV1`, schema
`tetra.remote-publish-step-receipt.v1`:

```text
RemotePublishStepReceiptV1 {
  schema, schema_digest, receipt_id, attempt_id, transaction_key,
  intent_sha256, release_root_sha256, authorization_sha256,
  previous_receipt_sha256, sequence, destination_id, kind, locator,
  planned_sha256, planned_size, planned_object_id, prestate,
  started_at, completed_at, status, observed_remote,
  api_version, response_sha256, failure_code, completed_set_sha256
}
```

`status` is `created`, `resumed_same` or `failed`. `prestate` and
`observed_remote` use the closed shape:

```text
{
  existence, object_id, sha256, size, visibility,
  immutable, version_or_etag, observed_at
}
```

`previous_receipt_sha256` forms one linear chain; sequence zero uses 64 zeroes.
`completed_set_sha256` hashes the canonical sorted set of destination IDs whose
bytes are remotely verified after this step. A `resumed_same` step requires
identity of locator, object ID, digest, size, immutability and prior receipt.

The aggregate is `tetra.remote-publish-aggregate.v1`:

```text
RemotePublishAggregateV1 {
  schema, schema_digest, transaction_key, attempt_id,
  intent_sha256, release_root_sha256, authorization_sha256,
  ordered_step_receipts, completed_destinations,
  remaining_destinations, state, terminal_receipt_sha256,
  failure_codes, nonclaims
}
```

`state` is `partial` or `mutation_complete`. Receipt paths are ordered by
sequence; completed and remaining destination IDs are sorted. A
`mutation_complete` aggregate is still not a publication verdict. A partial
aggregate is never a pass and is never deleted.

## 11. RemoteVerificationReceiptV1

Schema: `tetra.remote-verification-receipt.v1`.

It is produced from a fresh anonymous consumer with no publisher token:

```text
RemoteVerificationReceiptV1 {
  schema, schema_digest, verification_id, created_at,
  consumer_profile, transaction_key,
  intent_sha256, release_root_sha256, authorization_sha256,
  public_signed_receipt_sha256, remote_publish_aggregate_sha256,
  public_receipt_archive_binding_sha256,
  repository, visibility, tag, release,
  downloads, signature_verifications, install_verifications,
  oci_verification, formula_verification,
  exact_subjects, exact_subjects_sha256,
  verdict, failure_codes, nonclaims
}
consumer_profile {
  image_digest, os_release_sha256, architecture,
  network_profile, tool_lock_sha256, started_clean
}
visibility {
  anonymous_repository_read, repository_id, owner_id, full_name,
  default_branch, source_sha, classic_protection_sha256,
  public_push_ruleset_sha256, immutable_releases_enabled
}
tag {
  ref, object_id, raw_sha256, peeled_commit_sha, create_only
}
release {
  release_id, tag, draft, prerelease, immutable,
  make_latest, asset_set_sha256
}
verification_row {
  kind, locator, expected_sha256, expected_size,
  observed_sha256, observed_size, verdict
}
```

`downloads`, `signature_verifications`, `install_verifications` and
`exact_subjects` are sorted arrays of closed `verification_row` values.
`oci_verification` additionally binds index, manifest, config, layer and
signature digests. `formula_verification` is a canonical `none` object for RC;
for final it binds `BoSuY0/homebrew-tetra`, `Formula/tetra.rb`, the formula
commit and exact archive digest.

`verdict` is `PASS` only when the authorization, signature, transparency proof,
tag, every downloaded byte, installer journey, OCI digest, release state,
visibility state and, for final, formula all match. Missing public propagation
is `PARTIAL`, never success or permission to repair remotely.

V1-145 is the sole full terminal verifier. It runs from a new anonymous network
namespace with no publisher, App, AWS or registry-write credential; downloads
all public subjects again; recomputes the complete receipt DAG; performs online
and offline Sigstore verification; exercises the installer; and emits the only
`RemoteVerificationReceiptV1`. No publisher, aggregate builder, GitHub job
conclusion, A7 observer or V1-146 consumer may emit, copy or upgrade its verdict.

On `PASS`, V1-145 also emits the closed public-only
`ReleasePublicProjectionV1`:

```text
ReleasePublicProjectionV1 {
  schema, schema_digest, projection_id, generated_at,
  channel, version, source_commit_sha,
  release_root_sha256, intent_sha256, authorization_sha256,
  public_signed_receipt_sha256,
  public_receipt_archive_binding_sha256,
  remote_publish_aggregate_sha256,
  remote_verification_receipt_sha256,
  repository_public_locator, tag_object_id, release_locator,
  release_asset_set_sha256, ghcr_manifest_digest,
  ghcr_semantic_tag, homebrew_tap_state,
  sigstore_bundle_sha256, trusted_root_sha256,
  authorization_subject_set_sha256,
  execution_profile_set_sha256, publication_graph_root_sha256,
  publication_outcome, nonclaims
}
```

`homebrew_tap_state` is canonical `not_applicable` for RC or the exact tap
repository, parent commit, created commit and formula digest for final.
`publication_outcome` is exactly `publication_complete`. The projection omits
reviewer identity, platform event bodies, account/bucket identifiers, token or
role identifiers, legal-evidence locators, private preflight responses and
secret-bearing logs. Its validator rejects fields outside this allowlist.

V1-146 is an offline receipt consumer, not a publication verifier. It consumes
the frozen projection, terminal receipt, authorization, bundles, trusted root,
sidecar and receipt graph with network disabled; recomputes canonical digests
and signature policy; and emits `OfflineHandoffReceiptV1` with verdict
`CONSISTENT` or `INCONSISTENT`. It cannot emit `PASS`,
`publication_complete`, mutate a remote destination or convert a partial graph.

The release-state graph exposes three distinct facts:

```text
a7_outcome = GO | NO_GO | UNDECIDED
publication_mutation_state = zero_mutation | partial | mutation_complete
publication_outcome = absent | publication_complete
```

Only a V1-145 `PASS` sets `publication_outcome=publication_complete`. In
particular, `a7_outcome=GO` never implies publication or release completion.

## 12. Private-to-public visibility transaction

The first public RC uses this irreversible order:

1. verify the repository is private and its identity is exactly the intent;
2. sign and verify `PublicationAuthorizationV1` while private;
3. write and independently read back the frozen `PublicSignedReceiptV1` in both
   publication archives and seal `PublicReceiptArchiveBindingV1`; Rekor is the
   first intentional public identity disclosure;
4. PATCH repository visibility from private to public;
5. anonymously read back repository ID `1128440217`, owner ID `129595369`,
   full name, default branch and source commit;
6. verify classic default-branch protection;
7. recreate the precomputed sealed public push ruleset and read back its digest;
8. enable immutable releases and read the setting back;
9. record the visibility step receipt before proceeding.

Visibility is never reverted to private as rollback. If the repository is
already public, the publisher performs no PATCH and accepts that state only when
an identical earlier visibility receipt and sealed private prestate prove the
authorized transition. Otherwise it fails closed.

Every final transaction requires the exact public state and settings from the
completed RC visibility receipt. It never changes visibility.

## 13. Exact RC and final destination order

The RC order is fixed:

1. sign and verify the authorization;
2. freeze the public signed receipt, dual-readback it and seal its sidecar;
3. complete or verify the private-to-public visibility transaction;
4. create the annotated tag object and create-only tag ref;
5. create a private draft prerelease and upload exact assets by digest;
6. mint only `github-job-v1`, copy the OCI layout with the one semantic RC
   version tag, then revoke the command's token scope;
7. sign the OCI manifest digest and verify its bundle and identity;
8. publish the immutable prerelease once with `make_latest=false`;
9. create/read back supplemental GitHub attestations for exact subjects;
10. run anonymous remote verification.

RC performs no tap mutation and creates no stable alias. OCI tags `latest`,
`v1` and `v1.0` are forbidden.

The final order is fixed:

1. sign and verify the final authorization;
2. freeze the public signed receipt, dual-readback it and seal its sidecar;
3. verify the already-public repository and immutable-release settings;
4. create the annotated final tag object and create-only tag ref;
5. create a private draft final release and upload exact assets by digest;
6. mint only `github-job-v1`, copy the OCI layout with only the semantic
   `v1.0.0` tag, then revoke the command's token scope;
7. sign the OCI manifest digest and verify its bundle and identity;
8. publish the immutable final release once with `make_latest=true`;
9. create/read back supplemental GitHub attestations for exact subjects;
10. create deterministic tap Git objects, prove the remote default branch still
    equals the intent's exact parent, update it once with `force:false` to a
    commit whose only parent is that exact SHA, then read back the branch,
    formula bytes and archive digest;
11. run anonymous remote verification.

The tap exact-parent fast-forward is the last mutation. A pre-existing target
commit is accepted only for same-transaction resume when its parent, tree,
author/committer fields, message and SHA are byte-identical. A moved branch,
merge commit, force update, second parent or different formula fails without a
write. There is no separate stable-alias job and no second protected pause. A
different prestate, digest, size or object ID at any step stops the transaction
without cleanup.

The final intent freezes `tap_parent_sha`, `tap_default_ref`, formula path and
bytes, blob SHA, resulting tree SHA and resulting commit SHA. The commit has one
parent, author and committer
`Tetra Release Automation <release@tetra-language.invalid>`, timestamp equal to
the source commit committer epoch at `+0000`, and exact message bytes:

```text
Tetra Language <version>\n\nRelease-Root-SHA256: <64hex>\n
```

The tree is the exact parent tree with only `Formula/tetra.rb` replaced by mode
`100644` and the sealed blob. The publisher creates missing blob/tree/commit
objects, re-reads them, then calls the ref update with `force:false` only after
the current ref still equals `tap_parent_sha`. No fetch/rebase, merge, retry on
a new parent, branch creation, default-branch change or server-generated commit
is allowed.

## 14. Deterministic annotated tag object

The tag's raw bytes are the concatenation below, with no separator between
adjacent string segments. `LF` and `NUL` each denote one byte. This form keeps
the indivisible tagger line exact without introducing a presentation wrap:

```text
"object <40hex-source-sha>" || LF ||
"type commit" || LF ||
"tag <version>" || LF ||
"tagger Tetra Release Automation <release@tetra-language.invalid> " ||
"<source-commit-committer-epoch> +0000" || LF ||
LF ||
"Tetra Language <version>" || LF ||
LF ||
"Release-Root-SHA256: <64hex>" || LF
```

There is no extra whitespace, signature block or locale-dependent date. The
object ID is:

```text
SHA1("tag " || decimal(raw_byte_length) || NUL || raw_bytes)
```

The publisher sends the raw object, reads its object ID back, compares SHA-1,
SHA-256 and raw size to the intent, then creates `refs/tags/<version>` only if
absent. If present, it is accepted only during same-transaction resume and only
when the exact object ID and peeled source commit match. Force, delete, reuse,
lightweight tags and server-generated annotation text are forbidden.

## 15. Sigstore TUF and signing pins

Bootstrap authority is Sigstore's official `root-signing` repository at commit
`0287f2e6b92ffaa95621afa7732d30f46344040c`.

The audited root chain is exact:

| Root | SHA-256 |
| ---: | --- |
| 10 | `836bff947925edfc23eb9ce17af66fb1e43bb5e2bdd240520985ae52b585eae9` |
| 11 | `641adcaddce7b4af7d7ce81d8b58fa5dc871f13af48097dbf543597677702587` |
| 12 | `5fe1e509a47277183a004745942c0a116379297da9f1cca529774320f1a5dfab` |
| 13 | `39277f1fbd482f84d924b6cb77748f62ab0f031b3b5b9b29e681dae056c32250` |
| 14 | `c8c41ec13f06ccabf5b48541ee2550098b4c7b5349e1d180390c29a7d5c2642c` |
| 15 | `73747011d0857ada15479a16c4cae0f3ed03aac698b523b97e1de314ac9d9ca8` |

Root 10 is 6,911 bytes. Root 15 expires at `2026-11-20T13:58:18Z`.

Audited metadata snapshot:

- timestamp version 728, SHA-256
  `6f23b58c5384a763fdb2d1f46f6f14a60119a7ce62121aa5047c705ecacd0245`,
  expiry `2026-07-21T07:56:56Z`;
- snapshot version 165, SHA-256
  `8f784ab614ec62bfdd5f568eb2a2e3011668449ba235ed4eb7befa99f8469933`;
- targets version 14, SHA-256
  `6a697f7f8908c8ab26f11786ecb490b54acec97fa8c802e399f065f8a0cc1acd`.

Selected targets:

- `trusted_root.json`: 6,787 bytes, SHA-256
  `6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66`;
- canonical URL is the byte concatenation of base
  `https://tuf-repo-cdn.sigstore.dev/targets/` and target
  `6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66.trusted_root.json`;
- `signing_config_rekor_v2.v0.2.json`: 1,230 bytes, SHA-256
  `0f5f38554e29e770d4d5d6f0e1b51fcbf84f61dc6934530a09b7a901eaad5bee`.

Cosign is version 3.1.1; `cosign-linux-amd64` SHA-256 is
`ae1ecd212663f3693ad9edf8b1a183900c9a52d3155ba6e354237f9a0f6463fc`.

The audit timestamp is provenance, not permission to use expired metadata.
Before a candidate proof, the pin producer starts from root 10, verifies every
sequential root threshold, then timestamp, snapshot, targets and target bytes.
It selects the highest valid, unexpired consistent versions and writes their
exact bytes and hashes into the candidate lock. Rollback, freeze, mix-and-match,
skipped-root and expired metadata reject. A successor chosen by this algorithm
is an autonomous technical pin refresh, invalidates all downstream evidence and
does not create a user architecture choice.

## 16. CA bundle provenance and freshness

The v1 CA input is curl's Mozilla-derived `cacert.pem`:

- upstream update: `2026-05-14T03:12:02Z`;
- size: 189,462 bytes;
- certificate count: 121;
- bundle SHA-256:
  `86a1f3366afac7c6f8ae9f3c779ac221129328c43f0ab2b8817eb2f362a5025c`;
- Mozilla `certdata.txt` SHA-256:
  `77130ef91213772844561fbd3aa31d413b25c2ac7f576fea3bc3bbff7ef93489`;
- extractor: curl `mk-ca-bundle` 1.33;
- extractor license: MPL-2.0;
- repository path: `packaging/ca/mozilla-cacert-2026-05-14.pem`.

The provenance record binds upstream URLs, response headers, source digest,
extractor bytes/version, license text, output bytes, count and independent PEM
parse. A release proof rejects a bundle more than 90 days older than its
candidate creation time. The deterministic refresh rule selects the newest
official curl bundle whose `certdata.txt` and extraction provenance verify,
creates a date-versioned path and invalidates binary/archive/OCI/package/
signature evidence. It never silently replaces the pinned path.

## 17. Exact Go binary build

Go is 1.26.5. Official inputs are:

- Linux AMD64 archive SHA-256
  `5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053`;
- source archive SHA-256
  `495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42`.

The builder starts from an empty environment and supplies exactly:

```text
PATH=<go-1.26.5-root>/bin
HOME=<isolated-0700-home>
GOCACHE=${XDG_CACHE_HOME:-$HOME/.cache}/tetra-language/go-build-release-{a,b}
GOMODCACHE=<isolated-module-cache>
TMPDIR=<persistent-isolated-tmp>
GOENV=off
GOTOOLCHAIN=local
GOWORK=off
GOPROXY=off
GOSUMDB=off
GOVCS=*:off
GOTELEMETRY=off
CGO_ENABLED=0
GOOS=linux
GOARCH=amd64
GOAMD64=v1
LANG=C
LC_ALL=C
TZ=UTC
SOURCE_DATE_EPOCH=<source-commit-committer-epoch>
```

The `${XDG_CACHE_HOME:-$HOME/.cache}` expression is resolved by the bootstrap
before the empty environment is created; no shell performs expansion in the
build. Repository policy requires the resulting persistent cache path, never
`/tmp`. The audited baseline committer epoch is `1783973614`; each real
candidate uses its own bound committer epoch.

Exact tetra argv:

```text
["<go-1.26.5-root>/bin/go", "build", "-buildvcs=false", "-trimpath",
 "-mod=readonly", "-buildmode=exe", "-ldflags=-s -w -buildid=",
 "-o", "<out>/tetra", "./cli/cmd/tetra"]
```

The installer uses identical flags and environment with package
`./cli/cmd/tetra-install` and output `<out>/tetra-install`. The `t` executable
is a relative symlink to `tetra`; no second build occurs.

Two clean read-only source snapshots, disjoint persistent build caches, module
caches, temp directories and output roots produce the binaries. All output
bytes must match. After evidence capture, each named Go cache is cleaned with
`go clean -cache` under its exact `GOCACHE`. Source, module, temp and output
roots remain available until independent digest validation completes.

## 18. Deterministic archive producer

`tools/cmd/build-release-archives` is the sole canonical archive producer.
Any shell entry point may only validate argv and `exec` this binary; it may not
enumerate, transform, compress, hash or copy archive content.

Binary archives use sorted POSIX USTAR, uid/gid zero, empty owner/group names,
fixed audited modes, source-commit mtime and no PAX, sparse, device or FIFO
entry. Gzip uses level 9, empty name/comment, zero mtime and OS byte 255.

The embedded `MANIFEST.json` is canonical JSON and deliberately excludes
itself. It binds every other path, kind, mode, size and SHA-256. The producer
computes it from the final entry set, adds it once and never claims a recursive
self-hash.

Binary archive bounds:

- at most 512 entries;
- maximum path depth 16;
- maximum UTF-8 path length 240 bytes;
- maximum regular file 256 MiB;
- maximum manifest 1 MiB;
- maximum expanded bytes 1 GiB;
- maximum compressed bytes 512 MiB.

Source archive bounds:

- at most 65,536 entries;
- maximum path depth 32;
- maximum UTF-8 path length 240 bytes;
- maximum regular file 256 MiB;
- maximum manifest 16 MiB;
- maximum expanded bytes 8 GiB;
- maximum compressed bytes 2 GiB.

The source set is exactly the committed tree bound by the release root, with
`.git`, worktree administration, untracked files, reports and user-owned dirty
overlay excluded. Submodules, links escaping the root, case collisions,
duplicate normalized names and non-regular special entries reject.

The installer verifies the external authorization/bundle and archive digest
before parsing or writing archive content. It then validates the whole archive,
bounds and manifest before descriptor-relative no-follow extraction into a
same-filesystem staging directory. Partial installation is never promoted.

## 19. Deterministic OCI layout producer

`tools/cmd/build-oci-layout` is the sole canonical OCI producer and
`tools/cmd/validate-v1-oci` is the independent validator. Docker, BuildKit,
buildx, a daemon image import and a Dockerfile are not canonical producers.

The output follows OCI Image Specification 1.1.1 and contains one
`linux/amd64` manifest. Exact media types are:

- `application/vnd.oci.image.index.v1+json`;
- `application/vnd.oci.image.manifest.v1+json`;
- `application/vnd.oci.image.config.v1+json`;
- `application/vnd.oci.image.layer.v1.tar+gzip`.

`oci-layout`, index, manifest and config are RFC 8785 JSON without a trailing
line feed. `oci-layout` declares `imageLayoutVersion` `1.0.0`. The index has one
descriptor and annotation `org.opencontainers.image.ref.name=<version>`.

Layer paths are exactly:

- `/usr/local/bin/tetra`;
- `/usr/local/bin/t`, a relative symlink to `tetra`;
- `/opt/tetra/lib/core/**`, restricted to the sealed stdlib manifest;
- `/opt/tetra/scripts/tools/wasi_run_module.mjs`;
- `/opt/tetra/scripts/tools/web_run_module.mjs`;
- `/opt/tetra/scripts/tools/surface_browser_canvas_host.mjs`;
- `/etc/ssl/certs/ca-certificates.crt`;
- `/workspace/`;
- `/tmp/`.

There are no other paths. `/tmp` is mode 01777; `/workspace` is owned by
65532:65532; executables and immutable data have normalized audited modes.

Config values are exact:

```text
os: linux
architecture: amd64
User: 65532:65532
WorkingDir: /workspace
Entrypoint: ["/usr/local/bin/tetra"]
Cmd: ["version"]
Env:
  ["HOME=/tmp",
   "PATH=/usr/local/bin",
   "SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt",
   "TETRA_HOME=/opt/tetra"]
```

Required labels are:

```text
org.opencontainers.image.title=Tetra Language
org.opencontainers.image.description=Tetra Language v1 distribution
org.opencontainers.image.source=https://github.com/BoSuY0/Tetra_Language
org.opencontainers.image.revision=<source-sha>
org.opencontainers.image.version=<version>
org.opencontainers.image.licenses=Apache-2.0
```

Config `created` and the single history timestamp are the source commit time in
UTC seconds. `rootfs.diff_ids` contains the uncompressed deterministic layer
tar SHA-256. All descriptors bind exact media type, digest and size.

Bounds are:

- layout at most 16 files;
- each JSON object at most 1 MiB;
- layer at most 512 entries;
- raw layer at most 1 GiB;
- compressed layer at most 512 MiB;
- deterministic layout tar at most 1 GiB.

The validator reconstructs every digest and diff ID, parses the layer before
use and rejects root user, shell, package manager, undeclared file, duplicate,
traversal, escaping link, special entry, inconsistent descriptor or extra
manifest. Runtime Node, browser and WASI engine availability are explicit
nonclaims of this scratch image.

The release asset is exactly
`tetra-<version>-linux-x64.oci.tar`. ORAS is 1.3.3. The official Linux AMD64
archive is 4,668,550 bytes with SHA-256
`9ce999f8d2de03fc03968b29d743077a58783e545e5eaa53917ca177352d0e59`;
its checksum-file SHA-256 is
`5cf7ff102a941bdb35e8eabfc8cbe937c5387d20e7a2ee75dc4be90410e462cd`.

Exact copy argv is:

```text
oras cp --from-oci-layout --concurrency 1 \
  <layout>.oci.tar:<version> \
  ghcr.io/bosuy0/tetra-language:<version>
```

The pushed manifest digest is read back, compared to the sealed layout and
signed by digest. No `latest`, `v1` or `v1.0` OCI tag exists in v1 policy.

## 20. Ownership, lifecycle and concurrency

The unprivileged prover owns candidate bytes, root and intent. The protected
publisher owns only one attempt after A7 and may mint one exact credential
profile at a time. GitHub owns platform gate evidence. The evidence archives
own pre-A7 evidence; the separate publication archives own immutable public
receipt copies. V1-145's fresh anonymous verifier alone owns the terminal
verdict and public projection. V1-146 owns only offline consistency handoff.

Concurrency group is exactly the intent's `transaction_key` with
`cancel-in-progress:false`. At most one publisher may hold it. State publication
is serialized by create-only remote objects and the
`previous_receipt_sha256` chain; there is no shared-memory ordering assumption.

An attempt has these states:

```text
INTENT_READY -> WAIT_A7 -> NO_GO
                        -> UNDECIDED
                        -> GO_PREFLIGHT -> AUTHORIZED -> RECEIPT_ARCHIVED
                        -> MUTATING -> PARTIAL
                                    -> MUTATION_COMPLETE
                                    -> V1_145_VERIFY
                                    -> PUBLICATION_COMPLETE
```

Only `PUBLICATION_COMPLETE`, backed by the V1-145 terminal receipt and public
projection, is complete. `NO_GO` and `UNDECIDED` are terminal for that attempt
and do not open a publication successor. `MUTATION_COMPLETE` is not a release
verdict. `PARTIAL` is retained and can only enter a fresh-A7 resume of the same
transaction.

## 21. Resource and time limits

- intent lifetime: exactly 24 hours;
- post-gate preflight age at signing: at most 10 minutes;
- signing start: at most 5 minutes after gate release;
- first destination mutation: at most 15 minutes after authorization issue;
- complete protected attempt wall time: at most 120 minutes;
- maximum destination steps: 32;
- maximum canonical object or receipt: 1 MiB;
- maximum Sigstore bundle: 4 MiB;
- maximum single publication-archive object: 4,294,967,296 bytes;
- maximum captured API response: 64 MiB;
- network reads: three attempts, 30 seconds each, delays 1 and 2 seconds;
- create mutation: one logical request with provider idempotency key, followed
  only by readback; blind retry is forbidden;
- S3 create: one conditional `PutObject` request; multipart is forbidden;
- receipt chain depth: 64;
- publisher processes: at most 64, file descriptors 4,096, stdout 64 MiB and
  stderr 64 MiB.

Limit breach is a deterministic failure and never a reason to relax a bound in
the running attempt.

## 22. Failure, no-go and resume rules

Closed failure codes are:

```text
PUB_INTENT_EXPIRED
PUB_INTENT_MISMATCH
PUB_GATE_NO_GO
PUB_GATE_UNDECIDED
PUB_A7_MISMATCH
PUB_PERMISSION_CEILING
PUB_CREDENTIAL_PROFILE_MISMATCH
PUB_LEGAL_EVIDENCE_MISSING
PUB_POST_GATE_PREFLIGHT_STALE
PUB_SIGNING_DEADLINE_EXCEEDED
PUB_AUTHORIZATION_INVALID
PUB_RECEIPT_ARCHIVE_COLLISION
PUB_RECEIPT_ARCHIVE_INCOMPLETE
PUB_FIRST_MUTATION_DEADLINE_EXCEEDED
PUB_TRUST_METADATA_EXPIRED
PUB_TRUST_CHAIN_INVALID
PUB_CA_STALE
PUB_VISIBILITY_PRESTATE_MISMATCH
PUB_VISIBILITY_READBACK_MISMATCH
PUB_TAG_COLLISION
PUB_RELEASE_COLLISION
PUB_ASSET_COLLISION
PUB_OCI_COLLISION
PUB_OCI_SIGNATURE_INVALID
PUB_ATTESTATION_MISMATCH
PUB_TAP_COLLISION
PUB_TAP_PARENT_MOVED
PUB_REMOTE_READBACK_MISMATCH
PUB_PUBLIC_PROJECTION_INVALID
PUB_TERMINAL_VERIFIER_MISMATCH
PUB_RESUME_MISMATCH
PUB_SECRET_EXPOSURE
PUB_RESOURCE_LIMIT
PUB_PARTIAL
```

Before the first external mutation, failure emits an append-only failed-attempt
receipt and performs no cleanup. `NO_GO` and `UNDECIDED` request no publication
OIDC, App, GHCR or publication-archive identity. If public signing occurred for
an RC, that RC counter is burned even if no destination mutation followed. The
next candidate uses `rc.(N+1)` and fresh evidence.

After any external mutation, the publisher writes `PARTIAL`, retains every
remote object and stops. Resume requires the identical intent, root, subjects,
destination order and partial-receipt chain, plus a fresh A7 record, fresh
post-gate preflight and fresh authorization that binds the prior attempt receipt.
Existing identical steps become `resumed_same`. Different bytes or prestate
fail. No tag, release, OCI object, formula or evidence object is deleted,
replaced, hidden or force-moved.

A partially published final may resume its exact sealed transaction. It may
never rebuild or change bytes under `v1.0.0`. If exact completion is impossible,
the state remains partial and remediation uses a monotonic patch release.

## 23. Negative tests and evidence gates

Required schema tests reject:

- undeclared/missing/duplicate fields, noncanonical JSON and self-digest cycles;
- a future bundle or certificate digest in `PublicationIntentV1`;
- an authorization that omits A7, legal evidence, tag object or destinations;
- signing the release root instead of the authorization;
- swapped or missing four-subject order, altered authorization capability row,
  execution-profile substitution or mismatched schema digest;
- `GO` with wrong reviewer ID, environment, workflow SHA or stale preflight;
- success inferred from a job conclusion, cancellation classified `NO_GO`, or
  missing/conflicting event classified `GO`;
- `NO_GO` or `UNDECIDED` followed by publication OIDC, signing or mutation;
- a callee permission absent from or stronger than its caller ceiling;
- reuse, forwarding or concurrent presence of two credential profiles;
- a fabricated human name, legal token or signature;
- wildcard identity, insecure Cosign flag, unrelated Rekor entry or stale TUF;
- a tag with CRLF, different trailer, clock, whitespace, object ID or source;
- public visibility with wrong repository identity or unsealed ruleset;
- private visibility rollback, force tag, clobber, delete or mutable release;
- latest/stable OCI alias, RC tap mutation or tap before final release;
- GHCR push presented as first-public authority or visibility proof;
- tap parent movement, merge/rebase, second parent, force update or regenerated
  commit metadata;
- build, archive, normalization or repack in the publisher;
- inherited Go environment, network module access or two-build byte mismatch;
- recursive archive manifest, bounds ±1, traversal, link/device and bomb input;
- Docker/buildx-produced canonical OCI, root user, shell or undeclared layer path;
- ORAS/tool/CA/root digest mismatch and expired freshness evidence;
- partial receipt presented as complete, changed-byte resume or blind retry;
- a receipt containing its WORM receipts or a sidecar that names itself;
- multipart S3 upload, object over 4,294,967,296 bytes, missing conditional PUT,
  same-account/region dual receipt or HEAD-only readback;
- authenticated remote verification presented as anonymous verification;
- any task other than V1-145 emitting `PASS` or `publication_complete`, or
  V1-146 changing a terminal verdict;
- a public projection containing a protected event, legal locator, account,
  role, token or other non-allowlisted field.

Evidence gates, in order, are:

1. schema conformance and mutation fixtures;
2. two byte-identical clean builds and independent binary inspection;
3. archive and OCI reconstruction with cap-boundary negative fixtures;
4. TUF chain, CA provenance and tool-pin verification;
5. offline signing-policy conformance vectors with
   `identity_class:test_vector` and `promotable:false`;
6. unsigned root and intent verification;
7. the external A7 event;
8. authorization online and offline verification;
9. chained destination readbacks;
10. V1-145 anonymous `RemoteVerificationReceiptV1` with `PASS` and a valid
    `ReleasePublicProjectionV1`;
11. V1-146 offline consistency consumption without a new publication verdict.

Test-vector output can never satisfy gates 7 through 11. A historical
report or generated template is never an A7 event or cryptographic grant.

## 24. Migration path

1. Implement the closed tri-state A7, authorization, receipt, archive-sidecar,
   remote-verification, public-projection and offline-handoff schemas plus
   independent validators.
2. Materialize TD-010 pins and trust/CA provenance with negative fixtures.
3. Replace canonical shell/Docker producers with the Go archive and OCI tools.
4. Split prove, evidence archive, explicit-ceiling dispatcher, protected
   reusable publisher and publication archive workflows; enforce the six
   credential profiles and execution-profile digests.
5. Configure the two protected environments with the exact platform rule.
6. Rehearse from sealed fixture bytes with no public or publication mutation,
   including all three A7 classifier branches and the V1-145/V1-146 ownership
   negatives.
7. Build and seal a monotonic RC, create an unsigned intent and stop at A7-RC.
8. If A7-RC is `GO`, execute the exact first-publication transaction.
9. Repeat all evidence on the distinct final source, stop at A7-FINAL and, only
   on `GO`, execute the final transaction.

Steps 5, 8 and 9 require external platform state or credentials at their actual
publish phase. Their future absence does not block architecture or implementation
before that boundary.

## 25. Rejected alternatives

- **Tag-triggered publication:** rejected because an untrusted tag becomes both
  authorization and destination identity, and rollback encourages tag reuse.
- **Long-lived signing key:** rejected because custody, rotation and secret
  exposure become project-owned state without adding A7 or destination binding.
- **Release-root signature:** rejected because it omits the exact A7 attempt,
  legal-evidence disposition, visibility grant and destination sequence.
- **GitHub attestations as sole trust root:** rejected because private/public
  capability differs and portable offline verification is weaker.
- **Per-artifact independent signatures:** rejected because an attacker can
  substitute an incomplete yet individually valid subject set.
- **Delete-and-retry rollback:** rejected because external observers may retain
  deleted state and identity reuse destroys deterministic evidence.
- **Docker/buildx canonical OCI:** rejected because mutable daemon/build context
  and extra producer paths weaken byte identity.
- **Receipt-embedded archive proof:** rejected because object identity depends
  on the receipt digest and creates a fixed-point cycle; an external sidecar is
  acyclic and independently verifiable.
- **Shared publication credential:** rejected because GitHub, AWS, GHCR, tap and
  signing compromise domains would collapse and least-privilege evidence would
  be unprovable.
- **Two terminal verifiers:** rejected because divergent verdict ownership can
  promote inconsistent remote state; V1-145 is authoritative and V1-146 is a
  strictly offline consumer.

## 26. Residual risks and nonclaims

- Protected environments, production credentials, legal evidence and public
  registry availability are future external inputs and were not exercised.
- Public signing, repository visibility transition and v1 publication have not
  occurred in this architecture task.
- A valid authorization proves technical transaction authority, not legal
  sufficiency or defect-free software.
- GitHub, Sigstore, GHCR and tap outages can leave a retained partial transaction.
- TUF timestamp and CA freshness require deterministic successor pins at the
  actual candidate date; this is an invalidating refresh, not an open design.
- The scratch OCI image does not claim an embedded browser, Node.js or WASI
  engine.

These risks do not reopen the technical architecture.

## 27. Provenance, reviewers and source digests

Independent architecture inputs and their audited SHA-256 values:

- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P12-supply-chain.md`:
  `7908ffb2484abc910b9ce69e1a7fd196fc8240a43ed82143a64bc3e36260e4be`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P11-ci-release-evidence.md`:
  `fc529fd531829f1676c57d014a96d86cded04c57613f961b75deaddad3fb85c1`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P09-security-privacy.md`:
  `638c6badf77a919082a738cf37296170420f88c50ff7a7842ff4dd6eb7bcd440`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P14-architecture-red-team.md`:
  `467265168baf44a30aca15822fb426d94041d77f3550779fd1462d40965eb941`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/root-toolchain-source-probe.md`:
  `10ce56300e2f2852793537559742ecef407c3c68b01efb3d3aa3df07fcd7530a`.
- `.github/workflows/release-packages.yml`:
  `3372ad48e3bec6a0336db46853095f8d82e7c4b9c72c02b1d78976977e97ad81`.
- `Dockerfile`:
  `ee6914a948ccfed2781b9c5c4396f318ccf588cca042c296ed3d3211e38e9da1`.
- `install.sh`:
  `821b19f982c90bdca10cbc7b1e811b45b85018b7e4675228f58b23095910765e`.
- `scripts/release/packages/build-release-archives.sh`:
  `8101abaa8a28ebfddc727ae64d86bde75e580f000dd35372004ad2c161c82895`.

`security_supply_chain_v1.md` and `release_evidence_v1.md` are synchronized
downstream consumers of this decision. They are deliberately not reverse
full-file digest inputs; that would create an impossible digest fixed point.
Their final bytes are bound beside this file by the authority manifest.

Official primary roots used for the pin audit are Go downloads, Sigstore
`root-signing`, Sigstore Cosign releases, curl CA Extract, ORAS releases, the OCI
Image Specification and GitHub repository/environment/release API documentation.
All executable inputs are additionally bound by their literal hashes above.

Independent reviewer agent IDs:

- `/root/p11_ci_evidence`;
- `/root/p12_supply_chain`;
- `/root/p09_security_privacy`;
- `/root/p14_adversarial_architecture`.

Accepted review findings: sign authorization rather than root; remove future
bundle/tag cycles; one A7 pause; private-to-public first-RC transaction;
create-only receipts; Go-only canonical archive/OCI; exact trust and CA pins;
tri-state A7 observation; non-self-referential archive sidecar; caller
permission ceiling; six disjoint authority profiles; four typed authorization
subjects with execution-profile hashes; exact-parent tap fast-forward; V1-145
sole terminal verdict; V1-146 offline-only consumption; and a redacted public
projection.

Rejected findings or alternatives: no technical choice is delegated to a user;
no AI review is represented as a human signature; no credential or legal
evidence is fabricated.

## 28. Change control

Any change to a schema, A7 classifier, signing or authorization subject,
execution/credential profile, identity claim, visibility transition,
destination order, tag/tap commit bytes, build argv/environment, archive/OCI
byte rules, resource bound, tool/Action/trust/CA pin, failure code, public
projection, resume rule or validator requires:

1. a successor versioned decision record under the same autonomous authority;
2. at least two independent technical reviewers and one adversarial review;
3. mutation tests for the changed rule;
4. a new schema or policy digest;
5. transitive invalidation and recollection of every dependent artifact,
   package, signature, receipt and release proof.

An official TUF timestamp/root/target or CA freshness refresh performed by the
deterministic algorithms in sections 15 and 16 does not change the architecture,
but it changes the pin lock and therefore invalidates all dependent evidence.
Historical reports, templates and prose reviews cannot amend this contract.

Final decision status: `DECIDED`.
