#[path = "support/credential_memfd_fixture.rs"]
mod credential_memfd_fixture;

use credential_memfd_fixture::create_sealed_credential_fixture_v1;
use tetra_actor_broker::credential_handoff::*;

const CANONICAL_PROJECTION: &[u8] =
    b"{\"magic\":\"T4TLSP01\",\"projection_version\":1}";

#[test]
fn deterministic_fixture_exists_only_in_anonymous_sealed_memfd() {
    let fixture = create_sealed_credential_fixture_v1(1);
    assert!(fixture.fd >= 0);
    assert_eq!(fixture.total_bytes, 368);
    let header = CredentialBundleHeaderV1::parse_public_header(&fixture.public_header)
        .expect("fixture public header");
    assert_eq!(header.total_bytes, fixture.total_bytes);
    assert_eq!(header.seed_offset, 336);
}

#[test]
fn public_projection_is_a_distinct_strict_jcs_type() {
    let verified = verify_public_projection_v1(&ExactProjectionParser, CANONICAL_PROJECTION)
        .expect("strict projection");
    assert_eq!(verified.bytes(), CANONICAL_PROJECTION.len());
    assert_eq!(PUBLIC_PROJECTION_MAGIC, b"T4TLSP01");
    assert_eq!(PUBLIC_PROJECTION_VALIDITY_INSTANT, 1_767_268_800);

    assert_eq!(
        verify_public_projection_v1(&ExactProjectionParser, b"T4TLSC01"),
        Err(Reject::Projection),
    );
    assert_eq!(
        verify_public_projection_v1(
            &ExactProjectionParser,
            b"{\r\n\"magic\":\"T4TLSP01\"}",
        ),
        Err(Reject::Projection),
    );
    assert_eq!(
        verify_public_projection_v1(
            &ExactProjectionParser,
            b"{\"magic\":\"T4TLSC01\"}",
        ),
        Err(Reject::Projection),
    );
}

#[test]
fn retained_vector_is_public_only_and_context_cannot_substitute() {
    let retained = include_str!(
        "../../../../docs/contracts/security/node-tls-credential-public-vector.v1.json"
    );
    assert!(retained.contains("T4TLSP01"));
    assert!(!retained.contains("T4TLSC01"));
    assert!(!retained.contains("private_key"));
    assert!(!retained.contains("seed_base64"));

    let context = include_bytes!(
        "../../../../docs/contracts/security/node-tls-credential-public-vector-context.v1.json"
    );
    assert_eq!(
        verify_public_projection_v1(&ExactProjectionParser, context),
        Err(Reject::Projection),
    );
}

struct ExactProjectionParser;

impl PublicProjectionParserV1 for ExactProjectionParser {
    fn validate_strict_jcs(&self, jcs: &[u8], validity_instant: u64) -> bool {
        jcs == CANONICAL_PROJECTION &&
            validity_instant == PUBLIC_PROJECTION_VALIDITY_INSTANT
    }
}
