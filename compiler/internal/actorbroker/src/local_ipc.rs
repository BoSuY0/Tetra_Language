use core::convert::TryInto;

pub const HEADER_BYTES: usize = 48;
pub const AUTH_TAG_BYTES: usize = 32;
pub const APPLICATION_PREFIX_BYTES: usize = 32;
pub const NODE_CHANNEL_KIND: u16 = 2;
pub const LAUNCHER_CHANNEL_KIND: u16 = 3;
pub const MAX_PACKET_BYTES: usize = 65_908;
pub const MAX_PAYLOAD_BYTES: usize = 65_828;
pub const MAX_BODY_BYTES: usize = 65_796;
pub const SESSION_CAPACITY: u16 = 256;
pub const STATUS_SESSION_CAPACITY: u16 = 255;
pub const LISTEN_BACKLOG: u16 = 64;
pub const PENDING_HANDSHAKE_CAPACITY: u16 = 64;
pub const QUEUED_RECORD_CAPACITY: u16 = 256;
pub const QUEUED_BYTES_CAPACITY: u32 = 8 * 1024 * 1024;
pub const TICKET_TTL_NS: u64 = 5_000_000_000;
pub const HANDSHAKE_LEG_NS: u64 = 1_000_000_000;
pub const HANDSHAKE_TOTAL_NS: u64 = 5_000_000_000;
pub const CONTROL_DEADLINE_NS: u64 = 5_000_000_000;
pub const LONG_DEADLINE_NS: u64 = 30_000_000_000;
pub const VALID_FLAGS: u32 = 0b111;
pub const HAS_FD: u32 = 1;
pub const RESPONSE_FINAL: u32 = 2;
pub const ERROR_REDACTED: u32 = 4;

pub const CLIENT_HELLO_DOMAIN: &[u8] = b"client-hello\0";
pub const SERVER_CHALLENGE_DOMAIN: &[u8] = b"server-challenge\0";
pub const CLIENT_FINISH_DOMAIN: &[u8] = b"client-finish\0";
pub const SERVER_FINISH_DOMAIN: &[u8] = b"server-finish\0";
pub const PACKET_DOMAIN: &[u8] = b"tetra.ipc.packet.v1\0";
pub const TRANSCRIPT_DOMAIN: &[u8] = b"tetra.ipc.auth.v1\0";
pub const C2S_DOMAIN: &[u8] = b"tetra.ipc.c2s.v1\0";
pub const S2C_DOMAIN: &[u8] = b"tetra.ipc.s2c.v1\0";

pub struct MacInputV1<'a> {
    pub secret_handle: u64,
    pub domain: &'static [u8],
    pub header: &'a [u8],
    pub payload: &'a [u8],
    pub binding: &'a [u8],
    pub tag: &'a [u8; 32],
}

pub trait MacVerifierV1 {
    fn verify(&self, input: MacInputV1<'_>) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedMacV1 {
    _private: (),
}

pub fn verify_mac_v1<V: MacVerifierV1>(
    verifier: &V,
    input: MacInputV1<'_>,
) -> Result<VerifiedMacV1, Reject> {
    if input.secret_handle == 0 || !verifier.verify(input) {
        return Err(Reject::Mac);
    }
    Ok(VerifiedMacV1 { _private: () })
}

#[repr(u16)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum MessageType {
    ClientHello = 1,
    ServerChallenge = 2,
    ClientFinish = 3,
    ServerFinish = 4,
    Request = 5,
    Response = 6,
    Event = 7,
    Cancel = 8,
    Close = 9,
    Error = 10,
}

impl MessageType {
    fn from_u16(value: u16) -> Option<Self> {
        match value {
            1 => Some(Self::ClientHello),
            2 => Some(Self::ServerChallenge),
            3 => Some(Self::ClientFinish),
            4 => Some(Self::ServerFinish),
            5 => Some(Self::Request),
            6 => Some(Self::Response),
            7 => Some(Self::Event),
            8 => Some(Self::Cancel),
            9 => Some(Self::Close),
            10 => Some(Self::Error),
            _ => None,
        }
    }
}

#[repr(u32)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Operation {
    OutboundMessage = 1,
    InboundMessage = 2,
    RouteState = 3,
    LocalStatus = 4,
    RouteResolve = 5,
    OutboundSpawn = 6,
    InboundSpawn = 7,
    SpawnControl = 8,
    OutboundMonitor = 9,
    InboundMonitor = 10,
    MonitorControl = 11,
    LeaseRenew = 12,
    LeaseTerminal = 13,
}

impl Operation {
    fn from_u32(value: u32) -> Option<Self> {
        match value {
            1 => Some(Self::OutboundMessage),
            2 => Some(Self::InboundMessage),
            3 => Some(Self::RouteState),
            4 => Some(Self::LocalStatus),
            5 => Some(Self::RouteResolve),
            6 => Some(Self::OutboundSpawn),
            7 => Some(Self::InboundSpawn),
            8 => Some(Self::SpawnControl),
            9 => Some(Self::OutboundMonitor),
            10 => Some(Self::InboundMonitor),
            11 => Some(Self::MonitorControl),
            12 => Some(Self::LeaseRenew),
            13 => Some(Self::LeaseTerminal),
            _ => None,
        }
    }
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum SessionRole {
    RuntimeOwner = 1,
    LocalStatus = 2,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum TicketState {
    Issued = 1,
    Reserved = 2,
    Consumed = 3,
    Revoked = 4,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum ConnectionState {
    New = 1,
    PeerVerified = 2,
    ChallengeSent = 3,
    Authenticated = 4,
    Draining = 5,
    Closed = 6,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Size,
    Header,
    Flag,
    Deadline,
    Credential,
    PeerBinding,
    Path,
    Ticket,
    Epoch,
    Sequence,
    Request,
    Mac,
    Role,
    Backpressure,
    State,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct WireHeaderV1 {
    pub channel_kind: u16,
    pub message_type: MessageType,
    pub flags: u32,
    pub payload_bytes: u32,
    pub connection_epoch: u64,
    pub sequence: u64,
    pub request_id: u64,
}

impl WireHeaderV1 {
    pub fn parse(raw: &[u8]) -> Result<Self, Reject> {
        if raw.len() != HEADER_BYTES || &raw[0..8] != b"TETRAIPC" {
            return Err(Reject::Header);
        }
        if read_u16(raw, 8)? != 1 || read_u16(raw, 10)? != 48 {
            return Err(Reject::Header);
        }
        let message_type = MessageType::from_u16(read_u16(raw, 14)?)
            .ok_or(Reject::Header)?;
        let flags = read_u32(raw, 16)?;
        if flags & !VALID_FLAGS != 0 {
            return Err(Reject::Flag);
        }
        let payload_bytes = read_u32(raw, 20)?;
        if payload_bytes as usize > MAX_PAYLOAD_BYTES {
            return Err(Reject::Size);
        }
        Ok(Self {
            channel_kind: read_u16(raw, 12)?,
            message_type,
            flags,
            payload_bytes,
            connection_epoch: read_u64(raw, 24)?,
            sequence: read_u64(raw, 32)?,
            request_id: read_u64(raw, 40)?,
        })
    }

    pub fn packet_bytes(self) -> Result<usize, Reject> {
        HEADER_BYTES
            .checked_add(self.payload_bytes as usize)
            .and_then(|value| value.checked_add(AUTH_TAG_BYTES))
            .filter(|value| *value <= MAX_PACKET_BYTES)
            .ok_or(Reject::Size)
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ApplicationPrefixV1 {
    pub operation: Operation,
    pub status_code: u32,
    pub absolute_deadline_ns: u64,
    pub object_handle: u64,
    pub body_bytes: u32,
}

impl ApplicationPrefixV1 {
    pub fn parse(raw: &[u8], payload_bytes: u32) -> Result<Self, Reject> {
        if raw.len() != APPLICATION_PREFIX_BYTES || payload_bytes < 32 {
            return Err(Reject::Size);
        }
        let operation = Operation::from_u32(read_u32(raw, 0)?)
            .ok_or(Reject::Header)?;
        let body_bytes = read_u32(raw, 24)?;
        if read_u32(raw, 28)? != 0 || body_bytes > MAX_BODY_BYTES as u32 ||
            body_bytes != payload_bytes - APPLICATION_PREFIX_BYTES as u32 {
            return Err(Reject::Size);
        }
        Ok(Self {
            operation,
            status_code: read_u32(raw, 4)?,
            absolute_deadline_ns: read_u64(raw, 8)?,
            object_handle: read_u64(raw, 16)?,
            body_bytes,
        })
    }

    pub fn validate_deadline(
        self,
        now_ns: u64,
        maximum_delta_ns: u64,
    ) -> Result<(), Reject> {
        let maximum = now_ns
            .checked_add(maximum_delta_ns)
            .ok_or(Reject::Deadline)?;
        if self.absolute_deadline_ns <= now_ns ||
            self.absolute_deadline_ns > maximum {
            return Err(Reject::Deadline);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CredentialsV1 {
    pub uid: u32,
    pub gid: u32,
    pub pid: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerIdentityV1 {
    pub credentials: CredentialsV1,
    pub starttime: u64,
    pub process_epoch: [u8; 16],
    pub executable_sha256: [u8; 32],
    pub binding_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerObservationV1 {
    pub credentials_cmsg_count: u8,
    pub credentials: CredentialsV1,
    pub peercred: CredentialsV1,
    pub pidfd_live: bool,
    pub starttime: u64,
    pub process_epoch: [u8; 16],
    pub executable_sha256: [u8; 32],
    pub binding_digest: [u8; 32],
}

impl PeerObservationV1 {
    pub fn validate(self, expected: PeerIdentityV1) -> Result<(), Reject> {
        if self.credentials_cmsg_count != 1 ||
            self.credentials != expected.credentials ||
            self.peercred != expected.credentials {
            return Err(Reject::Credential);
        }
        if !self.pidfd_live || self.starttime != expected.starttime ||
            self.process_epoch != expected.process_epoch ||
            self.executable_sha256 != expected.executable_sha256 ||
            self.binding_digest != expected.binding_digest {
            return Err(Reject::PeerBinding);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimePathObservationV1 {
    pub directory_owner_uid: u32,
    pub directory_mode: u16,
    pub directory_chain_nofollow: bool,
    pub socket_owner_uid: u32,
    pub socket_mode: u16,
    pub socket_is_unix_seqpacket: bool,
    pub socket_is_symlink: bool,
}

impl RuntimePathObservationV1 {
    pub fn validate(self, caller_uid: u32) -> Result<(), Reject> {
        if self.directory_owner_uid != caller_uid || self.directory_mode != 0o700 ||
            !self.directory_chain_nofollow || self.socket_owner_uid != caller_uid ||
            self.socket_mode != 0o600 || !self.socket_is_unix_seqpacket ||
            self.socket_is_symlink {
            return Err(Reject::Path);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RegisteredSocketV1 {
    pub device: u64,
    pub inode: u64,
    pub owner_uid: u32,
    pub mode: u16,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ExistingSocketV1 {
    pub device: u64,
    pub inode: u64,
    pub owner_uid: u32,
    pub mode: u16,
    pub is_unix_socket: bool,
    pub is_symlink: bool,
}

pub fn may_unlink_existing_socket(
    registered: RegisteredSocketV1,
    existing: ExistingSocketV1,
) -> bool {
    existing.device == registered.device
        && existing.inode == registered.inode
        && existing.owner_uid == registered.owner_uid
        && existing.mode == registered.mode
        && existing.mode == 0o600
        && existing.is_unix_socket
        && !existing.is_symlink
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct LauncherTicketAuthorityV1 {
    pub ticket_id: [u8; 16],
    pub secret_handle: u64,
    pub local_process_epoch: [u8; 16],
    pub expected_peer_process_epoch: [u8; 16],
    pub protocol_digest: [u8; 32],
    pub expected_peer_binding_digest: [u8; 32],
    pub issued_mono_ns: u64,
    pub expires_mono_ns: u64,
    pub state: TicketState,
}

impl LauncherTicketAuthorityV1 {
    pub fn validate(self, now_ns: u64) -> Result<(), Reject> {
        let ttl = self
            .expires_mono_ns
            .checked_sub(self.issued_mono_ns)
            .ok_or(Reject::Ticket)?;
        if self.secret_handle == 0 || self.ticket_id == [0; 16] ||
            self.local_process_epoch == [0; 16] ||
            self.expected_peer_process_epoch == [0; 16] || ttl > TICKET_TTL_NS ||
            now_ns < self.issued_mono_ns || now_ns >= self.expires_mono_ns ||
            self.state != TicketState::Issued {
            return Err(Reject::Ticket);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ClientHelloV1 {
    pub client_nonce: [u8; 32],
    pub protocol_digest: [u8; 32],
    pub client_process_epoch: [u8; 16],
    pub ticket_id: [u8; 16],
}

impl ClientHelloV1 {
    pub fn parse(raw: &[u8]) -> Result<Self, Reject> {
        if raw.len() != 96 {
            return Err(Reject::Size);
        }
        Ok(Self {
            client_nonce: read_array(raw, 0)?,
            protocol_digest: read_array(raw, 32)?,
            client_process_epoch: read_array(raw, 64)?,
            ticket_id: read_array(raw, 80)?,
        })
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct HandshakeMachineV1 {
    pub connection_state: ConnectionState,
    pub ticket_state: TicketState,
    pub expected_sequence: u64,
    pub connection_epoch: u64,
}

impl HandshakeMachineV1 {
    pub const fn new() -> Self {
        Self {
            connection_state: ConnectionState::New,
            ticket_state: TicketState::Issued,
            expected_sequence: 1,
            connection_epoch: 0,
        }
    }

    pub fn accept_client_hello(
        &mut self,
        header: WireHeaderV1,
        hello: ClientHelloV1,
        ticket: LauncherTicketAuthorityV1,
        peer: PeerObservationV1,
        expected_peer: PeerIdentityV1,
        now_ns: u64,
        _verified_mac: VerifiedMacV1,
    ) -> Result<(), Reject> {
        if self.connection_state != ConnectionState::New ||
            self.ticket_state != TicketState::Issued {
            return Err(Reject::State);
        }
        ticket.validate(now_ns)?;
        peer.validate(expected_peer)?;
        if header.channel_kind != NODE_CHANNEL_KIND ||
            header.message_type != MessageType::ClientHello || header.flags != 0 ||
            header.payload_bytes != 96 || header.connection_epoch != 0 ||
            header.sequence != 1 || header.request_id != 0 {
            return Err(Reject::Header);
        }
        if hello.client_nonce == [0; 32] || hello.ticket_id != ticket.ticket_id ||
            hello.protocol_digest != ticket.protocol_digest ||
            hello.client_process_epoch != ticket.expected_peer_process_epoch {
            return Err(Reject::Ticket);
        }
        self.connection_state = ConnectionState::PeerVerified;
        self.ticket_state = TicketState::Reserved;
        self.expected_sequence = 2;
        Ok(())
    }

    pub fn publish_challenge(&mut self, connection_epoch: u64) -> Result<(), Reject> {
        if self.connection_state != ConnectionState::PeerVerified || connection_epoch == 0 {
            return Err(Reject::Epoch);
        }
        self.connection_state = ConnectionState::ChallengeSent;
        self.connection_epoch = connection_epoch;
        Ok(())
    }

    pub fn accept_client_finish(
        &mut self,
        header: WireHeaderV1,
        expected_transcript: [u8; 32],
        observed_transcript: [u8; 32],
        expected_peer_binding: [u8; 32],
        observed_peer_binding: [u8; 32],
        _verified_mac: VerifiedMacV1,
    ) -> Result<(), Reject> {
        if self.connection_state != ConnectionState::ChallengeSent ||
            self.ticket_state != TicketState::Reserved {
            return Err(Reject::State);
        }
        if header.channel_kind != NODE_CHANNEL_KIND ||
            header.message_type != MessageType::ClientFinish || header.flags != 0 ||
            header.payload_bytes != 64 || header.connection_epoch != self.connection_epoch ||
            header.sequence != 2 || header.request_id != 0 {
            return Err(Reject::Header);
        }
        if expected_transcript != observed_transcript ||
            expected_peer_binding != observed_peer_binding {
            return Err(Reject::PeerBinding);
        }
        self.connection_state = ConnectionState::Authenticated;
        self.ticket_state = TicketState::Consumed;
        self.expected_sequence = 3;
        Ok(())
    }

    pub fn revoke(&mut self) {
        if self.ticket_state == TicketState::Issued ||
            self.ticket_state == TicketState::Reserved {
            self.ticket_state = TicketState::Revoked;
        }
        self.connection_state = ConnectionState::Closed;
    }
}

impl Default for HandshakeMachineV1 {
    fn default() -> Self {
        Self::new()
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SessionAdmissionV1 {
    pub runtime_owner_bound: bool,
    pub status_sessions: u16,
    pub pending_handshakes: u16,
    pub listen_backlog: u16,
}

impl SessionAdmissionV1 {
    pub const fn new() -> Self {
        Self {
            runtime_owner_bound: false,
            status_sessions: 0,
            pending_handshakes: 0,
            listen_backlog: 0,
        }
    }

    pub fn reserve(&mut self, role: SessionRole) -> Result<(), Reject> {
        let owner_count = if self.runtime_owner_bound { 1 } else { 0 };
        let total = self.status_sessions + owner_count;
        if total >= SESSION_CAPACITY {
            return Err(Reject::Backpressure);
        }
        match role {
            SessionRole::RuntimeOwner if self.runtime_owner_bound => Err(Reject::Role),
            SessionRole::RuntimeOwner => {
                self.runtime_owner_bound = true;
                Ok(())
            }
            SessionRole::LocalStatus if self.status_sessions >= STATUS_SESSION_CAPACITY => {
                Err(Reject::Backpressure)
            }
            SessionRole::LocalStatus => {
                self.status_sessions += 1;
                Ok(())
            }
        }
    }

    pub fn reserve_handshake(&mut self) -> Result<(), Reject> {
        if self.pending_handshakes >= PENDING_HANDSHAKE_CAPACITY ||
            self.listen_backlog >= LISTEN_BACKLOG {
            return Err(Reject::Backpressure);
        }
        self.pending_handshakes += 1;
        self.listen_backlog += 1;
        Ok(())
    }
}

impl Default for SessionAdmissionV1 {
    fn default() -> Self {
        Self::new()
    }
}

pub fn validate_role_operation(
    role: SessionRole,
    operation: Operation,
) -> Result<(), Reject> {
    match (role, operation) {
        (SessionRole::LocalStatus, Operation::LocalStatus) => Ok(()),
        (SessionRole::LocalStatus, _) => Err(Reject::Role),
        (SessionRole::RuntimeOwner, Operation::LocalStatus) => Err(Reject::Role),
        (SessionRole::RuntimeOwner, _) => Ok(()),
    }
}

fn read_u16(raw: &[u8], offset: usize) -> Result<u16, Reject> {
    let bytes: [u8; 2] = raw
        .get(offset..offset + 2)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u16::from_be_bytes(bytes))
}

fn read_u32(raw: &[u8], offset: usize) -> Result<u32, Reject> {
    let bytes: [u8; 4] = raw
        .get(offset..offset + 4)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u32::from_be_bytes(bytes))
}

fn read_u64(raw: &[u8], offset: usize) -> Result<u64, Reject> {
    let bytes: [u8; 8] = raw
        .get(offset..offset + 8)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u64::from_be_bytes(bytes))
}

fn read_array<const N: usize>(raw: &[u8], offset: usize) -> Result<[u8; N], Reject> {
    raw.get(offset..offset + N)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)
}
