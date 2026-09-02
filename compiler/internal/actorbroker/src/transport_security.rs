use crate::locked_signer::{
    ED25519_SCHEME, TLS_AES_128_GCM_SHA256, TLS_AES_256_GCM_SHA384,
    TLS_CHACHA20_POLY1305_SHA256,
};

pub const TLS_1_3_VERSION: u16 = 0x0304;
pub const ACTOR_NETWORK_BUDGET_BYTES: u64 = 268_435_456;
pub const RUNTIME_HANDLE_FOUR: u32 = 4;
pub const RUNTIME_ROW_ORDINAL_THREE: u32 = 3;
pub const ACTOR_DISTRIBUTION_KIND: u32 = 24;
pub const REVOCATION_MAX_VALIDITY_SECONDS: u64 = 24 * 60 * 60;

pub const RUNTIME_REGISTRY_SCHEMA_DIGEST: [u8; 32] = [
    0xc8, 0x46, 0x93, 0x9b, 0x17, 0x00, 0x00, 0x3f,
    0x07, 0x30, 0xee, 0xb9, 0xba, 0xf1, 0xa4, 0xdb,
    0x15, 0xeb, 0xae, 0xfa, 0x50, 0x50, 0xea, 0xba,
    0x4d, 0xa3, 0x51, 0x95, 0x23, 0xa2, 0x69, 0x97,
];
pub const ACTOR_DISTRIBUTION_DIGEST: [u8; 32] = [
    0x5d, 0x8e, 0x28, 0x6e, 0xd8, 0xf5, 0x54, 0x08,
    0x7e, 0x17, 0xdf, 0x09, 0x61, 0xd7, 0x36, 0x54,
    0x3e, 0x05, 0x12, 0x6d, 0xda, 0x8d, 0x37, 0x0e,
    0x48, 0x0b, 0x87, 0x6b, 0xb0, 0x0c, 0x7e, 0x0f,
];

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Profile,
    Certificate,
    Uuid,
    San,
    Identity,
    Endpoint,
    Initiator,
    Role,
    Exporter,
    Digest,
    Duplicate,
    Session,
    Revocation,
    Version,
    Expired,
    RuntimeHandle,
    Budget,
    State,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum PeerRoleV1 {
    Control = 1,
    Data = 2,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SignedEndpointV1 {
    pub address: [u8; 16],
    pub port: u16,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct TlsProfileV1 {
    pub protocol_version: u16,
    pub suite: u16,
    pub signature_scheme: u16,
    pub certificate_count: u8,
    pub root_certificate_sent: bool,
    pub plaintext: bool,
    pub zero_rtt: bool,
    pub replayed_handshake: bool,
}

impl TlsProfileV1 {
    pub fn validate(self) -> Result<(), Reject> {
        let suite_ok = matches!(
            self.suite,
            TLS_AES_128_GCM_SHA256 |
                TLS_AES_256_GCM_SHA384 |
                TLS_CHACHA20_POLY1305_SHA256
        );
        if self.protocol_version != TLS_1_3_VERSION || !suite_ok ||
            self.signature_scheme != ED25519_SCHEME || self.certificate_count != 2 ||
            self.root_certificate_sent || self.plaintext || self.zero_rtt ||
            self.replayed_handshake {
            return Err(Reject::Profile);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerCertificateIdentityV1 {
    pub cluster_uuid: [u8; 16],
    pub san_uuid_ascii: [u8; 36],
    pub node_id: u32,
    pub san_node_ascii: [u8; 10],
    pub san_node_ascii_bytes: u8,
    pub node_epoch: u64,
    pub sole_uri_san: bool,
    pub leaf_spki_digest: [u8; 32],
}

impl PeerCertificateIdentityV1 {
    pub fn validate(self) -> Result<(), Reject> {
        if parse_canonical_uuid_v4(&self.san_uuid_ascii)? != self.cluster_uuid {
            return Err(Reject::Uuid);
        }
        if self.node_id == 0 || self.node_epoch == 0 || !self.sole_uri_san ||
            self.leaf_spki_digest == [0; 32] {
            return Err(Reject::Identity);
        }
        let bytes = self.san_node_ascii_bytes as usize;
        if bytes == 0 || bytes > self.san_node_ascii.len() ||
            self.san_node_ascii[bytes..].iter().any(|byte| *byte != 0) ||
            !canonical_u32_ascii(&self.san_node_ascii[..bytes], self.node_id) {
            return Err(Reject::San);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerHandshakeV1 {
    pub profile: TlsProfileV1,
    pub certificate: PeerCertificateIdentityV1,
    pub role: PeerRoleV1,
    pub initiated_by_local: bool,
    pub destination: SignedEndpointV1,
    pub exporter_digest: [u8; 32],
    pub membership_digest: [u8; 32],
    pub route_digest: [u8; 32],
    pub actor_wire_digest: [u8; 32],
    pub view_sequence: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ExpectedPeerV1 {
    pub cluster_uuid: [u8; 16],
    pub local_node_id: u32,
    pub local_node_epoch: u64,
    pub peer_node_id: u32,
    pub peer_node_epoch: u64,
    pub peer_leaf_spki_digest: [u8; 32],
    pub local_control_endpoint: SignedEndpointV1,
    pub local_data_endpoint: SignedEndpointV1,
    pub peer_control_endpoint: SignedEndpointV1,
    pub peer_data_endpoint: SignedEndpointV1,
    pub membership_digest: [u8; 32],
    pub route_digest: [u8; 32],
    pub actor_wire_digest: [u8; 32],
    pub view_sequence: u64,
}

pub trait PeerCertificateVerifierV1 {
    fn verify_chain_and_san(
        &self,
        certificate: PeerCertificateIdentityV1,
        profile: TlsProfileV1,
    ) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedPeerHandshakeV1 {
    role: PeerRoleV1,
    peer_node_id: u32,
    peer_node_epoch: u64,
    view_sequence: u64,
}

pub fn verify_peer_handshake_v1<V: PeerCertificateVerifierV1>(
    verifier: &V,
    handshake: PeerHandshakeV1,
    expected: ExpectedPeerV1,
) -> Result<VerifiedPeerHandshakeV1, Reject> {
    handshake.profile.validate()?;
    handshake.certificate.validate()?;
    if !verifier.verify_chain_and_san(handshake.certificate, handshake.profile) {
        return Err(Reject::Certificate);
    }
    if handshake.certificate.cluster_uuid != expected.cluster_uuid ||
        handshake.certificate.node_id != expected.peer_node_id ||
        handshake.certificate.node_epoch != expected.peer_node_epoch ||
        handshake.certificate.leaf_spki_digest != expected.peer_leaf_spki_digest {
        return Err(Reject::Identity);
    }
    let local_tuple = (expected.local_node_id, expected.local_node_epoch);
    let peer_tuple = (expected.peer_node_id, expected.peer_node_epoch);
    if local_tuple == peer_tuple {
        return Err(Reject::Identity);
    }
    let local_is_smaller = local_tuple < peer_tuple;
    let expected_local_initiator = match handshake.role {
        PeerRoleV1::Control => local_is_smaller,
        PeerRoleV1::Data => !local_is_smaller,
    };
    if handshake.initiated_by_local != expected_local_initiator {
        return Err(Reject::Initiator);
    }
    let expected_endpoint = match (handshake.initiated_by_local, handshake.role) {
        (true, PeerRoleV1::Control) => expected.peer_control_endpoint,
        (true, PeerRoleV1::Data) => expected.peer_data_endpoint,
        (false, PeerRoleV1::Control) => expected.local_control_endpoint,
        (false, PeerRoleV1::Data) => expected.local_data_endpoint,
    };
    if handshake.destination != expected_endpoint {
        return Err(Reject::Endpoint);
    }
    if handshake.exporter_digest == [0; 32] {
        return Err(Reject::Exporter);
    }
    if handshake.membership_digest != expected.membership_digest ||
        handshake.route_digest != expected.route_digest ||
        handshake.actor_wire_digest != expected.actor_wire_digest ||
        handshake.view_sequence != expected.view_sequence || handshake.view_sequence == 0 {
        return Err(Reject::Digest);
    }
    Ok(VerifiedPeerHandshakeV1 {
        role: handshake.role,
        peer_node_id: expected.peer_node_id,
        peer_node_epoch: expected.peer_node_epoch,
        view_sequence: expected.view_sequence,
    })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SessionHandleV1 {
    pub value: u64,
    pub generation: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerRoleSessionsV1 {
    pub control: Option<SessionHandleV1>,
    pub data: Option<SessionHandleV1>,
    pub peer_node_id: u32,
    pub peer_node_epoch: u64,
    pub outage_generation: u64,
}

impl PeerRoleSessionsV1 {
    pub const fn new(peer_node_id: u32, peer_node_epoch: u64) -> Self {
        Self {
            control: None,
            data: None,
            peer_node_id,
            peer_node_epoch,
            outage_generation: 0,
        }
    }

    pub fn admit(
        &mut self,
        verified: VerifiedPeerHandshakeV1,
        handle: SessionHandleV1,
        old_fd_detached: bool,
        old_reactor_empty: bool,
        old_closed_or_revoked: bool,
    ) -> Result<(), Reject> {
        if handle.value == 0 || handle.generation == 0 ||
            verified.peer_node_id != self.peer_node_id ||
            verified.peer_node_epoch != self.peer_node_epoch || verified.view_sequence == 0 {
            return Err(Reject::Session);
        }
        let slot = match verified.role {
            PeerRoleV1::Control => &mut self.control,
            PeerRoleV1::Data => &mut self.data,
        };
        if slot.is_some() &&
            (!old_fd_detached || !old_reactor_empty || !old_closed_or_revoked) {
            return Err(Reject::Duplicate);
        }
        *slot = Some(handle);
        Ok(())
    }

    pub fn teardown(&mut self) -> Result<Option<SessionTeardownV1>, Reject> {
        if self.control.is_none() && self.data.is_none() {
            return Ok(None);
        }
        let outage_generation = self
            .outage_generation
            .checked_add(1)
            .ok_or(Reject::Version)?;
        self.control = None;
        self.data = None;
        self.outage_generation = outage_generation;
        Ok(Some(SessionTeardownV1 {
            peer_node_id: self.peer_node_id,
            peer_node_epoch: self.peer_node_epoch,
            outage_generation,
        }))
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SessionTeardownV1 {
    pub peer_node_id: u32,
    pub peer_node_epoch: u64,
    pub outage_generation: u64,
}

pub trait RevocationVerifierV1 {
    fn verify(&self, candidate: RevocationCandidateV1) -> bool;
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RevocationCandidateV1 {
    pub authority_epoch: u64,
    pub version: u64,
    pub digest: [u8; 32],
    pub bootstrap_digest: [u8; 32],
    pub valid_from_s: u64,
    pub valid_until_s: u64,
    pub encoded_bytes: u32,
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedRevocationV1 {
    candidate: RevocationCandidateV1,
}

pub fn verify_revocation_v1<V: RevocationVerifierV1>(
    verifier: &V,
    candidate: RevocationCandidateV1,
    now_wall_s: u64,
) -> Result<VerifiedRevocationV1, Reject> {
    let validity = candidate
        .valid_until_s
        .checked_sub(candidate.valid_from_s)
        .ok_or(Reject::Expired)?;
    if candidate.authority_epoch == 0 || candidate.version == 0 ||
        candidate.digest == [0; 32] || candidate.bootstrap_digest == [0; 32] ||
        candidate.encoded_bytes > 65_536 || validity > REVOCATION_MAX_VALIDITY_SECONDS ||
        now_wall_s < candidate.valid_from_s || now_wall_s >= candidate.valid_until_s ||
        !verifier.verify(candidate) {
        return Err(Reject::Revocation);
    }
    Ok(VerifiedRevocationV1 { candidate })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RevocationStateV1 {
    pub authority_epoch: u64,
    pub version: u64,
    pub digest: [u8; 32],
    pub bootstrap_digest: [u8; 32],
    pub valid_until_s: u64,
    pub ready: bool,
}

impl RevocationStateV1 {
    pub fn install(
        &mut self,
        verified: VerifiedRevocationV1,
    ) -> Result<RevocationInstallV1, Reject> {
        let candidate = verified.candidate;
        if candidate.authority_epoch != self.authority_epoch ||
            candidate.bootstrap_digest != self.bootstrap_digest ||
            candidate.version < self.version ||
            (candidate.version == self.version && candidate.digest != self.digest) {
            return Err(Reject::Version);
        }
        if candidate.version == self.version {
            return Ok(RevocationInstallV1::Identical);
        }
        self.version = candidate.version;
        self.digest = candidate.digest;
        self.valid_until_s = candidate.valid_until_s;
        self.ready = true;
        Ok(RevocationInstallV1::HigherCloseSessions)
    }

    pub fn apply_expiry(&mut self, now_wall_s: u64) -> bool {
        if self.ready && now_wall_s >= self.valid_until_s {
            self.ready = false;
            return true;
        }
        false
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum RevocationInstallV1 {
    Identical,
    HigherCloseSessions,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum RuntimeHandleStateV1 {
    Free = 0,
    Initializing = 1,
    Active = 2,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimeHandleFourObservationV1 {
    pub handle: u32,
    pub ordinal: u32,
    pub kind: u32,
    pub state: RuntimeHandleStateV1,
    pub generation: u32,
    pub process_pair: [u8; 16],
    pub registry_schema_digest: [u8; 32],
    pub selected_union_digest: [u8; 32],
    pub budget_bytes: u64,
    pub broker_bytes_charged_to_runtime: bool,
}

#[derive(Debug, Eq, PartialEq)]
pub struct PreparedRuntimeHandleFourV1 {
    generation: u32,
    process_pair: [u8; 16],
}

pub fn prepare_runtime_handle_four_v1(
    observation: RuntimeHandleFourObservationV1,
) -> Result<PreparedRuntimeHandleFourV1, Reject> {
    if observation.handle != RUNTIME_HANDLE_FOUR ||
        observation.ordinal != RUNTIME_ROW_ORDINAL_THREE ||
        observation.kind != ACTOR_DISTRIBUTION_KIND ||
        observation.state != RuntimeHandleStateV1::Free || observation.generation == 0 ||
        observation.process_pair == [0; 16] ||
        observation.registry_schema_digest != RUNTIME_REGISTRY_SCHEMA_DIGEST ||
        observation.selected_union_digest != ACTOR_DISTRIBUTION_DIGEST {
        return Err(Reject::RuntimeHandle);
    }
    if observation.budget_bytes != ACTOR_NETWORK_BUDGET_BYTES ||
        observation.broker_bytes_charged_to_runtime {
        return Err(Reject::Budget);
    }
    Ok(PreparedRuntimeHandleFourV1 {
        generation: observation.generation,
        process_pair: observation.process_pair,
    })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimeHandleFourV1 {
    pub state: RuntimeHandleStateV1,
    pub generation: u32,
    pub process_pair: [u8; 16],
    pub selected_union_digest: [u8; 32],
}

impl RuntimeHandleFourV1 {
    pub const fn free() -> Self {
        Self {
            state: RuntimeHandleStateV1::Free,
            generation: 0,
            process_pair: [0; 16],
            selected_union_digest: [0; 32],
        }
    }

    pub fn activate(
        &mut self,
        prepared: PreparedRuntimeHandleFourV1,
    ) -> Result<(), Reject> {
        if self.state != RuntimeHandleStateV1::Free {
            return Err(Reject::State);
        }
        self.state = RuntimeHandleStateV1::Initializing;
        self.generation = prepared.generation;
        self.process_pair = prepared.process_pair;
        self.selected_union_digest = ACTOR_DISTRIBUTION_DIGEST;
        self.state = RuntimeHandleStateV1::Active;
        Ok(())
    }
}

pub fn parse_canonical_uuid_v4(ascii: &[u8; 36]) -> Result<[u8; 16], Reject> {
    if ascii[8] != b'-' || ascii[13] != b'-' || ascii[18] != b'-' ||
        ascii[23] != b'-' {
        return Err(Reject::Uuid);
    }
    let mut raw = [0u8; 16];
    let mut source = 0usize;
    let mut target = 0usize;
    while target < 16 {
        if matches!(source, 8 | 13 | 18 | 23) {
            source += 1;
        }
        let high = lowercase_hex(ascii[source])?;
        let low = lowercase_hex(ascii[source + 1])?;
        raw[target] = high << 4 | low;
        source += 2;
        target += 1;
    }
    if raw == [0; 16] || raw[6] >> 4 != 4 || raw[8] & 0xc0 != 0x80 {
        return Err(Reject::Uuid);
    }
    Ok(raw)
}

fn lowercase_hex(value: u8) -> Result<u8, Reject> {
    match value {
        b'0'..=b'9' => Ok(value - b'0'),
        b'a'..=b'f' => Ok(value - b'a' + 10),
        _ => Err(Reject::Uuid),
    }
}

fn canonical_u32_ascii(raw: &[u8], expected: u32) -> bool {
    if raw.is_empty() || (raw.len() > 1 && raw[0] == b'0') {
        return false;
    }
    let mut value = 0u32;
    for byte in raw {
        if !byte.is_ascii_digit() {
            return false;
        }
        value = match value
            .checked_mul(10)
            .and_then(|item| item.checked_add((byte - b'0') as u32)) {
            Some(item) => item,
            None => return false,
        };
    }
    value == expected
}
