use tetra_actor_broker::locked_signer::{ED25519_SCHEME, TLS_AES_128_GCM_SHA256};
use tetra_actor_broker::transport_security::*;

#[test]
fn uuid_san_and_tls_profile_are_closed() {
    let ascii = *b"550e8400-e29b-41d4-a716-446655440000";
    assert_eq!(parse_canonical_uuid_v4(&ascii), Ok(uuid()));
    let mut uppercase = ascii;
    uppercase[0] = b'A';
    assert_eq!(parse_canonical_uuid_v4(&uppercase), Err(Reject::Uuid));
    let mut wrong_version = ascii;
    wrong_version[14] = b'5';
    assert_eq!(
        parse_canonical_uuid_v4(&wrong_version),
        Err(Reject::Uuid),
    );

    assert_eq!(tls_profile().validate(), Ok(()));
    let mut wrong = tls_profile();
    wrong.signature_scheme = 0x0403;
    assert_eq!(wrong.validate(), Err(Reject::Profile));
    wrong = tls_profile();
    wrong.zero_rtt = true;
    assert_eq!(wrong.validate(), Err(Reject::Profile));
    wrong = tls_profile();
    wrong.certificate_count = 3;
    assert_eq!(wrong.validate(), Err(Reject::Profile));
}

#[test]
fn peer_identity_binds_ca_san_node_epoch_endpoint_role_and_digests() {
    let verified = verify_peer_handshake_v1(
        &AllowPeerCertificate,
        control_handshake(),
        expected_peer(),
    )
    .expect("peer verifies");

    let mut wrong_endpoint = control_handshake();
    wrong_endpoint.destination.port += 1;
    assert_eq!(
        verify_peer_handshake_v1(
            &AllowPeerCertificate,
            wrong_endpoint,
            expected_peer(),
        ),
        Err(Reject::Endpoint),
    );
    let mut wrong_initiator = control_handshake();
    wrong_initiator.initiated_by_local = false;
    assert_eq!(
        verify_peer_handshake_v1(
            &AllowPeerCertificate,
            wrong_initiator,
            expected_peer(),
        ),
        Err(Reject::Initiator),
    );
    let mut wrong_digest = control_handshake();
    wrong_digest.actor_wire_digest[0] ^= 1;
    assert_eq!(
        verify_peer_handshake_v1(
            &AllowPeerCertificate,
            wrong_digest,
            expected_peer(),
        ),
        Err(Reject::Digest),
    );

    let mut sessions = PeerRoleSessionsV1::new(2, 20);
    sessions
        .admit(
            verified,
            SessionHandleV1 {
                value: 9,
                generation: 1,
            },
            false,
            false,
            false,
        )
        .expect("first role");
    let duplicate = verify_peer_handshake_v1(
        &AllowPeerCertificate,
        control_handshake(),
        expected_peer(),
    )
    .expect("peer");
    assert_eq!(
        sessions.admit(
            duplicate,
            SessionHandleV1 {
                value: 10,
                generation: 2,
            },
            true,
            true,
            false,
        ),
        Err(Reject::Duplicate),
    );
    let down = sessions.teardown().expect("teardown").expect("event");
    assert_eq!(down.outage_generation, 1);
    assert_eq!(sessions.teardown(), Ok(None));
}

#[test]
fn revocation_is_signed_monotonic_and_expiry_closes_readiness() {
    let mut state = RevocationStateV1 {
        authority_epoch: 1,
        version: 1,
        digest: [1; 32],
        bootstrap_digest: [8; 32],
        valid_until_s: 100,
        ready: true,
    };
    let before = state;
    let equal_mutation = revocation(1, [2; 32]);
    let verified = verify_revocation_v1(&AllowRevocation, equal_mutation, 2)
        .expect("signed candidate");
    assert_eq!(state.install(verified), Err(Reject::Version));
    assert_eq!(state, before);

    let higher = verify_revocation_v1(&AllowRevocation, revocation(2, [2; 32]), 2)
        .expect("higher revocation");
    assert_eq!(
        state.install(higher),
        Ok(RevocationInstallV1::HigherCloseSessions),
    );
    assert!(state.ready);
    assert!(!state.apply_expiry(99));
    assert!(state.apply_expiry(100));
    assert!(!state.ready);
    assert!(!state.apply_expiry(101));

    let mut oversized = revocation(3, [3; 32]);
    oversized.encoded_bytes = 65_537;
    assert_eq!(
        verify_revocation_v1(&AllowRevocation, oversized, 2),
        Err(Reject::Revocation),
    );
}

#[test]
fn runtime_handle_four_uses_canonical_free_row_pair_digest_and_budget() {
    let observation = runtime_observation();
    let prepared = prepare_runtime_handle_four_v1(observation).expect("handle prepares");
    let mut handle = RuntimeHandleFourV1::free();
    handle.activate(prepared).expect("handle activates");
    assert_eq!(handle.state, RuntimeHandleStateV1::Active);
    assert_eq!(handle.generation, 7);
    assert_eq!(handle.process_pair, [3; 16]);
    assert_eq!(handle.selected_union_digest, ACTOR_DISTRIBUTION_DIGEST);

    let mut wrong = observation;
    wrong.ordinal = 4;
    assert_eq!(
        prepare_runtime_handle_four_v1(wrong),
        Err(Reject::RuntimeHandle),
    );
    wrong = observation;
    wrong.budget_bytes -= 1;
    assert_eq!(prepare_runtime_handle_four_v1(wrong), Err(Reject::Budget));
    wrong = observation;
    wrong.broker_bytes_charged_to_runtime = true;
    assert_eq!(prepare_runtime_handle_four_v1(wrong), Err(Reject::Budget));
}

#[test]
fn transport_source_has_no_plaintext_listener_or_alternate_key_path() {
    let source = include_str!("../src/transport_security.rs");
    for forbidden in ["TcpListener", "crypto::PrivateKey", "P256", "RSA", "0-RTT"] {
        assert!(!source.contains(forbidden), "forbidden source: {forbidden}");
    }
}

fn tls_profile() -> TlsProfileV1 {
    TlsProfileV1 {
        protocol_version: TLS_1_3_VERSION,
        suite: TLS_AES_128_GCM_SHA256,
        signature_scheme: ED25519_SCHEME,
        certificate_count: 2,
        root_certificate_sent: false,
        plaintext: false,
        zero_rtt: false,
        replayed_handshake: false,
    }
}

fn certificate() -> PeerCertificateIdentityV1 {
    let mut node_ascii = [0u8; 10];
    node_ascii[0] = b'2';
    PeerCertificateIdentityV1 {
        cluster_uuid: uuid(),
        san_uuid_ascii: *b"550e8400-e29b-41d4-a716-446655440000",
        node_id: 2,
        san_node_ascii: node_ascii,
        san_node_ascii_bytes: 1,
        node_epoch: 20,
        sole_uri_san: true,
        leaf_spki_digest: [5; 32],
    }
}

fn control_handshake() -> PeerHandshakeV1 {
    PeerHandshakeV1 {
        profile: tls_profile(),
        certificate: certificate(),
        role: PeerRoleV1::Control,
        initiated_by_local: true,
        destination: SignedEndpointV1 {
            address: [2; 16],
            port: 2001,
        },
        exporter_digest: [6; 32],
        membership_digest: [7; 32],
        route_digest: [8; 32],
        actor_wire_digest: [9; 32],
        view_sequence: 1,
    }
}

fn expected_peer() -> ExpectedPeerV1 {
    ExpectedPeerV1 {
        cluster_uuid: uuid(),
        local_node_id: 1,
        local_node_epoch: 10,
        peer_node_id: 2,
        peer_node_epoch: 20,
        peer_leaf_spki_digest: [5; 32],
        local_control_endpoint: SignedEndpointV1 {
            address: [1; 16],
            port: 1001,
        },
        local_data_endpoint: SignedEndpointV1 {
            address: [1; 16],
            port: 1002,
        },
        peer_control_endpoint: SignedEndpointV1 {
            address: [2; 16],
            port: 2001,
        },
        peer_data_endpoint: SignedEndpointV1 {
            address: [2; 16],
            port: 2002,
        },
        membership_digest: [7; 32],
        route_digest: [8; 32],
        actor_wire_digest: [9; 32],
        view_sequence: 1,
    }
}

fn revocation(version: u64, digest: [u8; 32]) -> RevocationCandidateV1 {
    RevocationCandidateV1 {
        authority_epoch: 1,
        version,
        digest,
        bootstrap_digest: [8; 32],
        valid_from_s: 1,
        valid_until_s: 100,
        encoded_bytes: 100,
    }
}

fn runtime_observation() -> RuntimeHandleFourObservationV1 {
    RuntimeHandleFourObservationV1 {
        handle: RUNTIME_HANDLE_FOUR,
        ordinal: RUNTIME_ROW_ORDINAL_THREE,
        kind: ACTOR_DISTRIBUTION_KIND,
        state: RuntimeHandleStateV1::Free,
        generation: 7,
        process_pair: [3; 16],
        registry_schema_digest: RUNTIME_REGISTRY_SCHEMA_DIGEST,
        selected_union_digest: ACTOR_DISTRIBUTION_DIGEST,
        budget_bytes: ACTOR_NETWORK_BUDGET_BYTES,
        broker_bytes_charged_to_runtime: false,
    }
}

fn uuid() -> [u8; 16] {
    [
        0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4,
        0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00,
    ]
}

struct AllowPeerCertificate;

impl PeerCertificateVerifierV1 for AllowPeerCertificate {
    fn verify_chain_and_san(
        &self,
        _certificate: PeerCertificateIdentityV1,
        _profile: TlsProfileV1,
    ) -> bool {
        true
    }
}

struct AllowRevocation;

impl RevocationVerifierV1 for AllowRevocation {
    fn verify(&self, _candidate: RevocationCandidateV1) -> bool {
        true
    }
}
