use tetra_actor_broker::credential_handoff::*;

#[test]
fn credential_header_and_fd_boundary_are_exact() {
    let header = credential_header();
    let parsed = CredentialBundleHeaderV1::parse_public_header(&header)
        .expect("public header");
    assert_eq!(parsed.total_bytes, 368);
    assert_eq!(parsed.seed_offset, 336);
    assert_eq!(parsed.leaf_spki_digest, [5; 32]);

    let mut wrong_uuid = header;
    wrong_uuid[54] = 0x51;
    assert_eq!(
        CredentialBundleHeaderV1::parse_public_header(&wrong_uuid),
        Err(Reject::Credential),
    );

    let valid_fd = fd_observation();
    assert_eq!(valid_fd.validate(368), Ok(()));
    let mut wrong_fd = valid_fd;
    wrong_fd.rights_cmsg_count = 2;
    assert_eq!(wrong_fd.validate(368), Err(Reject::Ancillary));
    wrong_fd = valid_fd;
    wrong_fd.seals = 0;
    assert_eq!(wrong_fd.validate(368), Err(Reject::Descriptor));
}

#[test]
fn adoption_binds_public_header_chain_seed_spki_and_close() {
    let adopted = adopted_credential();
    assert_eq!(adopted.public_bundle_digest(), [9; 32]);
    assert_eq!(adopted.leaf_spki_digest(), [5; 32]);

    let mut wrong_expectation = expectation();
    wrong_expectation.node_epoch += 1;
    assert!(matches!(
        adopt_credential_v1(
            &AllowAdopter,
            &credential_header(),
            fd_observation(),
            wrong_expectation,
        ),
        Err(Reject::Binding),
    ));
    assert!(matches!(
        adopt_credential_v1(
            &NoCloseAdopter,
            &credential_header(),
            fd_observation(),
            expectation(),
        ),
        Err(Reject::CloseOrder),
    ));
}

#[test]
fn op6_then_op7_is_same_session_exact_generation_and_close_order() {
    let mut machine = CredentialHandoffMachineV1::new(11);
    machine.authority_installed(1, [2; 32]).expect("authority");
    let adopt_request = operation_six();
    machine
        .adopt(adopt_request, 100, [7; 32], adopted_credential())
        .expect("child adopts and closes received fd");
    assert_eq!(machine.state, HandoffStateV1::AdoptedWaitSenderClose);
    assert!(!machine.tls_credential_valid);

    assert_eq!(
        verify_launcher_close_v1(&DenyLauncherClose, [7; 32]),
        Err(Reject::CloseOrder),
    );
    let close_proof = verify_launcher_close_v1(&AllowLauncherClose, [7; 32])
        .expect("launcher close proof");
    machine
        .confirm_sender_closed(operation_seven(), 101, close_proof)
        .expect("operation seven");
    assert_eq!(machine.state, HandoffStateV1::Active);
    assert!(machine.tls_credential_valid);
    assert!(machine.take_active_credential().is_ok());
    assert!(matches!(machine.take_active_credential(), Err(Reject::State)));
}

#[test]
fn op6_or_op7_mismatch_rejects_before_state_change() {
    let mut machine = CredentialHandoffMachineV1::new(11);
    machine.authority_installed(1, [2; 32]).expect("authority");
    let mut wrong = operation_six();
    wrong.rights_cmsg_count = 0;
    assert!(matches!(
        machine.adopt(wrong, 100, [7; 32], adopted_credential()),
        Err(Reject::Binding),
    ));
    assert_eq!(machine.state, HandoffStateV1::NeedAdopt);
    assert_eq!(machine.request_generation, 1);

    machine
        .adopt(operation_six(), 100, [7; 32], adopted_credential())
        .expect("adopt");
    let mut wrong_confirm = operation_seven();
    wrong_confirm.handoff_nonce[0] ^= 1;
    let proof = verify_launcher_close_v1(&AllowLauncherClose, [7; 32])
        .expect("proof");
    assert_eq!(
        machine.confirm_sender_closed(wrong_confirm, 101, proof),
        Err(Reject::Binding),
    );
    assert_eq!(machine.state, HandoffStateV1::AdoptedWaitSenderClose);
    assert!(!machine.tls_credential_valid);
}

fn adopted_credential() -> AdoptedCredentialV1 {
    adopt_credential_v1(
        &AllowAdopter,
        &credential_header(),
        fd_observation(),
        expectation(),
    )
    .expect("credential adopts")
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

fn fd_observation() -> CredentialFdObservationV1 {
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

fn operation_six() -> HandoffRequestV1 {
    HandoffRequestV1 {
        operation: 6,
        request_generation: 2,
        expected_root_generation: 11,
        object_bytes: 368,
        object_digest: [9; 32],
        handoff_nonce: [8; 32],
        absolute_deadline_ns: 100 + HANDOFF_TIMEOUT_NS,
        operation_timeout_ns: HANDOFF_TIMEOUT_NS,
        has_fd: true,
        credentials_cmsg_count: 1,
        rights_cmsg_count: 1,
    }
}

fn operation_seven() -> HandoffRequestV1 {
    let mut request = operation_six();
    request.operation = 7;
    request.request_generation = 3;
    request.has_fd = false;
    request.rights_cmsg_count = 0;
    request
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

struct NoCloseAdopter;

impl CredentialAdopterV1 for NoCloseAdopter {
    fn verify_chain_seed_and_lock(
        &self,
        _fd_handle: u64,
        _header: CredentialBundleHeaderV1,
        expectation: CredentialExpectationV1,
    ) -> Option<CredentialAdoptionReceiptV1> {
        Some(CredentialAdoptionReceiptV1 {
            locked_signer_handle: 55,
            public_bundle_digest: expectation.public_bundle_digest,
            received_fd_closed: false,
            temporary_bytes_zeroed: true,
        })
    }
}

struct AllowLauncherClose;

impl LauncherCloseVerifierV1 for AllowLauncherClose {
    fn verify_original_closed(&self, _binding_digest: [u8; 32]) -> bool {
        true
    }
}

struct DenyLauncherClose;

impl LauncherCloseVerifierV1 for DenyLauncherClose {
    fn verify_original_closed(&self, _binding_digest: [u8; 32]) -> bool {
        false
    }
}
