use core::convert::TryInto;

pub const TD_005_D_DIGEST: [u8; 32] = [
    0x5d, 0x8e, 0x28, 0x6e, 0xd8, 0xf5, 0x54, 0x08,
    0x7e, 0x17, 0xdf, 0x09, 0x61, 0xd7, 0x36, 0x54,
    0x3e, 0x05, 0x12, 0x6d, 0xda, 0x8d, 0x37, 0x0e,
    0x48, 0x0b, 0x87, 0x6b, 0xb0, 0x0c, 0x7e, 0x0f,
];
pub const AUTHORITY_BUNDLE_HEADER_BYTES: usize = 256;
pub const MAX_AUTHORITY_BUNDLE_BYTES: usize = 3_211_808;
pub const MAX_AUTHORITY_SECTION_JCS_BYTES: usize = 1_048_576;
pub const MAX_NODES: usize = 1_024;
pub const MAX_APPLICATION_ROUTES: u32 = 131_071;
pub const ROUTE_LOOKUP_BUCKETS: u32 = 262_144;
pub const HEARTBEAT_INTERVAL_NS: u64 = 2_000_000_000;
pub const SUSPECT_AFTER_NS: u64 = 6_000_000_000;
pub const DOWN_AFTER_NS: u64 = 10_000_000_000;
pub const DRAIN_AFTER_NS: u64 = 30_000_000_000;
pub const MAX_DOCUMENT_VALIDITY_SECONDS: u64 = 24 * 60 * 60;

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Size,
    Header,
    Seal,
    Signature,
    Schema,
    Version,
    BundleLink,
    LocalRow,
    Identity,
    Endpoint,
    Capacity,
    Epoch,
    Heartbeat,
    Deadline,
    Route,
    Process,
    Sequence,
    State,
}

#[repr(u16)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum MembershipStatus {
    Active = 1,
    Draining = 2,
}

#[repr(u16)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum NodeState {
    Free = 0,
    Installing = 1,
    Connecting = 2,
    Active = 3,
    Draining = 4,
    Suspect = 5,
    Down = 6,
    Revoked = 7,
    Retired = 8,
}

#[repr(u16)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum RouteState {
    Free = 0,
    Installing = 1,
    Live = 2,
    Draining = 3,
    Down = 4,
    Revoked = 5,
    Retired = 6,
}

#[repr(u32)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum RouteEventKind {
    Active = 1,
    Draining = 2,
    Down = 3,
    Revoked = 4,
}

#[repr(u32)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum NodeDownReason {
    None = 0,
    HeartbeatTimeout = 1,
    ControlLoss = 2,
    SelfNodeDown = 3,
    SignedDrain = 4,
    MembershipRemoved = 5,
    Revocation = 6,
    Protocol = 7,
    BrokerSessionLoss = 8,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum BundleSectionKind {
    Authority = 1,
    Membership = 2,
    Route = 3,
    Revocation = 4,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct BundleSectionDescriptorV1 {
    pub offset: u32,
    pub bytes: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct AuthorityBundleHeaderV1 {
    pub total_bytes: u64,
    pub sections: [BundleSectionDescriptorV1; 4],
    pub authority_digest: [u8; 32],
    pub membership_digest: [u8; 32],
    pub route_digest: [u8; 32],
    pub revocation_digest: [u8; 32],
    pub profile_digest: [u8; 32],
    pub bundle_generation: u64,
    pub bootstrap_digest: [u8; 32],
}

impl AuthorityBundleHeaderV1 {
    pub fn parse(raw: &[u8]) -> Result<Self, Reject> {
        if raw.len() < AUTHORITY_BUNDLE_HEADER_BYTES ||
            raw.len() > MAX_AUTHORITY_BUNDLE_BYTES ||
            &raw[0..8] != b"T4AUTH01" || read_u16(raw, 8)? != 1 ||
            read_u16(raw, 10)? != AUTHORITY_BUNDLE_HEADER_BYTES as u16 ||
            read_u32(raw, 12)? != 0 {
            return Err(Reject::Header);
        }
        let total_bytes = read_u64(raw, 16)?;
        if total_bytes as usize != raw.len() {
            return Err(Reject::Size);
        }
        let sections = [
            section_descriptor(raw, 24)?,
            section_descriptor(raw, 32)?,
            section_descriptor(raw, 40)?,
            section_descriptor(raw, 48)?,
        ];
        validate_sections(raw, &sections)?;
        let header = Self {
            total_bytes,
            sections,
            authority_digest: read_array(raw, 56)?,
            membership_digest: read_array(raw, 88)?,
            route_digest: read_array(raw, 120)?,
            revocation_digest: read_array(raw, 152)?,
            profile_digest: read_array(raw, 184)?,
            bundle_generation: read_u64(raw, 216)?,
            bootstrap_digest: read_array(raw, 224)?,
        };
        if header.authority_digest == [0; 32] ||
            header.membership_digest == [0; 32] ||
            header.route_digest == [0; 32] ||
            header.revocation_digest == [0; 32] ||
            header.profile_digest == [0; 32] ||
            header.bootstrap_digest == [0; 32] || header.bundle_generation == 0 {
            return Err(Reject::Header);
        }
        Ok(header)
    }
}

pub struct BundleSectionV1<'a> {
    pub kind: BundleSectionKind,
    pub digest: [u8; 32],
    pub jcs: &'a [u8],
    pub signature: &'a [u8; 64],
}

pub trait BundleVerifierV1 {
    fn verify_seal(&self, exact_size: usize) -> bool;
    fn verify_section(
        &self,
        section: BundleSectionV1<'_>,
        bootstrap_digest: [u8; 32],
    ) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedAuthorityBundleV1 {
    header: AuthorityBundleHeaderV1,
}

impl VerifiedAuthorityBundleV1 {
    pub fn header(&self) -> AuthorityBundleHeaderV1 {
        self.header
    }
}

pub fn verify_authority_bundle_v1<V: BundleVerifierV1>(
    verifier: &V,
    raw: &[u8],
) -> Result<VerifiedAuthorityBundleV1, Reject> {
    let header = AuthorityBundleHeaderV1::parse(raw)?;
    if !verifier.verify_seal(raw.len()) {
        return Err(Reject::Seal);
    }
    let kinds = [
        BundleSectionKind::Authority,
        BundleSectionKind::Membership,
        BundleSectionKind::Route,
        BundleSectionKind::Revocation,
    ];
    let digests = [
        header.authority_digest,
        header.membership_digest,
        header.route_digest,
        header.revocation_digest,
    ];
    for index in 0..4 {
        let (jcs, signature) = section_parts(raw, header.sections[index])?;
        let section = BundleSectionV1 {
            kind: kinds[index],
            digest: digests[index],
            jcs,
            signature,
        };
        if !verifier.verify_section(section, header.bootstrap_digest) {
            return Err(Reject::Signature);
        }
    }
    Ok(VerifiedAuthorityBundleV1 { header })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct MembershipRowV1 {
    pub node_id: u32,
    pub node_epoch: u64,
    pub status: MembershipStatus,
    pub leaf_spki_digest: [u8; 32],
    pub capability_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RouteRowV1 {
    pub node_id: u32,
    pub node_epoch: u64,
    pub address: [u8; 16],
    pub control_port: u16,
    pub data_port: u16,
    pub leaf_spki_digest: [u8; 32],
    pub capability_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ExistingRouteIdentityV1 {
    pub cluster_digest: [u8; 16],
    pub node_id: u32,
    pub node_epoch: u64,
    pub route_identity_digest: [u8; 32],
    pub leaf_spki_digest: [u8; 32],
    pub capability_digest: [u8; 32],
}

#[derive(Clone, Copy)]
pub struct AuthorityCandidateDataV1<'a> {
    pub authority_epoch: u64,
    pub membership_version: u64,
    pub route_version: u64,
    pub revocation_version: u64,
    pub membership_valid_from_s: u64,
    pub membership_valid_until_s: u64,
    pub now_wall_s: u64,
    pub local_node_id: u32,
    pub local_node_epoch: u64,
    pub cluster_digest: [u8; 16],
    pub membership_rows: &'a [MembershipRowV1],
    pub route_rows: &'a [RouteRowV1],
}

pub trait CandidateSemanticVerifierV1 {
    fn verify_candidate(
        &self,
        header: AuthorityBundleHeaderV1,
        candidate: AuthorityCandidateDataV1<'_>,
    ) -> bool;
}

pub struct VerifiedAuthorityCandidateV1<'a> {
    header: AuthorityBundleHeaderV1,
    data: AuthorityCandidateDataV1<'a>,
}

pub fn verify_authority_candidate_v1<'a, V: CandidateSemanticVerifierV1>(
    verifier: &V,
    bundle: VerifiedAuthorityBundleV1,
    data: AuthorityCandidateDataV1<'a>,
) -> Result<VerifiedAuthorityCandidateV1<'a>, Reject> {
    let header = bundle.header;
    if !verifier.verify_candidate(header, data) {
        return Err(Reject::Schema);
    }
    Ok(VerifiedAuthorityCandidateV1 { header, data })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct AuthorityInstallStateV1 {
    pub active: bool,
    pub bundle_generation: u64,
    pub view_sequence: u64,
    pub authority_epoch: u64,
    pub membership_version: u64,
    pub route_version: u64,
    pub revocation_version: u64,
    pub authority_digest: [u8; 32],
    pub membership_digest: [u8; 32],
    pub route_digest: [u8; 32],
    pub revocation_digest: [u8; 32],
    pub bootstrap_digest: [u8; 32],
    pub profile_digest: [u8; 32],
    pub local_leaf_spki_digest: [u8; 32],
    pub credential_membership_floor: u64,
}

impl AuthorityInstallStateV1 {
    pub const fn new(
        bootstrap_digest: [u8; 32],
        profile_digest: [u8; 32],
        local_leaf_spki_digest: [u8; 32],
        credential_membership_floor: u64,
    ) -> Self {
        Self {
            active: false,
            bundle_generation: 0,
            view_sequence: 0,
            authority_epoch: 0,
            membership_version: 0,
            route_version: 0,
            revocation_version: 0,
            authority_digest: [0; 32],
            membership_digest: [0; 32],
            route_digest: [0; 32],
            revocation_digest: [0; 32],
            bootstrap_digest,
            profile_digest,
            local_leaf_spki_digest,
            credential_membership_floor,
        }
    }

    pub fn prepare_install<'a>(
        &self,
        candidate: VerifiedAuthorityCandidateV1<'a>,
        existing_routes: &[ExistingRouteIdentityV1],
    ) -> Result<PreparedAuthorityInstallV1, Reject> {
        let header = candidate.header;
        let data = candidate.data;
        let expected_generation = self
            .bundle_generation
            .checked_add(1)
            .ok_or(Reject::Version)?;
        let next_view_sequence = self
            .view_sequence
            .checked_add(1)
            .ok_or(Reject::Version)?;
        if header.bundle_generation != expected_generation {
            return Err(Reject::Version);
        }
        if header.bootstrap_digest != self.bootstrap_digest ||
            header.profile_digest != self.profile_digest {
            return Err(Reject::BundleLink);
        }
        validate_candidate_rows(data, self.local_leaf_spki_digest)?;
        validate_existing_routes(data, existing_routes)?;
        if (!self.active &&
            data.membership_version != self.credential_membership_floor) ||
            (self.active && data.membership_version < self.credential_membership_floor) {
            return Err(Reject::Version);
        }
        if self.active {
            if data.authority_epoch != self.authority_epoch ||
                header.authority_digest != self.authority_digest {
                return Err(Reject::BundleLink);
            }
            validate_monotonic_version(
                self.membership_version,
                self.membership_digest,
                data.membership_version,
                header.membership_digest,
            )?;
            validate_monotonic_version(
                self.route_version,
                self.route_digest,
                data.route_version,
                header.route_digest,
            )?;
            validate_monotonic_version(
                self.revocation_version,
                self.revocation_digest,
                data.revocation_version,
                header.revocation_digest,
            )?;
        }
        Ok(PreparedAuthorityInstallV1 {
            bundle_generation: header.bundle_generation,
            view_sequence: next_view_sequence,
            authority_epoch: data.authority_epoch,
            membership_version: data.membership_version,
            route_version: data.route_version,
            revocation_version: data.revocation_version,
            authority_digest: header.authority_digest,
            membership_digest: header.membership_digest,
            route_digest: header.route_digest,
            revocation_digest: header.revocation_digest,
        })
    }

    pub fn publish(&mut self, prepared: PreparedAuthorityInstallV1) {
        self.bundle_generation = prepared.bundle_generation;
        self.view_sequence = prepared.view_sequence;
        self.authority_epoch = prepared.authority_epoch;
        self.membership_version = prepared.membership_version;
        self.route_version = prepared.route_version;
        self.revocation_version = prepared.revocation_version;
        self.authority_digest = prepared.authority_digest;
        self.membership_digest = prepared.membership_digest;
        self.route_digest = prepared.route_digest;
        self.revocation_digest = prepared.revocation_digest;
        self.active = true;
    }
}

#[derive(Debug, Eq, PartialEq)]
pub struct PreparedAuthorityInstallV1 {
    bundle_generation: u64,
    view_sequence: u64,
    authority_epoch: u64,
    membership_version: u64,
    route_version: u64,
    revocation_version: u64,
    authority_digest: [u8; 32],
    membership_digest: [u8; 32],
    route_digest: [u8; 32],
    revocation_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RouteAllocatorV1 {
    pub next_index: u32,
}

impl RouteAllocatorV1 {
    pub const fn new() -> Self {
        Self { next_index: 1 }
    }

    pub fn reserve(&mut self) -> Result<u32, Reject> {
        if self.next_index == 0 || self.next_index > MAX_APPLICATION_ROUTES {
            return Err(Reject::Capacity);
        }
        let index = self.next_index;
        self.next_index = self.next_index.checked_add(1).ok_or(Reject::Capacity)?;
        Ok(index)
    }
}

impl Default for RouteAllocatorV1 {
    fn default() -> Self {
        Self::new()
    }
}

pub fn route_lookup_bucket(route_key_digest: [u8; 32]) -> u32 {
    u32::from_be_bytes([
        route_key_digest[0],
        route_key_digest[1],
        route_key_digest[2],
        route_key_digest[3],
    ]) & (ROUTE_LOOKUP_BUCKETS - 1)
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ApplicationRouteTokenV1 {
    pub process_epoch: [u8; 16],
    pub route_index: u32,
    pub route_generation: u32,
    pub node_id: u32,
    pub node_epoch: u64,
    pub route_identity_digest: [u8; 32],
}

impl ApplicationRouteTokenV1 {
    pub fn validate(
        self,
        process_epoch: [u8; 16],
        node_id: u32,
        node_epoch: u64,
        route_identity_digest: [u8; 32],
    ) -> Result<(), Reject> {
        if self.process_epoch != process_epoch {
            return Err(Reject::Process);
        }
        if self.route_index == 0 || self.route_index > MAX_APPLICATION_ROUTES ||
            self.route_generation == 0 {
            return Err(Reject::Route);
        }
        if self.node_id != node_id || self.node_epoch != node_epoch ||
            self.route_identity_digest != route_identity_digest {
            return Err(Reject::Identity);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RouteStateEventV1 {
    pub kind: RouteEventKind,
    pub state_sequence: u64,
    pub node_id: u32,
    pub reason: NodeDownReason,
    pub node_epoch: u64,
    pub outage_generation: u64,
    pub membership_version: u64,
    pub cluster_digest: [u8; 16],
    pub route_identity_digest: [u8; 32],
    pub capability_digest: [u8; 32],
}

impl RouteStateEventV1 {
    pub fn validate(self) -> Result<(), Reject> {
        if self.state_sequence == 0 || self.node_id == 0 || self.node_epoch == 0 ||
            self.membership_version == 0 || self.cluster_digest == [0; 16] ||
            self.route_identity_digest == [0; 32] || self.capability_digest == [0; 32] {
            return Err(Reject::Identity);
        }
        match (self.kind, self.reason) {
            (RouteEventKind::Active, NodeDownReason::None) => Ok(()),
            (RouteEventKind::Active, _) => Err(Reject::State),
            (_, NodeDownReason::None) => Err(Reject::State),
            _ if self.outage_generation == 0 => Err(Reject::State),
            _ => Ok(()),
        }
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct MemberLivenessV1 {
    pub node_id: u32,
    pub node_epoch: u64,
    pub membership_version: u64,
    pub revocation_version: u64,
    pub cluster_digest: [u8; 16],
    pub route_identity_digest: [u8; 32],
    pub capability_digest: [u8; 32],
    pub state: NodeState,
    pub heartbeat_counter: u64,
    pub last_heartbeat_ns: u64,
    pub suspect_deadline_ns: u64,
    pub down_deadline_ns: u64,
    pub outage_generation: u64,
    pub state_sequence: u64,
}

impl MemberLivenessV1 {
    pub fn activate(&mut self, hello_ack_ns: u64) -> Result<(), Reject> {
        if self.node_id == 0 || self.node_epoch == 0 ||
            self.membership_version == 0 || self.revocation_version == 0 ||
            self.cluster_digest == [0; 16] || self.route_identity_digest == [0; 32] ||
            self.capability_digest == [0; 32] {
            return Err(Reject::Identity);
        }
        let suspect = hello_ack_ns
            .checked_add(SUSPECT_AFTER_NS)
            .ok_or(Reject::Deadline)?;
        let down = hello_ack_ns
            .checked_add(DOWN_AFTER_NS)
            .ok_or(Reject::Deadline)?;
        self.state = NodeState::Active;
        self.heartbeat_counter = 0;
        self.last_heartbeat_ns = hello_ack_ns;
        self.suspect_deadline_ns = suspect;
        self.down_deadline_ns = down;
        Ok(())
    }

    pub fn advance_time(
        &mut self,
        now_ns: u64,
        reason: NodeDownReason,
    ) -> Result<Option<RouteStateEventV1>, Reject> {
        if self.state == NodeState::Down || self.state == NodeState::Revoked {
            return Ok(None);
        }
        if now_ns >= self.down_deadline_ns && self.down_deadline_ns != 0 {
            return self.transition_down(reason).map(Some);
        }
        if now_ns >= self.suspect_deadline_ns && self.suspect_deadline_ns != 0 &&
            self.state == NodeState::Active {
            self.state = NodeState::Suspect;
        }
        Ok(None)
    }

    pub fn accept_heartbeat(
        &mut self,
        now_ns: u64,
        node_id: u32,
        node_epoch: u64,
        membership_version: u64,
        revocation_version: u64,
        counter: u64,
    ) -> Result<HeartbeatOutcomeV1, Reject> {
        if let Some(event) = self.advance_time(now_ns, NodeDownReason::HeartbeatTimeout)? {
            return Ok(HeartbeatOutcomeV1::Down(event));
        }
        if self.state != NodeState::Active && self.state != NodeState::Suspect &&
            self.state != NodeState::Draining {
            return Err(Reject::State);
        }
        if node_id != self.node_id || node_epoch != self.node_epoch ||
            membership_version != self.membership_version ||
            revocation_version != self.revocation_version {
            return Err(Reject::Identity);
        }
        let expected = self
            .heartbeat_counter
            .checked_add(1)
            .ok_or(Reject::Heartbeat)?;
        if counter == 0 || counter != expected {
            return Err(Reject::Heartbeat);
        }
        let next_deadlines = if self.state == NodeState::Draining {
            None
        } else {
            Some((
                now_ns
                    .checked_add(SUSPECT_AFTER_NS)
                    .ok_or(Reject::Deadline)?,
                now_ns
                    .checked_add(DOWN_AFTER_NS)
                    .ok_or(Reject::Deadline)?,
            ))
        };
        self.heartbeat_counter = counter;
        self.last_heartbeat_ns = now_ns;
        if let Some((suspect, down)) = next_deadlines {
            self.suspect_deadline_ns = suspect;
            self.down_deadline_ns = down;
            self.state = NodeState::Active;
        }
        Ok(HeartbeatOutcomeV1::Accepted)
    }

    pub fn control_lost(&mut self) {
        if self.state == NodeState::Active {
            self.state = NodeState::Suspect;
        }
    }

    pub fn begin_draining(&mut self, now_ns: u64) -> Result<(), Reject> {
        let deadline = now_ns
            .checked_add(DRAIN_AFTER_NS)
            .ok_or(Reject::Deadline)?;
        if self.state == NodeState::Down || self.state == NodeState::Revoked {
            return Err(Reject::State);
        }
        self.state = NodeState::Draining;
        self.suspect_deadline_ns = 0;
        self.down_deadline_ns = deadline;
        Ok(())
    }

    pub fn accept_self_down(
        &mut self,
        node_id: u32,
        node_epoch: u64,
        counter: u64,
    ) -> Result<RouteStateEventV1, Reject> {
        if node_id != self.node_id || node_epoch != self.node_epoch {
            return Err(Reject::Identity);
        }
        let expected = self
            .heartbeat_counter
            .checked_add(1)
            .ok_or(Reject::Heartbeat)?;
        if counter == 0 || counter != expected {
            return Err(Reject::Heartbeat);
        }
        let event = self.transition_down(NodeDownReason::SelfNodeDown)?;
        self.heartbeat_counter = counter;
        Ok(event)
    }

    pub fn transition_down(
        &mut self,
        reason: NodeDownReason,
    ) -> Result<RouteStateEventV1, Reject> {
        if reason == NodeDownReason::None || self.state == NodeState::Down ||
            self.state == NodeState::Revoked {
            return Err(Reject::State);
        }
        let outage = self
            .outage_generation
            .checked_add(1)
            .ok_or(Reject::Version)?;
        let sequence = self
            .state_sequence
            .checked_add(1)
            .ok_or(Reject::Sequence)?;
        let event = RouteStateEventV1 {
            kind: RouteEventKind::Down,
            state_sequence: sequence,
            node_id: self.node_id,
            reason,
            node_epoch: self.node_epoch,
            outage_generation: outage,
            membership_version: self.membership_version,
            cluster_digest: self.cluster_digest,
            route_identity_digest: self.route_identity_digest,
            capability_digest: self.capability_digest,
        };
        event.validate()?;
        self.state = NodeState::Down;
        self.outage_generation = outage;
        self.state_sequence = sequence;
        Ok(event)
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum HeartbeatOutcomeV1 {
    Accepted,
    Down(RouteStateEventV1),
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ApplicationRouteMirrorV1 {
    pub process_epoch: [u8; 16],
    pub route_index: u32,
    pub route_generation: u32,
    pub state: RouteState,
    pub state_sequence: u64,
    pub node_id: u32,
    pub node_epoch: u64,
    pub membership_version: u64,
    pub cluster_digest: [u8; 16],
    pub route_identity_digest: [u8; 32],
    pub capability_digest: [u8; 32],
    pub outage_generation: u64,
}

impl ApplicationRouteMirrorV1 {
    pub fn apply_event(
        &mut self,
        process_epoch: [u8; 16],
        event: RouteStateEventV1,
    ) -> Result<(), Reject> {
        event.validate()?;
        if process_epoch != self.process_epoch {
            return Err(Reject::Process);
        }
        if event.node_id != self.node_id || event.node_epoch != self.node_epoch ||
            event.cluster_digest != self.cluster_digest ||
            event.route_identity_digest != self.route_identity_digest ||
            event.capability_digest != self.capability_digest {
            return Err(Reject::Identity);
        }
        if event.state_sequence <= self.state_sequence {
            return Err(Reject::Sequence);
        }
        if event.membership_version < self.membership_version ||
            (self.state == RouteState::Revoked && event.kind != RouteEventKind::Revoked) {
            return Err(Reject::State);
        }
        let next_state = match event.kind {
            RouteEventKind::Active => RouteState::Live,
            RouteEventKind::Draining => RouteState::Draining,
            RouteEventKind::Down => RouteState::Down,
            RouteEventKind::Revoked => RouteState::Revoked,
        };
        self.state = next_state;
        self.state_sequence = event.state_sequence;
        self.membership_version = event.membership_version;
        self.outage_generation = event.outage_generation;
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct WatchDownGateV1 {
    pub route_generation: u32,
    pub delivered_outage_generation: u64,
}

impl WatchDownGateV1 {
    pub fn admit(
        &mut self,
        route_generation: u32,
        event: RouteStateEventV1,
    ) -> Result<bool, Reject> {
        event.validate()?;
        if route_generation == 0 || route_generation != self.route_generation {
            return Err(Reject::Route);
        }
        if event.kind != RouteEventKind::Down || event.outage_generation == 0 {
            return Err(Reject::State);
        }
        if event.outage_generation <= self.delivered_outage_generation {
            return Ok(false);
        }
        self.delivered_outage_generation = event.outage_generation;
        Ok(true)
    }
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, Ord, PartialEq, PartialOrd)]
pub enum EventPriorityV1 {
    AuthorityOrRevocation = 1,
    MembershipOrRoute = 2,
    DownDeadline = 3,
    OtherDeadline = 4,
    SessionFailure = 5,
    AuthenticatedIngress = 6,
    ConnectOrRetry = 7,
    DedupReclaim = 8,
}

fn validate_candidate_rows(
    data: AuthorityCandidateDataV1<'_>,
    local_leaf_spki_digest: [u8; 32],
) -> Result<(), Reject> {
    if data.authority_epoch == 0 || data.membership_version == 0 ||
        data.route_version == 0 || data.revocation_version == 0 ||
        data.local_node_id == 0 || data.local_node_epoch == 0 ||
        data.cluster_digest == [0; 16] {
        return Err(Reject::Identity);
    }
    let validity = data
        .membership_valid_until_s
        .checked_sub(data.membership_valid_from_s)
        .ok_or(Reject::Deadline)?;
    if validity > MAX_DOCUMENT_VALIDITY_SECONDS ||
        data.now_wall_s < data.membership_valid_from_s ||
        data.now_wall_s >= data.membership_valid_until_s {
        return Err(Reject::Deadline);
    }
    if data.membership_rows.is_empty() || data.membership_rows.len() > MAX_NODES ||
        data.membership_rows.len() != data.route_rows.len() {
        return Err(Reject::Capacity);
    }
    let mut local_count = 0usize;
    let mut previous_node_id = 0u32;
    for index in 0..data.membership_rows.len() {
        let member = data.membership_rows[index];
        let route = data.route_rows[index];
        if member.node_id == 0 || member.node_epoch == 0 ||
            member.node_id <= previous_node_id || member.leaf_spki_digest == [0; 32] ||
            member.capability_digest == [0; 32] {
            return Err(Reject::Identity);
        }
        if route.node_id != member.node_id || route.node_epoch != member.node_epoch ||
            route.leaf_spki_digest != member.leaf_spki_digest ||
            route.capability_digest != member.capability_digest {
            return Err(Reject::BundleLink);
        }
        if route.control_port == 0 || route.data_port == 0 ||
            route.control_port == route.data_port {
            return Err(Reject::Endpoint);
        }
        if member.node_id == data.local_node_id {
            local_count += 1;
            if member.node_epoch != data.local_node_epoch ||
                member.leaf_spki_digest != local_leaf_spki_digest {
                return Err(Reject::LocalRow);
            }
        }
        previous_node_id = member.node_id;
    }
    if local_count != 1 {
        return Err(Reject::LocalRow);
    }
    Ok(())
}

fn validate_existing_routes(
    data: AuthorityCandidateDataV1<'_>,
    existing_routes: &[ExistingRouteIdentityV1],
) -> Result<(), Reject> {
    if existing_routes.len() > MAX_APPLICATION_ROUTES as usize {
        return Err(Reject::Capacity);
    }
    for existing in existing_routes {
        if existing.cluster_digest != data.cluster_digest {
            return Err(Reject::Identity);
        }
        for member in data.membership_rows {
            if member.node_id == existing.node_id && member.node_epoch == existing.node_epoch &&
                (member.leaf_spki_digest != existing.leaf_spki_digest ||
                    member.capability_digest != existing.capability_digest) {
                return Err(Reject::Identity);
            }
        }
    }
    Ok(())
}

fn validate_monotonic_version(
    old_version: u64,
    old_digest: [u8; 32],
    new_version: u64,
    new_digest: [u8; 32],
) -> Result<(), Reject> {
    if new_version < old_version ||
        (new_version == old_version && new_digest != old_digest) {
        return Err(Reject::Version);
    }
    Ok(())
}

fn validate_sections(
    raw: &[u8],
    sections: &[BundleSectionDescriptorV1; 4],
) -> Result<(), Reject> {
    let mut expected_offset = AUTHORITY_BUNDLE_HEADER_BYTES;
    for section in sections {
        if section.offset as usize != expected_offset || section.offset % 8 != 0 ||
            section.bytes == 0 {
            return Err(Reject::Header);
        }
        let end = (section.offset as usize)
            .checked_add(section.bytes as usize)
            .ok_or(Reject::Size)?;
        if end > raw.len() {
            return Err(Reject::Size);
        }
        section_parts(raw, *section)?;
        expected_offset = end;
    }
    if expected_offset != raw.len() {
        return Err(Reject::Size);
    }
    Ok(())
}

fn section_parts(
    raw: &[u8],
    descriptor: BundleSectionDescriptorV1,
) -> Result<(&[u8], &[u8; 64]), Reject> {
    let start = descriptor.offset as usize;
    let end = start
        .checked_add(descriptor.bytes as usize)
        .ok_or(Reject::Size)?;
    let section = raw.get(start..end).ok_or(Reject::Size)?;
    if section.len() < 72 {
        return Err(Reject::Size);
    }
    let jcs_bytes = read_u32(section, 0)? as usize;
    if jcs_bytes == 0 || jcs_bytes > MAX_AUTHORITY_SECTION_JCS_BYTES ||
        read_u16(section, 4)? != 64 || read_u16(section, 6)? != 0 {
        return Err(Reject::Header);
    }
    let logical_bytes = 8usize
        .checked_add(jcs_bytes)
        .and_then(|value| value.checked_add(64))
        .ok_or(Reject::Size)?;
    let padded_bytes = logical_bytes.checked_add(7).ok_or(Reject::Size)? & !7;
    if padded_bytes != section.len() || section[logical_bytes..].iter().any(|byte| *byte != 0) {
        return Err(Reject::Size);
    }
    let jcs = &section[8..8 + jcs_bytes];
    let signature = section[8 + jcs_bytes..logical_bytes]
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok((jcs, signature))
}

fn section_descriptor(
    raw: &[u8],
    offset: usize,
) -> Result<BundleSectionDescriptorV1, Reject> {
    Ok(BundleSectionDescriptorV1 {
        offset: read_u32(raw, offset)?,
        bytes: read_u32(raw, offset + 4)?,
    })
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
