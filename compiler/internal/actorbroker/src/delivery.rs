use core::convert::TryInto;

pub const RECEIVE_WINDOW: u64 = 64;
pub const DELIVERY_ROW_CAPACITY: u32 = 4_096;
pub const DEDUP_ROW_CAPACITY: u32 = 524_288;
pub const DELIVERY_ATTEMPT_LIMIT: u32 = 10;
pub const DELIVERY_DEADLINE_NS: u64 = 30_000_000_000;
pub const GAP_DEADLINE_NS: u64 = 5_000_000_000;
pub const DEDUP_RETENTION_NS: u64 = 120_000_000_000;
pub const DEDUP_WHEEL_BUCKETS: u64 = 121;
pub const DEDUP_RECLAIM_QUANTUM: u32 = 1_024;
pub const RETRY_WHEEL_BUCKETS: u64 = 301;
pub const RETRY_WHEEL_QUANTUM_NS: u64 = 100_000_000;
pub const MAX_DELIVERY_PAYLOAD_BYTES: u32 = 65_536;
pub const RECONNECT_ATTEMPT_LIMIT: u32 = 10;
pub const RECONNECT_ROUND_NS: u64 = 30_000_000_000;
pub const RECONNECT_LEG_NS: u64 = 5_000_000_000;
pub const RECONNECT_COOLDOWN_NS: u64 = 30_000_000_000;

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Size,
    Identity,
    Generation,
    State,
    Sequence,
    Window,
    PayloadSubstitution,
    Credit,
    Deadline,
    Attempt,
    Receipt,
    Status,
    WireIndeterminate,
    Owner,
    Link,
    Epoch,
    Capacity,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum OwnerState {
    Parked = 1,
    Returned = 2,
    Committed = 3,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum DeliveryState {
    Free = 0,
    Preparing = 1,
    Queued = 2,
    HandedOff = 3,
    WaitAck = 4,
    RetryWait = 5,
    ReceivedPending = 6,
    Committing = 7,
    AckReady = 8,
    NackReady = 9,
    Completing = 10,
    Completed = 11,
    Canceled = 12,
    Retired = 13,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum StreamState {
    Free = 0,
    Opening = 1,
    Open = 2,
    Draining = 3,
    Failed = 4,
    Tombstone = 5,
    Retired = 6,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum DedupState {
    Free = 0,
    Reserved = 1,
    CommittedAck = 2,
    DefiniteNack = 3,
    Expired = 4,
    Retired = 5,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum PeerRoleV1 {
    Control = 1,
    Data = 2,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum SignedPeerStatusV1 {
    Active = 1,
    Draining = 2,
    Revoked = 3,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum ReconnectStateV1 {
    Idle = 0,
    Connecting = 1,
    RetryWait = 2,
    Cooldown = 3,
    Retired = 4,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ReconnectIdentityV1 {
    pub route_index: u32,
    pub outage_generation: u64,
    pub role: PeerRoleV1,
    pub round: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PeerReconnectV1 {
    pub identity: ReconnectIdentityV1,
    pub state: ReconnectStateV1,
    pub attempt: u32,
    pub round_deadline_ns: u64,
    pub leg_deadline_ns: u64,
    pub retry_deadline_ns: u64,
    pub cooldown_deadline_ns: u64,
}

impl PeerReconnectV1 {
    pub fn start(
        route_index: u32,
        outage_generation: u64,
        role: PeerRoleV1,
        previous_round: u32,
        signed_status: SignedPeerStatusV1,
        admission_open: bool,
        now_ns: u64,
    ) -> Result<Self, Reject> {
        if route_index == 0 || outage_generation == 0 {
            return Err(Reject::Identity);
        }
        if signed_status != SignedPeerStatusV1::Active || !admission_open {
            return Err(Reject::State);
        }
        let round = previous_round.checked_add(1).ok_or(Reject::Generation)?;
        if round == 0 {
            return Err(Reject::Generation);
        }
        let round_deadline_ns = now_ns
            .checked_add(RECONNECT_ROUND_NS)
            .ok_or(Reject::Deadline)?;
        let leg_deadline_ns = now_ns
            .checked_add(RECONNECT_LEG_NS)
            .ok_or(Reject::Deadline)?
            .min(round_deadline_ns);
        Ok(Self {
            identity: ReconnectIdentityV1 {
                route_index,
                outage_generation,
                role,
                round,
            },
            state: ReconnectStateV1::Connecting,
            attempt: 1,
            round_deadline_ns,
            leg_deadline_ns,
            retry_deadline_ns: 0,
            cooldown_deadline_ns: 0,
        })
    }

    pub fn schedule_retry(
        &mut self,
        now_ns: u64,
        jitter: VerifiedReconnectJitterV1,
    ) -> Result<(), Reject> {
        if self.state != ReconnectStateV1::Connecting || now_ns >= self.leg_deadline_ns {
            return Err(Reject::State);
        }
        let next_attempt = self.attempt.checked_add(1).ok_or(Reject::Attempt)?;
        if next_attempt > RECONNECT_ATTEMPT_LIMIT ||
            jitter.identity != self.identity || jitter.attempt != next_attempt {
            return Err(Reject::Attempt);
        }
        let retry_deadline_ns = now_ns
            .checked_add(jitter.jitter_ns)
            .ok_or(Reject::Deadline)?
            .min(self.round_deadline_ns);
        if retry_deadline_ns >= self.round_deadline_ns {
            return Err(Reject::Deadline);
        }
        self.attempt = next_attempt;
        self.retry_deadline_ns = retry_deadline_ns;
        self.leg_deadline_ns = 0;
        self.state = ReconnectStateV1::RetryWait;
        Ok(())
    }

    pub fn begin_retry(&mut self, now_ns: u64) -> Result<(), Reject> {
        if self.state != ReconnectStateV1::RetryWait ||
            now_ns < self.retry_deadline_ns || now_ns >= self.round_deadline_ns {
            return Err(Reject::Deadline);
        }
        let leg_deadline_ns = now_ns
            .checked_add(RECONNECT_LEG_NS)
            .ok_or(Reject::Deadline)?
            .min(self.round_deadline_ns);
        self.retry_deadline_ns = 0;
        self.leg_deadline_ns = leg_deadline_ns;
        self.state = ReconnectStateV1::Connecting;
        Ok(())
    }

    pub fn enter_cooldown(&mut self, now_ns: u64) -> Result<(), Reject> {
        if self.attempt < RECONNECT_ATTEMPT_LIMIT && now_ns < self.round_deadline_ns {
            return Err(Reject::State);
        }
        let cooldown_deadline_ns = now_ns
            .checked_add(RECONNECT_COOLDOWN_NS)
            .ok_or(Reject::Deadline)?;
        self.state = ReconnectStateV1::Cooldown;
        self.leg_deadline_ns = 0;
        self.retry_deadline_ns = 0;
        self.cooldown_deadline_ns = cooldown_deadline_ns;
        Ok(())
    }
}

pub trait ReconnectJitterVerifierV1 {
    fn verify(
        &self,
        identity: ReconnectIdentityV1,
        attempt: u32,
        cap_ns: u64,
        jitter_ns: u64,
    ) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedReconnectJitterV1 {
    identity: ReconnectIdentityV1,
    attempt: u32,
    jitter_ns: u64,
}

pub fn verify_reconnect_jitter_v1<V: ReconnectJitterVerifierV1>(
    verifier: &V,
    identity: ReconnectIdentityV1,
    attempt: u32,
    jitter_ns: u64,
) -> Result<VerifiedReconnectJitterV1, Reject> {
    let cap_ns = retry_cap_ns(attempt)?;
    if jitter_ns > cap_ns || !verifier.verify(identity, attempt, cap_ns, jitter_ns) {
        return Err(Reject::Attempt);
    }
    Ok(VerifiedReconnectJitterV1 {
        identity,
        attempt,
        jitter_ns,
    })
}

#[repr(u32)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum WireStatus {
    Ok = 0,
    MailboxFull = 1,
    MessageTooLarge = 2,
    TargetExited = 3,
    Invalid = 4,
    Stale = 5,
    ProtocolMismatch = 6,
    ResourceExhausted = 7,
    RuntimeError = 9,
    Canceled = 10,
    Shutdown = 11,
}

impl WireStatus {
    pub fn from_u32(value: u32) -> Result<Self, Reject> {
        match value {
            0 => Ok(Self::Ok),
            1 => Ok(Self::MailboxFull),
            2 => Ok(Self::MessageTooLarge),
            3 => Ok(Self::TargetExited),
            4 => Ok(Self::Invalid),
            5 => Ok(Self::Stale),
            6 => Ok(Self::ProtocolMismatch),
            7 => Ok(Self::ResourceExhausted),
            8 => Err(Reject::WireIndeterminate),
            9 => Ok(Self::RuntimeError),
            10 => Ok(Self::Canceled),
            11 => Ok(Self::Shutdown),
            _ => Err(Reject::Status),
        }
    }
}

#[repr(u32)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum WireDetail {
    None = 0,
    MailboxCount = 1,
    MailboxBytes = 2,
    DecodeLimit = 3,
    Schema = 4,
    TargetLifecycle = 5,
    ResourceCredit = 6,
    Cancel = 7,
    Shutdown = 8,
    Internal = 9,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SourceOwnerV1 {
    pub handle: u64,
    pub state: OwnerState,
}

impl SourceOwnerV1 {
    pub const fn parked(handle: u64) -> Self {
        Self {
            handle,
            state: OwnerState::Parked,
        }
    }

    fn validate_parked(self, expected_handle: u64) -> Result<(), Reject> {
        if self.handle == 0 || self.handle != expected_handle ||
            self.state != OwnerState::Parked {
            return Err(Reject::Owner);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DeliveryIdentityV1 {
    pub message_id: [u8; 16],
    pub stream_epoch: u64,
    pub sequence: u64,
    pub payload_digest: [u8; 32],
}

impl DeliveryIdentityV1 {
    pub fn validate(self) -> Result<(), Reject> {
        if self.message_id == [0; 16] || self.stream_epoch == 0 ||
            self.sequence == 0 || self.payload_digest == [0; 32] {
            return Err(Reject::Identity);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DeliveryRecordV1 {
    pub generation: u32,
    pub state: DeliveryState,
    pub identity: DeliveryIdentityV1,
    pub attempt: u32,
    pub deadline_ns: u64,
    pub next_retry_ns: u64,
    pub encoded_copy_handle: u64,
    pub source_owner_handle: u64,
    pub receiver_commit_sequence: u64,
    pub socket_write_started: bool,
}

impl DeliveryRecordV1 {
    pub fn new(
        generation: u32,
        identity: DeliveryIdentityV1,
        now_ns: u64,
        encoded_copy_handle: u64,
        source_owner_handle: u64,
    ) -> Result<Self, Reject> {
        identity.validate()?;
        if generation == 0 || encoded_copy_handle == 0 || source_owner_handle == 0 {
            return Err(Reject::Generation);
        }
        let deadline_ns = now_ns
            .checked_add(DELIVERY_DEADLINE_NS)
            .ok_or(Reject::Deadline)?;
        Ok(Self {
            generation,
            state: DeliveryState::Preparing,
            identity,
            attempt: 1,
            deadline_ns,
            next_retry_ns: now_ns,
            encoded_copy_handle,
            source_owner_handle,
            receiver_commit_sequence: 0,
            socket_write_started: false,
        })
    }

    pub fn queue(&mut self) -> Result<(), Reject> {
        if self.state != DeliveryState::Preparing || self.encoded_copy_handle == 0 {
            return Err(Reject::State);
        }
        self.state = DeliveryState::Queued;
        Ok(())
    }

    pub fn hand_off_before_first_write(&mut self) -> Result<(), Reject> {
        if self.state != DeliveryState::Queued || self.socket_write_started {
            return Err(Reject::State);
        }
        self.state = DeliveryState::HandedOff;
        Ok(())
    }

    pub fn mark_first_write(&mut self) -> Result<(), Reject> {
        if self.state != DeliveryState::HandedOff || self.socket_write_started {
            return Err(Reject::State);
        }
        self.socket_write_started = true;
        self.state = DeliveryState::WaitAck;
        Ok(())
    }

    pub fn complete_pre_handoff(
        &mut self,
        owner: &mut SourceOwnerV1,
    ) -> Result<LocalDeliveryResultV1, Reject> {
        if self.state != DeliveryState::Preparing && self.state != DeliveryState::Queued {
            return Err(Reject::State);
        }
        owner.validate_parked(self.source_owner_handle)?;
        self.encoded_copy_handle = 0;
        self.state = DeliveryState::Completed;
        owner.state = OwnerState::Returned;
        Ok(LocalDeliveryResultV1::Definite)
    }

    pub fn complete_uncertain(
        &mut self,
        owner: &mut SourceOwnerV1,
    ) -> Result<LocalDeliveryResultV1, Reject> {
        if self.state != DeliveryState::HandedOff &&
            self.state != DeliveryState::WaitAck &&
            self.state != DeliveryState::RetryWait {
            return Err(Reject::State);
        }
        owner.validate_parked(self.source_owner_handle)?;
        self.encoded_copy_handle = 0;
        self.state = DeliveryState::Completed;
        owner.state = OwnerState::Returned;
        Ok(LocalDeliveryResultV1::DeliveryIndeterminate)
    }

    pub fn complete_receipt(
        &mut self,
        owner: &mut SourceOwnerV1,
        receipt: DeliveryReceiptV1,
        detail: WireDetail,
    ) -> Result<LocalDeliveryResultV1, Reject> {
        if self.state != DeliveryState::HandedOff &&
            self.state != DeliveryState::WaitAck &&
            self.state != DeliveryState::RetryWait {
            return Err(Reject::State);
        }
        owner.validate_parked(self.source_owner_handle)?;
        let result = receipt.validate_for(self.identity, detail)?;
        self.encoded_copy_handle = 0;
        self.receiver_commit_sequence = receipt.receiver_commit_sequence;
        self.state = DeliveryState::Completed;
        match result {
            ReceiptKindV1::Ack => {
                owner.state = OwnerState::Committed;
                Ok(LocalDeliveryResultV1::Sent)
            }
            ReceiptKindV1::Nack(status) => {
                owner.state = OwnerState::Returned;
                Ok(LocalDeliveryResultV1::Nack(status))
            }
        }
    }

    pub fn schedule_retry(
        &mut self,
        now_ns: u64,
        jitter: VerifiedRetryJitterV1,
    ) -> Result<(), Reject> {
        if self.state != DeliveryState::HandedOff && self.state != DeliveryState::WaitAck {
            return Err(Reject::State);
        }
        let next_attempt = self.attempt.checked_add(1).ok_or(Reject::Attempt)?;
        if next_attempt > DELIVERY_ATTEMPT_LIMIT || now_ns >= self.deadline_ns ||
            jitter.attempt != next_attempt || jitter.identity != self.identity {
            return Err(Reject::Attempt);
        }
        let next_retry_ns = now_ns
            .checked_add(jitter.jitter_ns)
            .ok_or(Reject::Deadline)?
            .min(self.deadline_ns);
        self.attempt = next_attempt;
        self.next_retry_ns = next_retry_ns;
        self.state = DeliveryState::RetryWait;
        Ok(())
    }

    pub fn begin_retry(&mut self, now_ns: u64) -> Result<(), Reject> {
        if self.state != DeliveryState::RetryWait || now_ns < self.next_retry_ns ||
            now_ns >= self.deadline_ns {
            return Err(Reject::Deadline);
        }
        self.state = DeliveryState::HandedOff;
        self.socket_write_started = false;
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum LocalDeliveryResultV1 {
    Sent,
    Definite,
    Nack(WireStatus),
    DeliveryIndeterminate,
}

pub trait RetryJitterVerifierV1 {
    fn verify(
        &self,
        identity: DeliveryIdentityV1,
        attempt: u32,
        cap_ns: u64,
        jitter_ns: u64,
    ) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedRetryJitterV1 {
    identity: DeliveryIdentityV1,
    attempt: u32,
    jitter_ns: u64,
}

pub fn verify_retry_jitter_v1<V: RetryJitterVerifierV1>(
    verifier: &V,
    identity: DeliveryIdentityV1,
    attempt: u32,
    jitter_ns: u64,
) -> Result<VerifiedRetryJitterV1, Reject> {
    let cap_ns = retry_cap_ns(attempt)?;
    if jitter_ns > cap_ns || !verifier.verify(identity, attempt, cap_ns, jitter_ns) {
        return Err(Reject::Attempt);
    }
    Ok(VerifiedRetryJitterV1 {
        identity,
        attempt,
        jitter_ns,
    })
}

pub fn retry_cap_ns(attempt: u32) -> Result<u64, Reject> {
    if !(2..=DELIVERY_ATTEMPT_LIMIT).contains(&attempt) {
        return Err(Reject::Attempt);
    }
    let shift = attempt - 2;
    Ok((100_000_000u64 << shift).min(5_000_000_000))
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DeliveryReceiptV1 {
    pub message_id: [u8; 16],
    pub stream_epoch: u64,
    pub sequence: u64,
    pub status: WireStatus,
    pub receiver_commit_sequence: u64,
    pub detail_digest: [u8; 16],
}

impl DeliveryReceiptV1 {
    pub fn parse(raw: &[u8]) -> Result<Self, Reject> {
        if raw.len() != 64 || read_u32(raw, 36)? != 0 {
            return Err(Reject::Receipt);
        }
        Ok(Self {
            message_id: read_array(raw, 0)?,
            stream_epoch: read_u64(raw, 16)?,
            sequence: read_u64(raw, 24)?,
            status: WireStatus::from_u32(read_u32(raw, 32)?)?,
            receiver_commit_sequence: read_u64(raw, 40)?,
            detail_digest: read_array(raw, 48)?,
        })
    }

    pub fn validate_for(
        self,
        identity: DeliveryIdentityV1,
        detail: WireDetail,
    ) -> Result<ReceiptKindV1, Reject> {
        if self.message_id != identity.message_id ||
            self.stream_epoch != identity.stream_epoch || self.sequence != identity.sequence {
            return Err(Reject::Identity);
        }
        if self.status == WireStatus::Ok {
            if detail != WireDetail::None || self.receiver_commit_sequence == 0 ||
                self.detail_digest != [0; 16] {
                return Err(Reject::Receipt);
            }
            return Ok(ReceiptKindV1::Ack);
        }
        if self.receiver_commit_sequence != 0 || self.detail_digest == [0; 16] ||
            !valid_status_detail(self.status, detail) {
            return Err(Reject::Receipt);
        }
        Ok(ReceiptKindV1::Nack(self.status))
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum ReceiptKindV1 {
    Ack,
    Nack(WireStatus),
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ReceiverCreditsV1 {
    pub delivery_rows: u32,
    pub payload_bytes: u64,
    pub mailbox_slots: u32,
    pub decode_slots: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct IngressMessageV1 {
    pub stream_handle: u64,
    pub stream_generation: u32,
    pub identity: DeliveryIdentityV1,
    pub payload_bytes: u32,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct BufferedIdentityV1 {
    pub sequence: u64,
    pub message_id: [u8; 16],
    pub payload_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ReceiveWindowV1 {
    pub stream_handle: u64,
    pub stream_generation: u32,
    pub stream_epoch: u64,
    pub state: StreamState,
    pub sequence_base: u64,
    pub reorder_bitmap: u64,
    pub buffered_count: u32,
    pub gap_deadline_ns: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum ReceiveDispositionV1 {
    NextSequence,
    BufferedOutOfOrder,
    CachedDuplicate,
}

pub fn admit_inbound_v1(
    window: &mut ReceiveWindowV1,
    credits: &mut ReceiverCreditsV1,
    ingress: IngressMessageV1,
    buffered: &[BufferedIdentityV1],
    now_ns: u64,
) -> Result<ReceiveDispositionV1, Reject> {
    ingress.identity.validate()?;
    if window.state != StreamState::Open || ingress.stream_handle != window.stream_handle ||
        ingress.stream_generation != window.stream_generation ||
        ingress.identity.stream_epoch != window.stream_epoch {
        return Err(Reject::Generation);
    }
    if ingress.payload_bytes == 0 || ingress.payload_bytes > MAX_DELIVERY_PAYLOAD_BYTES {
        return Err(Reject::Size);
    }
    if ingress.identity.sequence < window.sequence_base {
        return Err(Reject::Sequence);
    }
    let distance = ingress.identity.sequence - window.sequence_base;
    if distance >= RECEIVE_WINDOW {
        return Err(Reject::Window);
    }
    let bit = 1u64 << distance;
    if window.reorder_bitmap & bit != 0 {
        let existing = buffered
            .iter()
            .find(|row| row.sequence == ingress.identity.sequence)
            .ok_or(Reject::State)?;
        if existing.message_id != ingress.identity.message_id ||
            existing.payload_digest != ingress.identity.payload_digest {
            return Err(Reject::PayloadSubstitution);
        }
        return Ok(ReceiveDispositionV1::CachedDuplicate);
    }
    if window.buffered_count >= RECEIVE_WINDOW as u32 || credits.delivery_rows == 0 ||
        credits.payload_bytes < ingress.payload_bytes as u64 || credits.mailbox_slots == 0 ||
        credits.decode_slots == 0 {
        return Err(Reject::Credit);
    }
    let next_gap_deadline = if distance == 0 || window.gap_deadline_ns != 0 {
        window.gap_deadline_ns
    } else {
        now_ns.checked_add(GAP_DEADLINE_NS).ok_or(Reject::Deadline)?
    };
    credits.delivery_rows -= 1;
    credits.payload_bytes -= ingress.payload_bytes as u64;
    credits.mailbox_slots -= 1;
    credits.decode_slots -= 1;
    window.reorder_bitmap |= bit;
    window.buffered_count += 1;
    window.gap_deadline_ns = next_gap_deadline;
    if distance == 0 {
        Ok(ReceiveDispositionV1::NextSequence)
    } else {
        Ok(ReceiveDispositionV1::BufferedOutOfOrder)
    }
}

impl ReceiveWindowV1 {
    pub fn resolve_next(&mut self, now_ns: u64) -> Result<(), Reject> {
        if self.state != StreamState::Open || self.reorder_bitmap & 1 == 0 ||
            self.buffered_count == 0 {
            return Err(Reject::Sequence);
        }
        let next_base = self.sequence_base.checked_add(1).ok_or(Reject::Sequence)?;
        let next_bitmap = self.reorder_bitmap >> 1;
        let next_gap = if next_bitmap != 0 && next_bitmap & 1 == 0 {
            if self.gap_deadline_ns != 0 {
                self.gap_deadline_ns
            } else {
                now_ns.checked_add(GAP_DEADLINE_NS).ok_or(Reject::Deadline)?
            }
        } else {
            0
        };
        self.sequence_base = next_base;
        self.reorder_bitmap = next_bitmap;
        self.buffered_count -= 1;
        self.gap_deadline_ns = next_gap;
        Ok(())
    }

    pub fn expire_gap(&mut self, now_ns: u64) -> Result<u32, Reject> {
        if self.gap_deadline_ns == 0 || now_ns < self.gap_deadline_ns {
            return Err(Reject::Deadline);
        }
        let released = self.buffered_count;
        self.state = StreamState::Failed;
        self.reorder_bitmap = 0;
        self.buffered_count = 0;
        self.gap_deadline_ns = 0;
        Ok(released)
    }
}

pub trait MailboxCommitterV1 {
    fn commit(&self, identity: DeliveryIdentityV1) -> Option<u64>;
}

#[derive(Debug, Eq, PartialEq)]
pub struct MailboxCommitV1 {
    identity: DeliveryIdentityV1,
    receiver_commit_sequence: u64,
}

pub fn commit_mailbox_v1<C: MailboxCommitterV1>(
    committer: &C,
    identity: DeliveryIdentityV1,
) -> Result<MailboxCommitV1, Reject> {
    identity.validate()?;
    let sequence = committer.commit(identity).ok_or(Reject::State)?;
    if sequence == 0 {
        return Err(Reject::Sequence);
    }
    Ok(MailboxCommitV1 {
        identity,
        receiver_commit_sequence: sequence,
    })
}

pub fn ack_after_mailbox_commit_v1(commit: MailboxCommitV1) -> DeliveryReceiptV1 {
    DeliveryReceiptV1 {
        message_id: commit.identity.message_id,
        stream_epoch: commit.identity.stream_epoch,
        sequence: commit.identity.sequence,
        status: WireStatus::Ok,
        receiver_commit_sequence: commit.receiver_commit_sequence,
        detail_digest: [0; 16],
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DedupEntryV1 {
    pub state: DedupState,
    pub stream_handle: u64,
    pub stream_generation: u32,
    pub identity: DeliveryIdentityV1,
    pub expires_ns: u64,
    pub receipt: DeliveryReceiptV1,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum DedupLookupV1 {
    CachedAck(DeliveryReceiptV1),
    CachedNack(DeliveryReceiptV1),
    LogicallyExpired,
}

impl DedupEntryV1 {
    pub fn lookup(
        self,
        now_ns: u64,
        stream_handle: u64,
        stream_generation: u32,
        identity: DeliveryIdentityV1,
    ) -> Result<DedupLookupV1, Reject> {
        if self.stream_handle != stream_handle || self.stream_generation != stream_generation {
            return Err(Reject::Generation);
        }
        if self.identity.sequence != identity.sequence ||
            self.identity.stream_epoch != identity.stream_epoch {
            return Err(Reject::Sequence);
        }
        if self.identity.message_id != identity.message_id ||
            self.identity.payload_digest != identity.payload_digest {
            return Err(Reject::PayloadSubstitution);
        }
        if now_ns >= self.expires_ns {
            return Ok(DedupLookupV1::LogicallyExpired);
        }
        match self.state {
            DedupState::CommittedAck => Ok(DedupLookupV1::CachedAck(self.receipt)),
            DedupState::DefiniteNack => Ok(DedupLookupV1::CachedNack(self.receipt)),
            _ => Err(Reject::State),
        }
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct BoundedAllocatorV1 {
    pub used: u32,
    pub capacity: u32,
}

impl BoundedAllocatorV1 {
    pub fn reserve(&mut self) -> Result<u32, Reject> {
        if self.used >= self.capacity {
            return Err(Reject::Capacity);
        }
        let next = self.used.checked_add(1).ok_or(Reject::Capacity)?;
        self.used = next;
        Ok(next)
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DedupLinksV1 {
    pub left_index_plus_one: u32,
    pub right_index_plus_one: u32,
    pub expiry_next_index_plus_one: u32,
    pub red: bool,
}

pub fn pack_dedup_links(links: DedupLinksV1) -> Result<u64, Reject> {
    if links.left_index_plus_one > DEDUP_ROW_CAPACITY ||
        links.right_index_plus_one > DEDUP_ROW_CAPACITY ||
        links.expiry_next_index_plus_one > DEDUP_ROW_CAPACITY {
        return Err(Reject::Link);
    }
    Ok(links.left_index_plus_one as u64 |
        (links.right_index_plus_one as u64) << 20 |
        (links.expiry_next_index_plus_one as u64) << 40 |
        (links.red as u64) << 60)
}

pub fn unpack_dedup_links(raw: u64) -> Result<DedupLinksV1, Reject> {
    if raw >> 61 != 0 {
        return Err(Reject::Link);
    }
    let links = DedupLinksV1 {
        left_index_plus_one: (raw & 0x000f_ffff) as u32,
        right_index_plus_one: ((raw >> 20) & 0x000f_ffff) as u32,
        expiry_next_index_plus_one: ((raw >> 40) & 0x000f_ffff) as u32,
        red: raw & (1 << 60) != 0,
    };
    if links.left_index_plus_one > DEDUP_ROW_CAPACITY ||
        links.right_index_plus_one > DEDUP_ROW_CAPACITY ||
        links.expiry_next_index_plus_one > DEDUP_ROW_CAPACITY {
        return Err(Reject::Link);
    }
    Ok(links)
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DedupWheelBucketV1 {
    pub expiry_epoch_second: u64,
    pub head_index_plus_one: u32,
    pub count: u32,
}

impl DedupWheelBucketV1 {
    pub fn insert(
        &mut self,
        expires_ns: u64,
        row_index_plus_one: u32,
    ) -> Result<u64, Reject> {
        if row_index_plus_one == 0 || row_index_plus_one > DEDUP_ROW_CAPACITY {
            return Err(Reject::Link);
        }
        if (self.expiry_epoch_second == 0) !=
            (self.head_index_plus_one == 0 && self.count == 0) ||
            self.head_index_plus_one > DEDUP_ROW_CAPACITY {
            return Err(Reject::State);
        }
        let epoch = dedup_expiry_epoch(expires_ns)?;
        if self.expiry_epoch_second != 0 && self.expiry_epoch_second != epoch {
            return Err(Reject::Epoch);
        }
        let next_count = self.count.checked_add(1).ok_or(Reject::Capacity)?;
        self.expiry_epoch_second = epoch;
        self.head_index_plus_one = row_index_plus_one;
        self.count = next_count;
        Ok(epoch % DEDUP_WHEEL_BUCKETS)
    }
}

pub fn dedup_expiry_epoch(expires_ns: u64) -> Result<u64, Reject> {
    expires_ns
        .checked_add(999_999_999)
        .map(|value| value / 1_000_000_000)
        .filter(|value| *value != 0)
        .ok_or(Reject::Epoch)
}

pub fn retry_wheel_bucket(deadline_ns: u64) -> u64 {
    (deadline_ns / RETRY_WHEEL_QUANTUM_NS) % RETRY_WHEEL_BUCKETS
}

fn valid_status_detail(status: WireStatus, detail: WireDetail) -> bool {
    matches!(
        (status, detail),
        (WireStatus::MailboxFull, WireDetail::MailboxCount) |
            (WireStatus::MailboxFull, WireDetail::MailboxBytes) |
            (WireStatus::MessageTooLarge, WireDetail::DecodeLimit) |
            (WireStatus::TargetExited, WireDetail::TargetLifecycle) |
            (WireStatus::Invalid, WireDetail::Schema) |
            (WireStatus::Stale, WireDetail::TargetLifecycle) |
            (WireStatus::ProtocolMismatch, WireDetail::Schema) |
            (WireStatus::ResourceExhausted, WireDetail::ResourceCredit) |
            (WireStatus::RuntimeError, WireDetail::Internal) |
            (WireStatus::Canceled, WireDetail::Cancel) |
            (WireStatus::Shutdown, WireDetail::Shutdown)
    )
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
