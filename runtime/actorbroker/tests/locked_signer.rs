use tetra_actor_broker::credential_handoff::*;
use tetra_actor_broker::locked_signer::*;

#[test]
fn custody_profile_and_eight_lane_bound_are_exact() {
    let signer = signer();
    assert_eq!(signer.leaf_spki_digest(), [5; 32]);
    assert_eq!(signer.credential_profile_digest(), [6; 32]);

    assert!(matches!(
        OpaqueLockedEd25519SignerV1::adopt(
            adopted_credential(),
            SignerMappingObservationV1 {
                guard_page_count: 1,
                ..mapping_observation()
            },
        ),
        Err(tetra_actor_broker::locked_signer::Reject::Custody),
    ));
}

#[test]
fn ninth_lane_rejects_before_any_tls_signing_state_exists() {
    let mut signer = signer();
    let mut handles = [SignerLaneHandleV1 {
        index: 0,
        generation: 0,
    }; SIGNER_LANE_COUNT];
    for index in 0..SIGNER_LANE_COUNT {
        handles[index] = signer
            .reserve_lane(binding(index as u64 + 1), 100)
            .expect("lane reserves");
    }
    assert_eq!(
        signer.reserve_lane(binding(99), 100),
        Err(tetra_actor_broker::locked_signer::Reject::AdmissionBusy),
    );
    for index in 0..SIGNER_LANE_COUNT {
        assert_eq!(
            signer.lane_state(index),
            Some(SignerLaneStateV1::Reserved),
        );
    }
}

#[test]
fn certificate_verify_signs_exact_context_once() {
    let mut signer = signer();
    let binding = binding(1);
    let lane = signer.reserve_lane(binding, 100).expect("lane");
    let signature = signer
        .sign_certificate_verify(&ExactServerBackend, lane, binding, &[3; 32], 101)
        .expect("certificate verify");
    assert_eq!(signature, [9; 64]);
    assert_eq!(signer.lane_state(0), Some(SignerLaneStateV1::Complete));
    assert_eq!(
        signer.sign_certificate_verify(&ExactServerBackend, lane, binding, &[3; 32], 102),
        Err(tetra_actor_broker::locked_signer::Reject::SecondSign),
    );
    signer.release_lane(lane).expect("lane releases after zeroing");
    assert_eq!(signer.lane_state(0), Some(SignerLaneStateV1::Free));
}

#[test]
fn wrong_suite_binding_hash_length_or_deadline_rejects_before_sign() {
    let mut signer = signer();
    let mut wrong_suite = binding(1);
    wrong_suite.suite = 0x9999;
    assert_eq!(
        signer.reserve_lane(wrong_suite, 100),
        Err(tetra_actor_broker::locked_signer::Reject::Suite),
    );

    let binding = binding(2);
    let lane = signer.reserve_lane(binding, 100).expect("lane");
    assert_eq!(
        signer.sign_certificate_verify(&NeverSignBackend, lane, binding, &[1; 31], 101),
        Err(tetra_actor_broker::locked_signer::Reject::Transcript),
    );
    assert_eq!(signer.lane_state(0), Some(SignerLaneStateV1::Reserved));
    let mut wrong_binding = binding;
    wrong_binding.session_generation += 1;
    assert_eq!(
        signer.sign_certificate_verify(
            &NeverSignBackend,
            lane,
            wrong_binding,
            &[1; 32],
            101,
        ),
        Err(tetra_actor_broker::locked_signer::Reject::Binding),
    );
    assert_eq!(
        signer.sign_certificate_verify(
            &NeverSignBackend,
            lane,
            binding,
            &[1; 32],
            binding.absolute_deadline_ns,
        ),
        Err(tetra_actor_broker::locked_signer::Reject::Deadline),
    );
    assert_eq!(signer.lane_state(0), Some(SignerLaneStateV1::Reserved));
}

#[test]
fn production_signer_has_no_generic_secret_or_allocation_surface() {
    let source = include_str!("../src/locked_signer.rs");
    for forbidden in [
        "Vec<",
        "Box<",
        "private_key_bytes",
        "seed_bytes",
        "sign_message",
        "Debug for OpaqueLocked",
    ] {
        assert!(!source.contains(forbidden), "forbidden source: {forbidden}");
    }
}

fn signer() -> OpaqueLockedEd25519SignerV1 {
    OpaqueLockedEd25519SignerV1::adopt(adopted_credential(), mapping_observation())
        .expect("signer adopts")
}

fn mapping_observation() -> SignerMappingObservationV1 {
    SignerMappingObservationV1 {
        mapping_bytes: SIGNER_MAPPING_BYTES,
        interior_bytes: SIGNER_INTERIOR_BYTES,
        guard_page_count: 2,
        scratch_lane_count: SIGNER_LANE_COUNT as u8,
        every_interior_page_locked: true,
        every_interior_page_dontdump: true,
        every_interior_page_wipeonfork: true,
        dumpable_zero: true,
        core_limit_zero: true,
        adoption_page_zeroed_and_reread: true,
        derived_public_matches_leaf: true,
    }
}

fn binding(session: u64) -> SignerBindingV1 {
    SignerBindingV1 {
        role: CertificateRoleV1::Server,
        session_handle: session,
        session_generation: 1,
        tls_generation: 1,
        suite: TLS_AES_128_GCM_SHA256,
        absolute_deadline_ns: 100 + SIGNER_DEADLINE_NS,
    }
}

struct ExactServerBackend;

impl CertificateVerifyBackendV1 for ExactServerBackend {
    fn sign(&self, input: CertificateVerifyInputV1<'_>) -> Option<[u8; 64]> {
        let context = b"TLS 1.3, server CertificateVerify";
        let separator = 64 + context.len();
        if input.locked_signer_handle == 55 && input.scheme == ED25519_SCHEME &&
            input.suite == TLS_AES_128_GCM_SHA256 &&
            input.role == CertificateRoleV1::Server && input.message.len() == 130 &&
            input.message[..64].iter().all(|byte| *byte == 0x20) &&
            &input.message[64..separator] == context && input.message[separator] == 0 &&
            input.message[separator + 1..].iter().all(|byte| *byte == 3) {
            Some([9; 64])
        } else {
            None
        }
    }
}

struct NeverSignBackend;

impl CertificateVerifyBackendV1 for NeverSignBackend {
    fn sign(&self, _input: CertificateVerifyInputV1<'_>) -> Option<[u8; 64]> {
        panic!("backend must not receive rejected input")
    }
}

fn adopted_credential() -> AdoptedCredentialV1 {
    adopt_credential_v1(
        &AllowAdopter,
        &credential_header(),
        CredentialFdObservationV1 {
            credentials_cmsg_count: 1,
            rights_cmsg_count: 1,
            received_fd_count: 1,
            msg_trunc: false,
            cmsg_trunc: false,
            fd_handle: 44,
            regular_memfd: true,
            seals: REQUIRED_MEMFD_SEALS,
            exact_size: 368,
            offset: 0,
        },
        expectation(),
    )
    .expect("credential")
}

fn expectation() -> CredentialExpectationV1 {
    CredentialExpectationV1 {
        cluster_uuid: uuid(),
        node_id: 1,
        node_epoch: 2,
        authority_epoch: 3,
        membership_floor: 4,
        bootstrap_digest: [1; 32],
        authority_manifest_digest: [2; 32],
        leaf_spki_digest: [5; 32],
        credential_profile_digest: [6; 32],
        public_bundle_digest: [9; 32],
    }
}

fn credential_header() -> [u8; CREDENTIAL_HEADER_BYTES] {
    let mut raw = [0u8; CREDENTIAL_HEADER_BYTES];
    raw[0..8].copy_from_slice(b"T4TLSC01");
    raw[8..10].copy_from_slice(&1u16.to_be_bytes());
    raw[10..12].copy_from_slice(&320u16.to_be_bytes());
    raw[16..20].copy_from_slice(&368u32.to_be_bytes());
    raw[20..24].copy_from_slice(&320u32.to_be_bytes());
    raw[24..28].copy_from_slice(&1u32.to_be_bytes());
    raw[28..32].copy_from_slice(&328u32.to_be_bytes());
    raw[32..36].copy_from_slice(&1u32.to_be_bytes());
    raw[36..40].copy_from_slice(&336u32.to_be_bytes());
    raw[40..44].copy_from_slice(&32u32.to_be_bytes());
    raw[48..64].copy_from_slice(&uuid());
    raw[64..68].copy_from_slice(&1u32.to_be_bytes());
    raw[72..80].copy_from_slice(&2u64.to_be_bytes());
    raw[80..88].copy_from_slice(&3u64.to_be_bytes());
    raw[88..96].copy_from_slice(&4u64.to_be_bytes());
    raw[96..104].copy_from_slice(&10u64.to_be_bytes());
    raw[104..112].copy_from_slice(&20u64.to_be_bytes());
    for (index, chunk) in raw[112..304].chunks_exact_mut(32).enumerate() {
        chunk.fill(index as u8 + 1);
    }
    raw
}

fn uuid() -> [u8; 16] {
    [
        0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4,
        0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00,
    ]
}

struct AllowAdopter;

impl CredentialAdopterV1 for AllowAdopter {
    fn verify_chain_seed_and_lock(
        &self,
        _fd_handle: u64,
        _header: CredentialBundleHeaderV1,
        expectation: CredentialExpectationV1,
    ) -> Option<CredentialAdoptionReceiptV1> {
        Some(CredentialAdoptionReceiptV1 {
            locked_signer_handle: 55,
            public_bundle_digest: expectation.public_bundle_digest,
            received_fd_closed: true,
            temporary_bytes_zeroed: true,
        })
    }
}
