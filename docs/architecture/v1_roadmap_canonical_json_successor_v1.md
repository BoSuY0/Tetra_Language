# Tetra v1 roadmap canonical JSON successor v1

Decision ID: `ADR-V1-ROADMAP-CANONICAL-JSON-SUCCESSOR-V1`

Status: `ACTIVE_NORMATIVE_SUCCESSOR`

Owner: `V1-100`

Predecessor: `docs/contracts/release/v1-authority-manifest.v101.json`

Predecessor SHA-256:
`a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93`

## Reproduced counterexample

The V101 V1-002 proof contract requires strict RFC 8785 JSON for declared JSON
outputs. The domain validator compares each artifact byte-for-byte with its
canonical form. V101 serializes its generated JSON authority members as
indented JSON. V1-002 therefore stops at the domain gate with
`artifact docs/contracts/release/canonical-paths.schema.json is not strict
canonical JSON`.

An exhaustive V101 output check finds exactly 13 noncanonical JSON authority
members. Their ordered path-set SHA-256 is
`8aeb367b9d90d38e418d342ddf9320124acac3907c90f11ce565b2cc56ccfcb2`.
The V1-002 implementation also has five noncanonical source JSON outputs. Their
ordered path-set SHA-256 is
`6443bf0416781f332db118fad7723d9268d8559f6a652049f9252ac9c3b19d73`.

## Selected repair

V102 serializes every generated JSON authority member as strict RFC 8785
bytes. It keeps the plan member as Markdown. The V1-002 implementation
canonicalizes these five source outputs:

- `docs/contracts/release/canonical-paths.schema.json`
- `docs/contracts/release/canonical-paths.v1.json`
- `docs/contracts/release/v1-scope.schema.json`
- `docs/contracts/release/v1-scope.v1.json`
- `docs/generated/manifest.json`

V102 adds one exact V1-002 negative contract for JSON representation drift. It
does not change a locator, access mode, producer, output owner, availability
phase, consumption phase, focused command, runtime behavior or external gate.

## Invalidation and scheduling

The authority member owned by V1-002 changes bytes. V102 invalidates the exact
252-phase transitive closure rooted at `V1-002#implementation`. V1-002 remains
the next canonical repository-local implementation phase. Bootstrap trust and
product implementation outside the closure remain reusable. Prior product
evidence in the closure is not reusable.

The successor supplies no accepted product evidence, external capability,
publication, release, credential, signature or legal evidence.

## Normative projection

<!-- BEGIN V1_ROADMAP_CANONICAL_JSON_SUCCESSOR_V1 -->
```text
schema=tetra.v1.roadmap-canonical-json-successor.v1
decision=ADR-V1-ROADMAP-CANONICAL-JSON-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v101.json
predecessor_sha256=a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93
predecessor_source_commit=073467aeefe61b2e95353ac7f842512a7b81ecae
predecessor_noncanonical_authority_json_count=13
predecessor_noncanonical_authority_json_set_sha256=8aeb367b9d90d38e418d342ddf9320124acac3907c90f11ce565b2cc56ccfcb2
v1_002_canonicalized_source_json_count=5
v1_002_canonicalized_source_json_set_sha256=6443bf0416781f332db118fad7723d9268d8559f6a652049f9252ac9c3b19d73
authority_json_serialization=STRICT_RFC8785
invalidation_root_count=1
invalidated_phase_count=252
next_ready_phase=V1-002#implementation
changed_fields=authority_json_serialization,v1_002_negative_contract
locator_change=NONE
access_change=NONE
producer_change=NONE
output_owner_change=NONE
availability_phase_change=NONE
consumption_phase_change=NONE
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END V1_ROADMAP_CANONICAL_JSON_SUCCESSOR_V1 -->
