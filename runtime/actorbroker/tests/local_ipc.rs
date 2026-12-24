use tetra_actor_broker::local_ipc::*;

#[test]
fn header_and_application_prefix_are_exact_big_endian() {
    let header_raw = header_bytes(
        NODE_CHANNEL_KIND,
        MessageType::Request,
        0,
        32,
        7,
        3,
        1,
    );
    let header = WireHeaderV1::parse(&header_raw).expect("valid header");
    assert_eq!(header.connection_epoch, 7);
    assert_eq!(header.packet_bytes(), Ok(112));

    let prefix_raw = prefix_bytes(Operation::OutboundMessage, 0, 150, 9, 0);
    let prefix = ApplicationPrefixV1::parse(&prefix_raw, 32).expect("valid prefix");
    assert_eq!(prefix.operation, Operation::OutboundMessage);
    assert_eq!(prefix.validate_deadline(100, 50), Ok(()));
}

#[test]
fn malformed_size_epoch_and_deadline_reject_before_state_change() {
    let mut machine = HandshakeMachineV1::new();
    let before = machine;
    let mut header_raw = header_bytes(
        NODE_CHANNEL_KIND,
        MessageType::ClientHello,
        0,
        96,
        0,
        1,
        0,
    );
    header_raw[20..24].copy_from_slice(&(MAX_PAYLOAD_BYTES as u32 + 1).to_be_bytes());
    assert_eq!(WireHeaderV1::parse(&header_raw), Err(Reject::Size));
    assert_eq!(machine, before);

    let prefix = prefix_bytes(Operation::OutboundMessage, 0, 100, 1, 0);
    let parsed = ApplicationPrefixV1::parse(&prefix, 32).expect("prefix parses");
    assert_eq!(parsed.validate_deadline(100, 1), Err(Reject::Deadline));
    assert_eq!(machine, before);

    assert_eq!(machine.publish_challenge(0), Err(Reject::Epoch));
    assert_eq!(machine, before);
}

#[test]
fn pathname_requires_exact_owner_modes_and_nofollow() {
    let valid = RuntimePathObservationV1 {
        directory_owner_uid: 1000,
        directory_mode: 0o700,
        directory_chain_nofollow: true,
        socket_owner_uid: 1000,
        socket_mode: 0o600,
        socket_is_unix_seqpacket: true,
        socket_is_symlink: false,
    };
    assert_eq!(valid.validate(1000), Ok(()));

    let mut wrong = valid;
    wrong.directory_owner_uid = 1001;
    assert_eq!(wrong.validate(1000), Err(Reject::Path));
    wrong = valid;
    wrong.socket_mode = 0o660;
    assert_eq!(wrong.validate(1000), Err(Reject::Path));
    wrong = valid;
    wrong.socket_is_symlink = true;
    assert_eq!(wrong.validate(1000), Err(Reject::Path));
}

#[test]
fn existing_path_is_unlinked_only_for_the_registered_socket() {
    let registered = RegisteredSocketV1 {
        device: 3,
        inode: 5,
        owner_uid: 1000,
        mode: 0o600,
    };
    let valid = ExistingSocketV1 {
        device: 3,
        inode: 5,
        owner_uid: 1000,
        mode: 0o600,
        is_unix_socket: true,
        is_symlink: false,
    };
    assert!(may_unlink_existing_socket(registered, valid));
    let mut wrong = valid;
    wrong.inode = 6;
    assert!(!may_unlink_existing_socket(registered, wrong));
    wrong = valid;
    wrong.is_symlink = true;
    assert!(!may_unlink_existing_socket(registered, wrong));
}

#[test]
fn credentials_pidfd_and_executable_are_all_required() {
    let expected = peer_identity();
    let valid = peer_observation();
    assert_eq!(valid.validate(expected), Ok(()));

    let mut wrong = valid;
    wrong.credentials.uid += 1;
    assert_eq!(wrong.validate(expected), Err(Reject::Credential));
    wrong = valid;
    wrong.peercred.pid += 1;
    assert_eq!(wrong.validate(expected), Err(Reject::Credential));
    wrong = valid;
    wrong.pidfd_live = false;
    assert_eq!(wrong.validate(expected), Err(Reject::PeerBinding));
    wrong = valid;
    wrong.starttime += 1;
    assert_eq!(wrong.validate(expected), Err(Reject::PeerBinding));
    wrong = valid;
    wrong.executable_sha256[0] ^= 1;
    assert_eq!(wrong.validate(expected), Err(Reject::PeerBinding));
}

#[test]
fn client_hello_reserves_ticket_only_after_every_proof() {
    let ticket = ticket();
    let header = client_hello_header();
    let hello = client_hello();

    let mut machine = HandshakeMachineV1::new();
    let before = machine;
    let mut wrong_peer = peer_observation();
    wrong_peer.credentials.pid += 1;
    assert_eq!(
        machine.accept_client_hello(
            header,
            hello,
            ticket,
            wrong_peer,
            peer_identity(),
            20,
            verified_mac(),
        ),
        Err(Reject::Credential),
    );
    assert_eq!(machine, before);

    let mut wrong_hello = hello;
    wrong_hello.ticket_id[0] ^= 1;
    assert_eq!(
        machine.accept_client_hello(
            header,
            wrong_hello,
            ticket,
            peer_observation(),
            peer_identity(),
            20,
            verified_mac(),
        ),
        Err(Reject::Ticket),
    );
    assert_eq!(machine, before);

    assert_eq!(verify_mac_v1(&DenyMac, mac_input()), Err(Reject::Mac));
    assert_eq!(machine, before);

    assert_eq!(
        machine.accept_client_hello(
            header,
            hello,
            ticket,
            peer_observation(),
            peer_identity(),
            20,
            verified_mac(),
        ),
        Ok(()),
    );
    assert_eq!(machine.ticket_state, TicketState::Reserved);
    assert_eq!(machine.connection_state, ConnectionState::PeerVerified);
}

#[test]
fn handshake_consumes_ticket_once_and_never_reopens() {
    let mut machine = authenticated_until_challenge();
    let finish = WireHeaderV1 {
        channel_kind: NODE_CHANNEL_KIND,
        message_type: MessageType::ClientFinish,
        flags: 0,
        payload_bytes: 64,
        connection_epoch: 44,
        sequence: 2,
        request_id: 0,
    };
    let before = machine;
    assert_eq!(
        verify_mac_v1(&DenyMac, mac_input()),
        Err(Reject::Mac),
    );
    assert_eq!(machine, before);
    assert_eq!(
        machine.accept_client_finish(
            finish,
            [1; 32],
            [1; 32],
            [2; 32],
            [2; 32],
            verified_mac(),
        ),
        Ok(()),
    );
    assert_eq!(machine.ticket_state, TicketState::Consumed);
    assert_eq!(machine.expected_sequence, 3);
    assert_eq!(
        machine.accept_client_finish(
            finish,
            [1; 32],
            [1; 32],
            [2; 32],
            [2; 32],
            verified_mac(),
        ),
        Err(Reject::State),
    );
}

#[test]
fn session_257_and_backlog_65_backpressure() {
    let mut admission = SessionAdmissionV1::new();
    assert_eq!(admission.reserve(SessionRole::RuntimeOwner), Ok(()));
    for _ in 0..STATUS_SESSION_CAPACITY {
        assert_eq!(admission.reserve(SessionRole::LocalStatus), Ok(()));
    }
    assert_eq!(
        admission.reserve(SessionRole::LocalStatus),
        Err(Reject::Backpressure),
    );
    assert_eq!(admission.status_sessions, 255);
    assert_eq!(
        admission.reserve(SessionRole::RuntimeOwner),
        Err(Reject::Backpressure),
    );

    let mut pending = SessionAdmissionV1::new();
    for _ in 0..PENDING_HANDSHAKE_CAPACITY {
        assert_eq!(pending.reserve_handshake(), Ok(()));
    }
    assert_eq!(pending.reserve_handshake(), Err(Reject::Backpressure));
}

#[test]
fn local_status_role_cannot_carry_actor_operations() {
    assert_eq!(
        validate_role_operation(SessionRole::LocalStatus, Operation::LocalStatus),
        Ok(()),
    );
    assert_eq!(
        validate_role_operation(SessionRole::LocalStatus, Operation::OutboundMessage),
        Err(Reject::Role),
    );
    assert_eq!(
        validate_role_operation(SessionRole::RuntimeOwner, Operation::LocalStatus),
        Err(Reject::Role),
    );
}

#[test]
fn transcript_domains_and_source_boundary_are_closed() {
    assert_eq!(CLIENT_HELLO_DOMAIN, b"client-hello\0");
    assert_eq!(SERVER_CHALLENGE_DOMAIN, b"server-challenge\0");
    assert_eq!(C2S_DOMAIN, b"tetra.ipc.c2s.v1\0");
    assert_eq!(S2C_DOMAIN, b"tetra.ipc.s2c.v1\0");
    assert_eq!(PACKET_DOMAIN, b"tetra.ipc.packet.v1\0");

    let source = include_str!("../src/local_ipc.rs");
    for forbidden in ["TcpListener", "TcpStream", "std::fs", "\"/tmp", "unlink("] {
        assert!(!source.contains(forbidden), "forbidden source: {forbidden}");
    }
}

fn authenticated_until_challenge() -> HandshakeMachineV1 {
    let mut machine = HandshakeMachineV1::new();
    machine
        .accept_client_hello(
            client_hello_header(),
            client_hello(),
            ticket(),
            peer_observation(),
            peer_identity(),
            20,
            verified_mac(),
        )
        .expect("client hello");
    machine.publish_challenge(44).expect("challenge");
    machine
}

fn client_hello_header() -> WireHeaderV1 {
    WireHeaderV1 {
        channel_kind: NODE_CHANNEL_KIND,
        message_type: MessageType::ClientHello,
        flags: 0,
        payload_bytes: 96,
        connection_epoch: 0,
        sequence: 1,
        request_id: 0,
    }
}

fn client_hello() -> ClientHelloV1 {
    ClientHelloV1 {
        client_nonce: [5; 32],
        protocol_digest: [6; 32],
        client_process_epoch: [3; 16],
        ticket_id: [4; 16],
    }
}

fn ticket() -> LauncherTicketAuthorityV1 {
    LauncherTicketAuthorityV1 {
        ticket_id: [4; 16],
        secret_handle: 1,
        local_process_epoch: [2; 16],
        expected_peer_process_epoch: [3; 16],
        protocol_digest: [6; 32],
        expected_peer_binding_digest: [8; 32],
        issued_mono_ns: 10,
        expires_mono_ns: 10 + TICKET_TTL_NS,
        state: TicketState::Issued,
    }
}

fn peer_identity() -> PeerIdentityV1 {
    PeerIdentityV1 {
        credentials: CredentialsV1 {
            uid: 1000,
            gid: 1000,
            pid: 2000,
        },
        starttime: 77,
        process_epoch: [3; 16],
        executable_sha256: [7; 32],
        binding_digest: [8; 32],
    }
}

fn peer_observation() -> PeerObservationV1 {
    let expected = peer_identity();
    PeerObservationV1 {
        credentials_cmsg_count: 1,
        credentials: expected.credentials,
        peercred: expected.credentials,
        pidfd_live: true,
        starttime: expected.starttime,
        process_epoch: expected.process_epoch,
        executable_sha256: expected.executable_sha256,
        binding_digest: expected.binding_digest,
    }
}

struct AllowMac;

impl MacVerifierV1 for AllowMac {
    fn verify(&self, input: MacInputV1<'_>) -> bool {
        input.secret_handle == 9
            && input.domain == CLIENT_HELLO_DOMAIN
            && input.header == b"header"
            && input.payload == b"payload"
            && input.binding == b"binding"
            && input.tag == &[7; 32]
    }
}

struct DenyMac;

impl MacVerifierV1 for DenyMac {
    fn verify(&self, _input: MacInputV1<'_>) -> bool {
        false
    }
}

fn mac_input() -> MacInputV1<'static> {
    static TAG: [u8; 32] = [7; 32];
    MacInputV1 {
        secret_handle: 9,
        domain: CLIENT_HELLO_DOMAIN,
        header: b"header",
        payload: b"payload",
        binding: b"binding",
        tag: &TAG,
    }
}

fn verified_mac() -> VerifiedMacV1 {
    verify_mac_v1(&AllowMac, mac_input()).expect("MAC verifies")
}

fn header_bytes(
    channel: u16,
    message: MessageType,
    flags: u32,
    payload: u32,
    epoch: u64,
    sequence: u64,
    request: u64,
) -> [u8; HEADER_BYTES] {
    let mut raw = [0u8; HEADER_BYTES];
    raw[0..8].copy_from_slice(b"TETRAIPC");
    raw[8..10].copy_from_slice(&1u16.to_be_bytes());
    raw[10..12].copy_from_slice(&48u16.to_be_bytes());
    raw[12..14].copy_from_slice(&channel.to_be_bytes());
    raw[14..16].copy_from_slice(&(message as u16).to_be_bytes());
    raw[16..20].copy_from_slice(&flags.to_be_bytes());
    raw[20..24].copy_from_slice(&payload.to_be_bytes());
    raw[24..32].copy_from_slice(&epoch.to_be_bytes());
    raw[32..40].copy_from_slice(&sequence.to_be_bytes());
    raw[40..48].copy_from_slice(&request.to_be_bytes());
    raw
}

fn prefix_bytes(
    operation: Operation,
    status: u32,
    deadline: u64,
    handle: u64,
    body: u32,
) -> [u8; APPLICATION_PREFIX_BYTES] {
    let mut raw = [0u8; APPLICATION_PREFIX_BYTES];
    raw[0..4].copy_from_slice(&(operation as u32).to_be_bytes());
    raw[4..8].copy_from_slice(&status.to_be_bytes());
    raw[8..16].copy_from_slice(&deadline.to_be_bytes());
    raw[16..24].copy_from_slice(&handle.to_be_bytes());
    raw[24..28].copy_from_slice(&body.to_be_bytes());
    raw
}
