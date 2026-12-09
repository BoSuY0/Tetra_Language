use core::mem::{align_of, size_of};

pub const ACTOR_SOURCE_API_SHA256_V1: &str =
    "fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301";
pub const ACTOR_PHYSICAL_ABI_SHA256_V1: &str =
    "e070852f92905ade5bfc98712c18fa641eec2ebafd4d55c34d3255726428eb24";
pub const ACTOR_RELATIONS_ABI_SHA256_V1: &str =
    "2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4";
pub const ACTOR_WIRE_ABI_SHA256_V1: &str =
    "2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9";
pub const ACTOR_DISTRIBUTION_ABI_SHA256_V1: &str =
    "5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f";

pub const REMOTE_ENTRY_MINIMUM: u32 = 0x1000;
pub const REMOTE_ENTRY_MAXIMUM: u32 = 0x1fff;
pub const REMOTE_ENTRY_CAPACITY: usize = 4_096;
pub const REMOTE_SPAWN_CAPACITY: u32 = 4_096;
pub const REMOTE_SPAWN_OWNER_CAPACITY: u32 = 32;
pub const REMOTE_SPAWN_PEER_CAPACITY: u32 = 1_024;
pub const REMOTE_SPAWN_PENDING_CAPACITY: u32 = 256;
pub const REMOTE_SPAWN_PENDING_OWNER_CAPACITY: u32 = 8;
pub const REMOTE_SPAWN_PENDING_PEER_CAPACITY: u32 = 64;
pub const REMOTE_MONITOR_PROXY_CAPACITY: u32 = 32_768;
pub const REMOTE_MONITOR_OWNER_CAPACITY: u32 = 128;
pub const REMOTE_MONITOR_SUBJECT_CAPACITY: u32 = 512;
pub const REMOTE_MONITOR_PEER_CAPACITY: u32 = 8_192;
pub const MAX_REMOTE_STATE_BYTES: u32 = 65_136;
pub const PREPARED_TIMEOUT_NS: u64 = 30_000_000_000;
pub const RENEW_PERIOD_NS: u64 = 2_000_000_000;
pub const OWNER_LEASE_EXPIRY_NS: u64 = 10_000_000_000;
pub const RESOLUTION_HORIZON_NS: u64 = 120_000_000_000;
pub const RENEW_NODE_CAPACITY: usize = 64;
pub const RENEW_ROW_CAPACITY: u32 = 36_864;
pub const RENEW_ROWS_PER_FRAME: u32 = 1_023;
pub const RENEW_FRAME_CAPACITY: usize = 99;

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Authority,
    Closure,
    Registry,
    Identity,
    Substitution,
    State,
    Credit,
    Capacity,
    Deadline,
    Token,
    Stale,
    Publication,
    Order,
    Retention,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct AuthorityDigestsV1 {
    pub actor_source: &'static str,
    pub actor_physical: &'static str,
    pub actor_relations: &'static str,
    pub actor_wire: &'static str,
    pub actor_distribution: &'static str,
}

impl AuthorityDigestsV1 {
    pub const EXACT: Self = Self {
        actor_source: ACTOR_SOURCE_API_SHA256_V1,
        actor_physical: ACTOR_PHYSICAL_ABI_SHA256_V1,
        actor_relations: ACTOR_RELATIONS_ABI_SHA256_V1,
        actor_wire: ACTOR_WIRE_ABI_SHA256_V1,
        actor_distribution: ACTOR_DISTRIBUTION_ABI_SHA256_V1,
    };

    pub fn validate(self) -> Result<(), Reject> {
        if self == Self::EXACT {
            Ok(())
        } else {
            Err(Reject::Authority)
        }
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ActorIdentityV1 {
    pub route_index: u32,
    pub actor_slot: u32,
    pub actor_generation: u64,
    pub creation_epoch: u64,
    pub node_id: u32,
    pub node_epoch: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct NodeIdentityV1 {
    pub route_index: u32,
    pub node_id: u32,
    pub node_epoch: u64,
    pub route_generation: u32,
}

impl NodeIdentityV1 {
    pub fn validate(self) -> Result<(), Reject> {
        if self.route_index != 0
            && self.node_id != 0
            && self.node_epoch != 0
            && self.route_generation != 0
        {
            Ok(())
        } else {
            Err(Reject::Identity)
        }
    }
}

impl ActorIdentityV1 {
    pub fn validate_local(self) -> Result<(), Reject> {
        if self.route_index == 0
            && self.actor_slot != 0
            && self.actor_generation != 0
            && self.creation_epoch != 0
            && self.node_id != 0
            && self.node_epoch != 0
        {
            Ok(())
        } else {
            Err(Reject::Identity)
        }
    }

    pub fn validate_remote(self) -> Result<(), Reject> {
        if self.route_index != 0
            && self.actor_slot != 0
            && self.actor_generation != 0
            && self.creation_epoch != 0
            && self.node_id != 0
            && self.node_epoch != 0
        {
            Ok(())
        } else {
            Err(Reject::Identity)
        }
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteActorEntryRowV1 {
    pub entry_id: u32,
    pub remote_spawn_safe: bool,
    pub entry_contract_digest: [u8; 32],
    pub executable_digest: [u8; 32],
    pub state_schema_digest: [u8; 32],
    pub state_serializer_digest: [u8; 32],
    pub message_schema_digest: [u8; 32],
    pub runtime_config_digest: [u8; 32],
    pub capability_digest: [u8; 32],
    pub program_registry_digest: [u8; 32],
    pub semantic_profile_digest: [u8; 32],
    pub max_encoded_bytes: u32,
    pub max_decoded_owned_bytes: u32,
}

#[derive(Debug, Eq, PartialEq)]
pub struct RemoteActorEntryRegistryV1<const N: usize> {
    rows: [RemoteActorEntryRowV1; N],
    registry_digest: [u8; 32],
    closure_generation_receipt: [u8; 32],
}

impl<const N: usize> RemoteActorEntryRegistryV1<N> {
    pub fn promote(
        authority: AuthorityDigestsV1,
        registry_digest: [u8; 32],
        closure_generation_receipt: [u8; 32],
        rows: [RemoteActorEntryRowV1; N],
    ) -> Result<Self, Reject> {
        authority.validate()?;
        if N > REMOTE_ENTRY_CAPACITY
            || is_zero(&registry_digest)
            || is_zero(&closure_generation_receipt)
        {
            return Err(Reject::Closure);
        }
        let mut previous = 0;
        for (index, row) in rows.iter().enumerate() {
            if row.entry_id < REMOTE_ENTRY_MINIMUM
                || row.entry_id > REMOTE_ENTRY_MAXIMUM
                || (index != 0 && row.entry_id <= previous)
                || !row.remote_spawn_safe
                || is_zero(&row.entry_contract_digest)
                || is_zero(&row.executable_digest)
                || is_zero(&row.state_schema_digest)
                || is_zero(&row.state_serializer_digest)
                || is_zero(&row.message_schema_digest)
                || is_zero(&row.runtime_config_digest)
                || is_zero(&row.capability_digest)
                || is_zero(&row.program_registry_digest)
                || is_zero(&row.semantic_profile_digest)
                || row.max_encoded_bytes > MAX_REMOTE_STATE_BYTES
                || row.max_decoded_owned_bytes > MAX_REMOTE_STATE_BYTES
            {
                return Err(Reject::Registry);
            }
            previous = row.entry_id;
        }
        Ok(Self {
            rows,
            registry_digest,
            closure_generation_receipt,
        })
    }

    pub fn row(&self, entry_id: u32) -> Result<&RemoteActorEntryRowV1, Reject> {
        self.rows
            .binary_search_by_key(&entry_id, |row| row.entry_id)
            .map(|index| &self.rows[index])
            .map_err(|_| Reject::Registry)
    }

    pub fn registry_digest(&self) -> [u8; 32] {
        self.registry_digest
    }

    pub fn closure_generation_receipt(&self) -> [u8; 32] {
        self.closure_generation_receipt
    }
}

#[repr(C, align(64))]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteSpawnRecordV1 {
    pub control: u64,
    pub spawn_id: [u8; 16],
    pub direction: u16,
    pub flags: u16,
    pub status: u32,
    pub source_node_epoch: u64,
    pub target_node_epoch: u64,
    pub source_actor_slot: u32,
    pub target_actor_slot: u32,
    pub source_actor_generation: u64,
    pub target_actor_generation: u64,
    pub source_creation_epoch: u64,
    pub target_creation_epoch: u64,
    pub deadline_ns: u64,
    pub lease_deadline_ns: u64,
    pub next_retry_ns: u64,
    pub payload_lease_handle: u64,
    pub runtime_object_handle: u64,
    pub lease_token: [u8; 32],
    pub entry_contract_digest: [u8; 32],
    pub encoded_state_digest: [u8; 32],
    pub attempt: u32,
    pub encoded_bytes: u32,
    pub state_sequence: u64,
    pub reserved_zero: [u8; 16],
}

impl RemoteSpawnRecordV1 {
    pub const EMPTY: Self = Self {
        control: 0,
        spawn_id: [0; 16],
        direction: 0,
        flags: 0,
        status: 0,
        source_node_epoch: 0,
        target_node_epoch: 0,
        source_actor_slot: 0,
        target_actor_slot: 0,
        source_actor_generation: 0,
        target_actor_generation: 0,
        source_creation_epoch: 0,
        target_creation_epoch: 0,
        deadline_ns: 0,
        lease_deadline_ns: 0,
        next_retry_ns: 0,
        payload_lease_handle: 0,
        runtime_object_handle: 0,
        lease_token: [0; 32],
        entry_contract_digest: [0; 32],
        encoded_state_digest: [0; 32],
        attempt: 0,
        encoded_bytes: 0,
        state_sequence: 0,
        reserved_zero: [0; 16],
    };
}

#[repr(C, align(64))]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteMonitorProxyV1 {
    pub control: u64,
    pub monitor_id: [u8; 16],
    pub remote_monitor_token: [u8; 32],
    pub owner_node_id: u32,
    pub owner_actor_slot: u32,
    pub owner_node_epoch: u64,
    pub owner_actor_generation: u64,
    pub subject_node_id: u32,
    pub subject_actor_slot: u32,
    pub subject_node_epoch: u64,
    pub subject_actor_generation: u64,
    pub owner_creation_epoch: u64,
    pub subject_creation_epoch: u64,
    pub runtime_record_handle: u64,
    pub lease_deadline_ns: u64,
    pub tombstone_deadline_ns: u64,
    pub state_sequence: u64,
    pub command_sequence: u64,
    pub terminal_reason_kind: u32,
    pub terminal_reason_code: i32,
    pub queue_handle: u64,
    pub source_session_handle: u64,
    pub direction: u16,
    pub flags: u16,
    pub status: u32,
    pub reserved_zero: [u8; 64],
}

impl RemoteMonitorProxyV1 {
    pub const EMPTY: Self = Self {
        control: 0,
        monitor_id: [0; 16],
        remote_monitor_token: [0; 32],
        owner_node_id: 0,
        owner_actor_slot: 0,
        owner_node_epoch: 0,
        owner_actor_generation: 0,
        subject_node_id: 0,
        subject_actor_slot: 0,
        subject_node_epoch: 0,
        subject_actor_generation: 0,
        owner_creation_epoch: 0,
        subject_creation_epoch: 0,
        runtime_record_handle: 0,
        lease_deadline_ns: 0,
        tombstone_deadline_ns: 0,
        state_sequence: 0,
        command_sequence: 0,
        terminal_reason_kind: 0,
        terminal_reason_code: 0,
        queue_handle: 0,
        source_session_handle: 0,
        direction: 0,
        flags: 0,
        status: 0,
        reserved_zero: [0; 64],
    };
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum SpawnStateV1 {
    Free = 0,
    Reserving = 1,
    PrepareQueued = 2,
    Prepared = 3,
    ClaimQueued = 4,
    Active = 5,
    Aborting = 6,
    Terminal = 7,
    Tombstone = 8,
    Retired = 9,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum MonitorProxyStateV1 {
    Free = 0,
    Reserving = 1,
    Active = 2,
    Canceling = 3,
    DownPending = 4,
    Terminal = 5,
    Tombstone = 6,
    Retired = 7,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteSpawnBindingV1 {
    pub cluster_digest: [u8; 16],
    pub spawn_id: [u8; 16],
    pub source: ActorIdentityV1,
    pub target_node_id: u32,
    pub target_node_epoch: u64,
    pub target_actor_slot: u32,
    pub target_actor_generation: u64,
    pub target_creation_epoch: u64,
    pub entry_contract_digest: [u8; 32],
    pub encoded_state_digest: [u8; 32],
}

pub trait LeaseTokenVerifierV1 {
    fn verify(&self, binding: RemoteSpawnBindingV1, token: [u8; 32]) -> bool;
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct VerifiedLeaseTokenV1 {
    binding: RemoteSpawnBindingV1,
    token: [u8; 32],
}

pub fn verify_lease_token_v1<V: LeaseTokenVerifierV1>(
    verifier: &V,
    binding: RemoteSpawnBindingV1,
    token: [u8; 32],
) -> Result<VerifiedLeaseTokenV1, Reject> {
    binding.source.validate_remote()?;
    if is_zero(&binding.cluster_digest)
        || is_zero(&binding.spawn_id)
        || binding.target_node_id == 0
        || binding.target_node_epoch == 0
        || binding.target_actor_slot == 0
        || binding.target_actor_generation == 0
        || binding.target_creation_epoch == 0
        || is_zero(&binding.entry_contract_digest)
        || is_zero(&binding.encoded_state_digest)
        || is_zero(&token)
        || !verifier.verify(binding, token)
    {
        return Err(Reject::Token);
    }
    Ok(VerifiedLeaseTokenV1 { binding, token })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteSpawnPrepareV1 {
    pub binding: RemoteSpawnBindingV1,
    pub encoded_bytes: u32,
    pub runtime_object_handle: u64,
    pub payload_lease_handle: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimePrepareBudgetV1 {
    pub actor_slots: u32,
    pub stacks: u32,
    pub mailboxes: u32,
    pub state_bytes: u64,
    pub kernel_tickets: u32,
    pub queue_credits: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimePreparedActorV1 {
    pub actor: ActorIdentityV1,
    pub dormant_ticket: bool,
    pub queue_credit: bool,
    pub published: bool,
    pub runnable: bool,
    pub publication_sequence: u64,
}

impl RuntimePrepareBudgetV1 {
    pub fn reserve_unpublished(
        &mut self,
        actor: ActorIdentityV1,
        decoded_owned_bytes: u64,
    ) -> Result<RuntimePreparedActorV1, Reject> {
        actor.validate_remote()?;
        if decoded_owned_bytes > MAX_REMOTE_STATE_BYTES as u64
            || self.actor_slots == 0
            || self.stacks == 0
            || self.mailboxes == 0
            || self.state_bytes < decoded_owned_bytes
            || self.kernel_tickets == 0
            || self.queue_credits == 0
        {
            return Err(Reject::Credit);
        }
        self.actor_slots -= 1;
        self.stacks -= 1;
        self.mailboxes -= 1;
        self.state_bytes -= decoded_owned_bytes;
        self.kernel_tickets -= 1;
        self.queue_credits -= 1;
        Ok(RuntimePreparedActorV1 {
            actor,
            dormant_ticket: true,
            queue_credit: true,
            published: false,
            runnable: false,
            publication_sequence: 0,
        })
    }
}

pub trait PublicationSequencerV1 {
    fn publish(&mut self, actor: ActorIdentityV1) -> Result<u64, Reject>;
}

impl RuntimePreparedActorV1 {
    fn claim<S: PublicationSequencerV1>(&mut self, sequencer: &mut S) -> Result<u64, Reject> {
        if self.published
            || self.runnable
            || !self.dormant_ticket
            || !self.queue_credit
            || self.publication_sequence != 0
        {
            return Err(Reject::State);
        }
        let sequence = sequencer.publish(self.actor)?;
        if sequence == 0 {
            return Err(Reject::Publication);
        }
        self.publication_sequence = sequence;
        self.published = true;
        self.runnable = true;
        self.dormant_ticket = false;
        self.queue_credit = false;
        Ok(sequence)
    }

    pub fn revoke_prepared(&mut self) -> Result<(), Reject> {
        if self.published || self.runnable || !self.dormant_ticket || !self.queue_credit {
            return Err(Reject::State);
        }
        self.dormant_ticket = false;
        self.queue_credit = false;
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct BrokerCreditsV1 {
    pub spawn_rows: u32,
    pub inbound_encoded_bytes: u64,
    pub monitor_proxies: u32,
    pub monitor_peer_remaining: u32,
    pub control_cells: u32,
}

impl BrokerCreditsV1 {
    fn reserve_spawn(&mut self, encoded_bytes: u32) -> Result<(), Reject> {
        if encoded_bytes > MAX_REMOTE_STATE_BYTES
            || self.spawn_rows == 0
            || self.inbound_encoded_bytes < encoded_bytes as u64
            || self.control_cells == 0
        {
            return Err(Reject::Credit);
        }
        self.spawn_rows -= 1;
        self.inbound_encoded_bytes -= encoded_bytes as u64;
        self.control_cells -= 1;
        Ok(())
    }

    fn reserve_monitor(&mut self) -> Result<(), Reject> {
        if self.monitor_proxies == 0 || self.monitor_peer_remaining == 0 || self.control_cells == 0
        {
            return Err(Reject::Credit);
        }
        self.monitor_proxies -= 1;
        self.monitor_peer_remaining -= 1;
        self.control_cells -= 1;
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum PrepareResultV1 {
    Prepared {
        slot: u32,
        token: [u8; 32],
    },
    Ack {
        slot: u32,
        publication_sequence: u64,
    },
    NotCommitted {
        slot: u32,
    },
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum SpawnQueryV1 {
    Prepared,
    Active { publication_sequence: u64 },
    NotCommitted,
    Terminal,
    Absent,
}

#[derive(Debug, Eq, PartialEq)]
pub struct RemoteLifecycleBrokerV1<const SPAWNS: usize, const PROXIES: usize> {
    pub spawns: [RemoteSpawnRecordV1; SPAWNS],
    pub proxies: [RemoteMonitorProxyV1; PROXIES],
    spawn_states: [SpawnStateV1; SPAWNS],
    proxy_states: [MonitorProxyStateV1; PROXIES],
}

impl<const SPAWNS: usize, const PROXIES: usize> RemoteLifecycleBrokerV1<SPAWNS, PROXIES> {
    pub const fn new() -> Self {
        Self {
            spawns: [RemoteSpawnRecordV1::EMPTY; SPAWNS],
            proxies: [RemoteMonitorProxyV1::EMPTY; PROXIES],
            spawn_states: [SpawnStateV1::Free; SPAWNS],
            proxy_states: [MonitorProxyStateV1::Free; PROXIES],
        }
    }

    pub fn prepare<const N: usize>(
        &mut self,
        registry: &RemoteActorEntryRegistryV1<N>,
        entry_id: u32,
        credits: &mut BrokerCreditsV1,
        request: RemoteSpawnPrepareV1,
        prepared_actor: &RuntimePreparedActorV1,
        lease: VerifiedLeaseTokenV1,
        now_ns: u64,
    ) -> Result<PrepareResultV1, Reject> {
        request.binding.source.validate_remote()?;
        let entry = registry.row(entry_id)?;
        prepared_actor.actor.validate_remote()?;
        if request.binding != lease.binding
            || request.binding.entry_contract_digest != entry.entry_contract_digest
            || request.encoded_bytes > entry.max_encoded_bytes
            || request.encoded_bytes > entry.max_decoded_owned_bytes
            || prepared_actor.actor.actor_slot != request.binding.target_actor_slot
            || prepared_actor.actor.actor_generation != request.binding.target_actor_generation
            || prepared_actor.actor.creation_epoch != request.binding.target_creation_epoch
            || prepared_actor.published
            || prepared_actor.runnable
            || !prepared_actor.dormant_ticket
            || !prepared_actor.queue_credit
            || request.encoded_bytes > MAX_REMOTE_STATE_BYTES
            || request.runtime_object_handle == 0
            || request.payload_lease_handle == 0
        {
            return Err(Reject::Identity);
        }
        if let Some(index) = self.find_spawn(request.binding.spawn_id) {
            if !same_spawn_binding(&self.spawns[index], request.binding) {
                return Err(Reject::Substitution);
            }
            return match self.spawn_states[index] {
                SpawnStateV1::Prepared | SpawnStateV1::ClaimQueued => {
                    Ok(PrepareResultV1::Prepared {
                        slot: index as u32,
                        token: self.spawns[index].lease_token,
                    })
                }
                SpawnStateV1::Active => Ok(PrepareResultV1::Ack {
                    slot: index as u32,
                    publication_sequence: self.spawns[index].state_sequence,
                }),
                SpawnStateV1::Tombstone | SpawnStateV1::Aborting => {
                    Ok(PrepareResultV1::NotCommitted { slot: index as u32 })
                }
                _ => Err(Reject::State),
            };
        }
        let index = self
            .spawn_states
            .iter()
            .position(|state| *state == SpawnStateV1::Free)
            .ok_or(Reject::Capacity)?;
        let deadline = now_ns
            .checked_add(PREPARED_TIMEOUT_NS)
            .ok_or(Reject::Deadline)?;
        let retention = now_ns
            .checked_add(RESOLUTION_HORIZON_NS)
            .ok_or(Reject::Deadline)?;
        credits.reserve_spawn(request.encoded_bytes)?;
        let mut record = RemoteSpawnRecordV1::EMPTY;
        record.control = encode_control(SpawnStateV1::Prepared as u8, 1);
        record.spawn_id = request.binding.spawn_id;
        record.direction = 2;
        record.source_node_epoch = request.binding.source.node_epoch;
        record.target_node_epoch = request.binding.target_node_epoch;
        record.source_actor_slot = request.binding.source.actor_slot;
        record.target_actor_slot = request.binding.target_actor_slot;
        record.source_actor_generation = request.binding.source.actor_generation;
        record.target_actor_generation = request.binding.target_actor_generation;
        record.source_creation_epoch = request.binding.source.creation_epoch;
        record.target_creation_epoch = request.binding.target_creation_epoch;
        record.deadline_ns = deadline;
        record.lease_deadline_ns = retention;
        record.payload_lease_handle = request.payload_lease_handle;
        record.runtime_object_handle = request.runtime_object_handle;
        record.lease_token = lease.token;
        record.entry_contract_digest = request.binding.entry_contract_digest;
        record.encoded_state_digest = request.binding.encoded_state_digest;
        record.encoded_bytes = request.encoded_bytes;
        record.state_sequence = 1;
        self.spawns[index] = record;
        self.spawn_states[index] = SpawnStateV1::Prepared;
        Ok(PrepareResultV1::Prepared {
            slot: index as u32,
            token: lease.token,
        })
    }

    pub fn claim<S: PublicationSequencerV1>(
        &mut self,
        spawn_id: [u8; 16],
        token: [u8; 32],
        prepared_actor: &mut RuntimePreparedActorV1,
        sequencer: &mut S,
        now_ns: u64,
    ) -> Result<u64, Reject> {
        let index = self.find_spawn(spawn_id).ok_or(Reject::Stale)?;
        let record = &mut self.spawns[index];
        if token != record.lease_token || is_zero(&token) {
            return Err(Reject::Token);
        }
        match self.spawn_states[index] {
            SpawnStateV1::Active => return Ok(record.state_sequence),
            SpawnStateV1::Prepared => {}
            SpawnStateV1::Tombstone | SpawnStateV1::Aborting => return Err(Reject::State),
            _ => return Err(Reject::State),
        }
        if now_ns >= record.deadline_ns {
            prepared_actor.revoke_prepared()?;
            self.spawn_states[index] = SpawnStateV1::Tombstone;
            record.control = encode_control(SpawnStateV1::Tombstone as u8, 1);
            return Err(Reject::Deadline);
        }
        self.spawn_states[index] = SpawnStateV1::ClaimQueued;
        record.control = encode_control(SpawnStateV1::ClaimQueued as u8, 1);
        let publication_sequence = prepared_actor.claim(sequencer)?;
        record.state_sequence = publication_sequence;
        record.lease_deadline_ns = now_ns
            .checked_add(OWNER_LEASE_EXPIRY_NS)
            .ok_or(Reject::Deadline)?;
        self.spawn_states[index] = SpawnStateV1::Active;
        record.control = encode_control(SpawnStateV1::Active as u8, 1);
        Ok(publication_sequence)
    }

    pub fn query_spawn(&self, spawn_id: [u8; 16], now_ns: u64) -> Result<SpawnQueryV1, Reject> {
        let Some(index) = self.find_spawn(spawn_id) else {
            return Ok(SpawnQueryV1::Absent);
        };
        let record = &self.spawns[index];
        if now_ns > record.lease_deadline_ns && self.spawn_states[index] != SpawnStateV1::Active {
            return Err(Reject::Retention);
        }
        Ok(match self.spawn_states[index] {
            SpawnStateV1::Prepared | SpawnStateV1::ClaimQueued => SpawnQueryV1::Prepared,
            SpawnStateV1::Active => SpawnQueryV1::Active {
                publication_sequence: record.state_sequence,
            },
            SpawnStateV1::Aborting | SpawnStateV1::Tombstone => SpawnQueryV1::NotCommitted,
            SpawnStateV1::Terminal => SpawnQueryV1::Terminal,
            SpawnStateV1::Free => SpawnQueryV1::Absent,
            _ => return Err(Reject::State),
        })
    }

    pub fn revoke_spawn(
        &mut self,
        spawn_id: [u8; 16],
        token: [u8; 32],
        prepared_actor: &mut RuntimePreparedActorV1,
    ) -> Result<SpawnQueryV1, Reject> {
        let index = self.find_spawn(spawn_id).ok_or(Reject::Stale)?;
        if token != self.spawns[index].lease_token || is_zero(&token) {
            return Err(Reject::Token);
        }
        match self.spawn_states[index] {
            SpawnStateV1::Prepared => {
                prepared_actor.revoke_prepared()?;
                self.spawn_states[index] = SpawnStateV1::Tombstone;
                self.spawns[index].control = encode_control(SpawnStateV1::Tombstone as u8, 1);
                Ok(SpawnQueryV1::NotCommitted)
            }
            SpawnStateV1::Active => {
                self.spawn_states[index] = SpawnStateV1::Terminal;
                self.spawns[index].control = encode_control(SpawnStateV1::Terminal as u8, 1);
                Ok(SpawnQueryV1::Terminal)
            }
            SpawnStateV1::Tombstone => Ok(SpawnQueryV1::NotCommitted),
            SpawnStateV1::Terminal => Ok(SpawnQueryV1::Terminal),
            _ => Err(Reject::State),
        }
    }

    pub fn renew_spawn(
        &mut self,
        spawn_id: [u8; 16],
        token: [u8; 32],
        now_ns: u64,
    ) -> Result<u64, Reject> {
        let index = self.find_spawn(spawn_id).ok_or(Reject::Stale)?;
        let record = &mut self.spawns[index];
        if self.spawn_states[index] != SpawnStateV1::Active
            || token != record.lease_token
            || now_ns >= record.lease_deadline_ns
        {
            return Err(Reject::Deadline);
        }
        record.lease_deadline_ns = now_ns
            .checked_add(OWNER_LEASE_EXPIRY_NS)
            .ok_or(Reject::Deadline)?;
        Ok(record.lease_deadline_ns)
    }

    pub fn expire_spawn(&mut self, spawn_id: [u8; 16], now_ns: u64) -> Result<bool, Reject> {
        let index = self.find_spawn(spawn_id).ok_or(Reject::Stale)?;
        let record = &mut self.spawns[index];
        match self.spawn_states[index] {
            SpawnStateV1::Prepared if now_ns >= record.deadline_ns => {
                self.spawn_states[index] = SpawnStateV1::Tombstone;
                record.control = encode_control(SpawnStateV1::Tombstone as u8, 1);
                Ok(true)
            }
            SpawnStateV1::Active if now_ns >= record.lease_deadline_ns => {
                self.spawn_states[index] = SpawnStateV1::Terminal;
                record.control = encode_control(SpawnStateV1::Terminal as u8, 1);
                Ok(true)
            }
            _ => Ok(false),
        }
    }

    pub fn reserve_monitor_proxy(
        &mut self,
        credits: &mut BrokerCreditsV1,
        command: RemoteMonitorCommandV1,
        now_ns: u64,
    ) -> Result<u32, Reject> {
        command.owner.validate_remote()?;
        command.subject.validate_local()?;
        if is_zero(&command.cluster_digest) || is_zero(&command.monitor_id) {
            return Err(Reject::Identity);
        }
        if let Some(index) = self.find_proxy(command.monitor_id) {
            if !same_monitor_binding(&self.proxies[index], command) {
                return Err(Reject::Substitution);
            }
            return Ok(index as u32);
        }
        let index = self
            .proxy_states
            .iter()
            .position(|state| *state == MonitorProxyStateV1::Free)
            .ok_or(Reject::Capacity)?;
        let expiry = now_ns
            .checked_add(OWNER_LEASE_EXPIRY_NS)
            .ok_or(Reject::Deadline)?;
        let retention = now_ns
            .checked_add(RESOLUTION_HORIZON_NS)
            .ok_or(Reject::Deadline)?;
        credits.reserve_monitor()?;
        let mut proxy = RemoteMonitorProxyV1::EMPTY;
        proxy.control = encode_control(MonitorProxyStateV1::Reserving as u8, 1);
        proxy.monitor_id = command.monitor_id;
        proxy.owner_node_id = command.owner.node_id;
        proxy.owner_actor_slot = command.owner.actor_slot;
        proxy.owner_node_epoch = command.owner.node_epoch;
        proxy.owner_actor_generation = command.owner.actor_generation;
        proxy.subject_node_id = command.subject.node_id;
        proxy.subject_actor_slot = command.subject.actor_slot;
        proxy.subject_node_epoch = command.subject.node_epoch;
        proxy.subject_actor_generation = command.subject.actor_generation;
        proxy.owner_creation_epoch = command.owner.creation_epoch;
        proxy.lease_deadline_ns = expiry;
        proxy.tombstone_deadline_ns = retention;
        proxy.direction = 2;
        proxy.state_sequence = 1;
        self.proxies[index] = proxy;
        self.proxy_states[index] = MonitorProxyStateV1::Reserving;
        Ok(index as u32)
    }

    pub fn attach_monitor_subject(
        &mut self,
        slot: u32,
        command: RemoteMonitorCommandV1,
        token: VerifiedMonitorTokenV1,
        reservation: RuntimeMonitorReservationV1,
        now_ns: u64,
    ) -> Result<RemoteMonitorAckV1, Reject> {
        let index = slot as usize;
        if index >= PROXIES
            || self.proxy_states[index] != MonitorProxyStateV1::Reserving
            || !reservation.subject_half_reserved
            || reservation.runtime_record_handle == 0
            || token.command != command
            || !same_monitor_binding(&self.proxies[index], command)
        {
            return Err(Reject::State);
        }
        let proxy = &mut self.proxies[index];
        proxy.remote_monitor_token = token.token;
        proxy.subject_creation_epoch = command.subject.creation_epoch;
        proxy.runtime_record_handle = reservation.runtime_record_handle;
        proxy.lease_deadline_ns = now_ns
            .checked_add(OWNER_LEASE_EXPIRY_NS)
            .ok_or(Reject::Deadline)?;
        proxy.state_sequence = proxy.state_sequence.checked_add(1).ok_or(Reject::State)?;
        self.proxy_states[index] = MonitorProxyStateV1::Active;
        proxy.control = encode_control(MonitorProxyStateV1::Active as u8, 1);
        Ok(RemoteMonitorAckV1 {
            monitor_id: command.monitor_id,
            token: token.token,
            owner: command.owner,
            subject: command.subject,
            state_sequence: proxy.state_sequence,
        })
    }

    pub fn monitor_down(
        &mut self,
        slot: u32,
        token: [u8; 32],
        reason_kind: u32,
        reason_code: i32,
    ) -> Result<(), Reject> {
        let index = slot as usize;
        if index >= PROXIES
            || self.proxy_states[index] != MonitorProxyStateV1::Active
            || token != self.proxies[index].remote_monitor_token
            || is_zero(&token)
            || self.proxies[index].state_sequence < 2
            || reason_kind == 0
        {
            return Err(Reject::Order);
        }
        self.proxies[index].terminal_reason_kind = reason_kind;
        self.proxies[index].terminal_reason_code = reason_code;
        self.proxies[index].state_sequence = self.proxies[index]
            .state_sequence
            .checked_add(1)
            .ok_or(Reject::State)?;
        self.proxy_states[index] = MonitorProxyStateV1::DownPending;
        self.proxies[index].control = encode_control(MonitorProxyStateV1::DownPending as u8, 1);
        Ok(())
    }

    pub fn cancel_monitor(&mut self, slot: u32, token: [u8; 32]) -> Result<bool, Reject> {
        let index = slot as usize;
        if index >= PROXIES || token != self.proxies[index].remote_monitor_token || is_zero(&token)
        {
            return Err(Reject::Token);
        }
        match self.proxy_states[index] {
            MonitorProxyStateV1::Active => {
                self.proxy_states[index] = MonitorProxyStateV1::Tombstone;
                self.proxies[index].control =
                    encode_control(MonitorProxyStateV1::Tombstone as u8, 1);
                Ok(true)
            }
            MonitorProxyStateV1::DownPending | MonitorProxyStateV1::Terminal => Ok(false),
            MonitorProxyStateV1::Tombstone => Ok(true),
            _ => Err(Reject::State),
        }
    }

    pub fn renew_monitor(
        &mut self,
        slot: u32,
        token: [u8; 32],
        now_ns: u64,
    ) -> Result<u64, Reject> {
        let index = slot as usize;
        if index >= PROXIES
            || self.proxy_states[index] != MonitorProxyStateV1::Active
            || token != self.proxies[index].remote_monitor_token
            || is_zero(&token)
            || now_ns >= self.proxies[index].lease_deadline_ns
        {
            return Err(Reject::Deadline);
        }
        self.proxies[index].lease_deadline_ns = now_ns
            .checked_add(OWNER_LEASE_EXPIRY_NS)
            .ok_or(Reject::Deadline)?;
        Ok(self.proxies[index].lease_deadline_ns)
    }

    pub fn expire_monitor(&mut self, slot: u32, now_ns: u64) -> Result<bool, Reject> {
        let index = slot as usize;
        if index >= PROXIES {
            return Err(Reject::Stale);
        }
        if matches!(
            self.proxy_states[index],
            MonitorProxyStateV1::Reserving | MonitorProxyStateV1::Active
        ) && now_ns >= self.proxies[index].lease_deadline_ns
        {
            self.proxy_states[index] = MonitorProxyStateV1::Tombstone;
            self.proxies[index].control = encode_control(MonitorProxyStateV1::Tombstone as u8, 1);
            return Ok(true);
        }
        Ok(false)
    }

    pub fn node_loss(&mut self, identity: NodeIdentityV1, reason_code: i32) -> Result<u32, Reject> {
        identity.validate()?;
        if !(1..=8).contains(&reason_code) {
            return Err(Reject::Identity);
        }
        let mut closed = 0;
        for index in 0..PROXIES {
            if self.proxies[index].owner_node_id == identity.node_id
                && self.proxies[index].owner_node_epoch == identity.node_epoch
                && matches!(
                    self.proxy_states[index],
                    MonitorProxyStateV1::Reserving | MonitorProxyStateV1::Active
                )
            {
                self.proxy_states[index] = MonitorProxyStateV1::Tombstone;
                self.proxies[index].control =
                    encode_control(MonitorProxyStateV1::Tombstone as u8, 1);
                closed += 1;
            }
        }
        Ok(closed)
    }

    fn find_spawn(&self, spawn_id: [u8; 16]) -> Option<usize> {
        self.spawns.iter().enumerate().find_map(|(index, record)| {
            (self.spawn_states[index] != SpawnStateV1::Free && record.spawn_id == spawn_id)
                .then_some(index)
        })
    }

    fn find_proxy(&self, monitor_id: [u8; 16]) -> Option<usize> {
        self.proxies.iter().enumerate().find_map(|(index, proxy)| {
            (self.proxy_states[index] != MonitorProxyStateV1::Free
                && proxy.monitor_id == monitor_id)
                .then_some(index)
        })
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteMonitorCommandV1 {
    pub cluster_digest: [u8; 16],
    pub monitor_id: [u8; 16],
    pub owner: ActorIdentityV1,
    pub subject: ActorIdentityV1,
}

pub trait MonitorTokenVerifierV1 {
    fn verify(&self, command: RemoteMonitorCommandV1, token: [u8; 32]) -> bool;
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct VerifiedMonitorTokenV1 {
    command: RemoteMonitorCommandV1,
    token: [u8; 32],
}

pub fn verify_monitor_token_v1<V: MonitorTokenVerifierV1>(
    verifier: &V,
    command: RemoteMonitorCommandV1,
    token: [u8; 32],
) -> Result<VerifiedMonitorTokenV1, Reject> {
    command.owner.validate_remote()?;
    command.subject.validate_local()?;
    if is_zero(&command.cluster_digest)
        || is_zero(&command.monitor_id)
        || is_zero(&token)
        || !verifier.verify(command, token)
    {
        return Err(Reject::Token);
    }
    Ok(VerifiedMonitorTokenV1 { command, token })
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimeMonitorBudgetV1 {
    pub subject_halves: u32,
    pub subject_index_slots: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RuntimeMonitorReservationV1 {
    pub subject_half_reserved: bool,
    pub runtime_record_handle: u64,
}

impl RuntimeMonitorBudgetV1 {
    pub fn reserve_subject_half(
        &mut self,
        runtime_record_handle: u64,
    ) -> Result<RuntimeMonitorReservationV1, Reject> {
        if self.subject_halves == 0 || self.subject_index_slots == 0 || runtime_record_handle == 0 {
            return Err(Reject::Credit);
        }
        self.subject_halves -= 1;
        self.subject_index_slots -= 1;
        Ok(RuntimeMonitorReservationV1 {
            subject_half_reserved: true,
            runtime_record_handle,
        })
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RemoteMonitorAckV1 {
    pub monitor_id: [u8; 16],
    pub token: [u8; 32],
    pub owner: ActorIdentityV1,
    pub subject: ActorIdentityV1,
    pub state_sequence: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RenewalPlanV1 {
    pub frame_rows: [u16; RENEW_FRAME_CAPACITY],
    pub frame_count: u32,
    pub row_count: u32,
    pub node_count: u32,
}

pub fn plan_renewals_v1(rows_by_node: &[u32]) -> Result<RenewalPlanV1, Reject> {
    if rows_by_node.len() > RENEW_NODE_CAPACITY {
        return Err(Reject::Capacity);
    }
    let mut plan = RenewalPlanV1 {
        frame_rows: [0; RENEW_FRAME_CAPACITY],
        frame_count: 0,
        row_count: 0,
        node_count: rows_by_node.len() as u32,
    };
    for &node_rows in rows_by_node {
        if node_rows == 0 || plan.row_count > RENEW_ROW_CAPACITY.saturating_sub(node_rows) {
            return Err(Reject::Capacity);
        }
        plan.row_count += node_rows;
        let mut remaining = node_rows;
        while remaining != 0 {
            if plan.frame_count as usize == RENEW_FRAME_CAPACITY {
                return Err(Reject::Capacity);
            }
            let rows = remaining.min(RENEW_ROWS_PER_FRAME);
            plan.frame_rows[plan.frame_count as usize] = rows as u16;
            plan.frame_count += 1;
            remaining -= rows;
        }
    }
    Ok(plan)
}

fn same_spawn_binding(record: &RemoteSpawnRecordV1, binding: RemoteSpawnBindingV1) -> bool {
    record.spawn_id == binding.spawn_id
        && record.source_node_epoch == binding.source.node_epoch
        && record.target_node_epoch == binding.target_node_epoch
        && record.source_actor_slot == binding.source.actor_slot
        && record.target_actor_slot == binding.target_actor_slot
        && record.source_actor_generation == binding.source.actor_generation
        && record.target_actor_generation == binding.target_actor_generation
        && record.source_creation_epoch == binding.source.creation_epoch
        && record.target_creation_epoch == binding.target_creation_epoch
        && record.entry_contract_digest == binding.entry_contract_digest
        && record.encoded_state_digest == binding.encoded_state_digest
}

fn same_monitor_binding(proxy: &RemoteMonitorProxyV1, command: RemoteMonitorCommandV1) -> bool {
    proxy.monitor_id == command.monitor_id
        && proxy.owner_node_id == command.owner.node_id
        && proxy.owner_node_epoch == command.owner.node_epoch
        && proxy.owner_actor_slot == command.owner.actor_slot
        && proxy.owner_actor_generation == command.owner.actor_generation
        && proxy.owner_creation_epoch == command.owner.creation_epoch
        && proxy.subject_node_id == command.subject.node_id
        && proxy.subject_node_epoch == command.subject.node_epoch
        && proxy.subject_actor_slot == command.subject.actor_slot
        && proxy.subject_actor_generation == command.subject.actor_generation
}

fn encode_control(state: u8, generation: u32) -> u64 {
    (generation as u64) << 32 | state as u64
}

fn is_zero<const N: usize>(bytes: &[u8; N]) -> bool {
    bytes.iter().all(|byte| *byte == 0)
}

const _: [(); 256] = [(); size_of::<RemoteSpawnRecordV1>()];
const _: [(); 64] = [(); align_of::<RemoteSpawnRecordV1>()];
const _: [(); 256] = [(); size_of::<RemoteMonitorProxyV1>()];
const _: [(); 64] = [(); align_of::<RemoteMonitorProxyV1>()];
