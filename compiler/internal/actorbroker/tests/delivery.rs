use tetra_actor_broker::delivery::*;

#[test]
fn pre_handoff_failure_returns_original_and_releases_only_encoded_copy() {
    let mut record = delivery_record();
    let mut owner = SourceOwnerV1::parked(77);
    record.queue().expect("record queues");
    assert_eq!(
        record.complete_pre_handoff(&mut owner),
        Ok(LocalDeliveryResultV1::Definite),
    );
    assert_eq!(owner.state, OwnerState::Returned);
    assert_eq!(record.encoded_copy_handle, 0);
    assert_eq!(record.state, DeliveryState::Completed);

    let completed_record = record;
    let completed_owner = owner;
    assert_eq!(
        record.complete_pre_handoff(&mut owner),
        Err(Reject::State),
    );
    assert_eq!(record, completed_record);
    assert_eq!(owner, completed_owner);
}

#[test]
fn handed_off_is_the_only_ambiguity_boundary_and_never_moves_back() {
    let mut record = delivery_record();
    let mut owner = SourceOwnerV1::parked(77);
    record.queue().expect("queue");
    let queued = record;
    assert_eq!(record.mark_first_write(), Err(Reject::State));
    assert_eq!(record, queued);

    record
        .hand_off_before_first_write()
        .expect("full-control handoff");
    assert_eq!(record.state, DeliveryState::HandedOff);
    assert!(!record.socket_write_started);
    record.mark_first_write().expect("first write follows handoff");
    assert_eq!(record.state, DeliveryState::WaitAck);
    assert_eq!(
        record.complete_uncertain(&mut owner),
        Ok(LocalDeliveryResultV1::DeliveryIndeterminate),
    );
    assert_eq!(owner.state, OwnerState::Returned);
    assert_eq!(record.state, DeliveryState::Completed);
}

#[test]
fn ack_requires_receiver_commit_and_commits_source_once() {
    let identity = delivery_identity();
    assert_eq!(
        commit_mailbox_v1(&DenyCommit, identity),
        Err(Reject::State),
    );
    let commit = commit_mailbox_v1(&AllowCommit, identity).expect("mailbox commit");
    let receipt = ack_after_mailbox_commit_v1(commit);
    assert_eq!(receipt.receiver_commit_sequence, 41);

    let mut record = handed_off_record();
    let mut owner = SourceOwnerV1::parked(77);
    assert_eq!(
        record.complete_receipt(&mut owner, receipt, WireDetail::None),
        Ok(LocalDeliveryResultV1::Sent),
    );
    assert_eq!(owner.state, OwnerState::Committed);
    assert_eq!(record.receiver_commit_sequence, 41);

    let done_record = record;
    let done_owner = owner;
    assert_eq!(
        record.complete_receipt(&mut owner, receipt, WireDetail::None),
        Err(Reject::State),
    );
    assert_eq!(record, done_record);
    assert_eq!(owner, done_owner);
}

#[test]
fn nack_is_definite_and_wire_status_eight_is_impossible() {
    let identity = delivery_identity();
    let nack = DeliveryReceiptV1 {
        message_id: identity.message_id,
        stream_epoch: identity.stream_epoch,
        sequence: identity.sequence,
        status: WireStatus::MailboxFull,
        receiver_commit_sequence: 0,
        detail_digest: [9; 16],
    };
    let mut record = handed_off_record();
    let mut owner = SourceOwnerV1::parked(77);
    assert_eq!(
        record.complete_receipt(&mut owner, nack, WireDetail::MailboxCount),
        Ok(LocalDeliveryResultV1::Nack(WireStatus::MailboxFull)),
    );
    assert_eq!(owner.state, OwnerState::Returned);

    let mut raw = receipt_bytes(identity, 8, 0, [1; 16]);
    assert_eq!(DeliveryReceiptV1::parse(&raw), Err(Reject::WireIndeterminate));
    raw[32..36].copy_from_slice(&(WireStatus::Ok as u32).to_be_bytes());
    assert_eq!(
        DeliveryReceiptV1::parse(&raw)
            .expect("receipt parses")
            .validate_for(identity, WireDetail::None),
        Err(Reject::Receipt),
    );
}

#[test]
fn receipt_replay_or_substitution_does_not_mutate_sender() {
    let identity = delivery_identity();
    let mut wrong = ack_after_mailbox_commit_v1(
        commit_mailbox_v1(&AllowCommit, identity).expect("commit"),
    );
    wrong.sequence += 1;
    let mut record = handed_off_record();
    let mut owner = SourceOwnerV1::parked(77);
    let before_record = record;
    let before_owner = owner;
    assert_eq!(
        record.complete_receipt(&mut owner, wrong, WireDetail::None),
        Err(Reject::Identity),
    );
    assert_eq!(record, before_record);
    assert_eq!(owner, before_owner);
}

#[test]
fn retry_keeps_identity_and_stops_at_attempt_or_call_boundary() {
    let mut record = handed_off_record();
    let identity = record.identity;
    let jitter = verify_retry_jitter_v1(&AllowJitter, identity, 2, 99)
        .expect("verified jitter");
    record.schedule_retry(10, jitter).expect("retry schedules");
    assert_eq!(record.identity, identity);
    assert_eq!(record.attempt, 2);
    assert_eq!(record.next_retry_ns, 109);
    record.begin_retry(109).expect("deadline reached");
    assert_eq!(record.state, DeliveryState::HandedOff);

    record.attempt = 9;
    record.state = DeliveryState::WaitAck;
    let tenth = verify_retry_jitter_v1(&AllowJitter, identity, 10, 1)
        .expect("tenth attempt");
    record.schedule_retry(110, tenth).expect("tenth schedules");
    assert_eq!(verify_retry_jitter_v1(&AllowJitter, identity, 11, 0), Err(Reject::Attempt));

    let mut finished = handed_off_record();
    let mut owner = SourceOwnerV1::parked(77);
    finished
        .complete_uncertain(&mut owner)
        .expect("call returns indeterminate");
    let after_return = finished;
    let retry = verify_retry_jitter_v1(&AllowJitter, identity, 2, 0)
        .expect("jitter");
    assert_eq!(finished.schedule_retry(1, retry), Err(Reject::State));
    assert_eq!(finished, after_return);
}

#[test]
fn receive_window_reserves_all_credits_before_exposing_order() {
    let mut window = receive_window();
    let mut credits = receiver_credits();
    let second = ingress(2, [2; 16], [3; 32]);
    assert_eq!(
        admit_inbound_v1(&mut window, &mut credits, second, &[], 100),
        Ok(ReceiveDispositionV1::BufferedOutOfOrder),
    );
    assert_eq!(window.reorder_bitmap, 0b10);
    assert_eq!(window.buffered_count, 1);
    assert_eq!(credits.delivery_rows, 9);
    assert_eq!(credits.mailbox_slots, 9);
    assert_eq!(credits.decode_slots, 9);

    let existing = [BufferedIdentityV1 {
        sequence: 2,
        message_id: second.identity.message_id,
        payload_digest: second.identity.payload_digest,
    }];
    let before_window = window;
    let before_credits = credits;
    assert_eq!(
        admit_inbound_v1(&mut window, &mut credits, second, &existing, 101),
        Ok(ReceiveDispositionV1::CachedDuplicate),
    );
    assert_eq!(window, before_window);
    assert_eq!(credits, before_credits);

    let substituted = ingress(2, [8; 16], [3; 32]);
    assert_eq!(
        admit_inbound_v1(&mut window, &mut credits, substituted, &existing, 101),
        Err(Reject::PayloadSubstitution),
    );
    assert_eq!(window, before_window);
    assert_eq!(credits, before_credits);
}

#[test]
fn sequence_window_generation_and_credit_failures_preserve_state() {
    let cases = [
        (ingress(65, [2; 16], [3; 32]), Reject::Window),
        (
            IngressMessageV1 {
                stream_generation: 8,
                ..ingress(1, [2; 16], [3; 32])
            },
            Reject::Generation,
        ),
    ];
    for (message, rejection) in cases {
        let mut window = receive_window();
        let mut credits = receiver_credits();
        let before_window = window;
        let before_credits = credits;
        assert_eq!(
            admit_inbound_v1(&mut window, &mut credits, message, &[], 100),
            Err(rejection),
        );
        assert_eq!(window, before_window);
        assert_eq!(credits, before_credits);
    }

    let mut window = receive_window();
    let mut credits = receiver_credits();
    credits.decode_slots = 0;
    let before_window = window;
    let before_credits = credits;
    assert_eq!(
        admit_inbound_v1(
            &mut window,
            &mut credits,
            ingress(1, [2; 16], [3; 32]),
            &[],
            100,
        ),
        Err(Reject::Credit),
    );
    assert_eq!(window, before_window);
    assert_eq!(credits, before_credits);
}

#[test]
fn five_second_gap_deadline_is_inclusive_and_conserves_buffered_rows() {
    let mut window = receive_window();
    let mut credits = receiver_credits();
    admit_inbound_v1(
        &mut window,
        &mut credits,
        ingress(2, [2; 16], [3; 32]),
        &[],
        100,
    )
    .expect("out of order row");
    let deadline = 100 + GAP_DEADLINE_NS;
    let before = window;
    assert_eq!(window.expire_gap(deadline - 1), Err(Reject::Deadline));
    assert_eq!(window, before);
    assert_eq!(window.expire_gap(deadline), Ok(1));
    assert_eq!(window.state, StreamState::Failed);
    assert_eq!(window.buffered_count, 0);
    assert_eq!(window.reorder_bitmap, 0);
}

#[test]
fn dedup_exact_key_replays_receipt_and_expiry_tie_removes_authority() {
    let identity = delivery_identity();
    let receipt = ack_after_mailbox_commit_v1(
        commit_mailbox_v1(&AllowCommit, identity).expect("commit"),
    );
    let entry = DedupEntryV1 {
        state: DedupState::CommittedAck,
        stream_handle: 5,
        stream_generation: 7,
        identity,
        expires_ns: 100 + DEDUP_RETENTION_NS,
        receipt,
    };
    assert_eq!(
        entry.lookup(99, 5, 7, identity),
        Ok(DedupLookupV1::CachedAck(receipt)),
    );
    assert_eq!(
        entry.lookup(100 + DEDUP_RETENTION_NS, 5, 7, identity),
        Ok(DedupLookupV1::LogicallyExpired),
    );
    let mut substituted = identity;
    substituted.payload_digest[0] ^= 1;
    assert_eq!(
        entry.lookup(99, 5, 7, substituted),
        Err(Reject::PayloadSubstitution),
    );
    assert_eq!(
        entry.lookup(99, 5, 8, identity),
        Err(Reject::Generation),
    );
}

#[test]
fn caps_links_and_wheels_reject_cap_plus_one_before_mutation() {
    let mut delivery_rows = BoundedAllocatorV1 {
        used: DELIVERY_ROW_CAPACITY - 1,
        capacity: DELIVERY_ROW_CAPACITY,
    };
    assert_eq!(delivery_rows.reserve(), Ok(DELIVERY_ROW_CAPACITY));
    let delivery_full = delivery_rows;
    assert_eq!(delivery_rows.reserve(), Err(Reject::Capacity));
    assert_eq!(delivery_rows, delivery_full);

    let mut dedup_rows = BoundedAllocatorV1 {
        used: DEDUP_ROW_CAPACITY - 1,
        capacity: DEDUP_ROW_CAPACITY,
    };
    assert_eq!(dedup_rows.reserve(), Ok(DEDUP_ROW_CAPACITY));
    assert_eq!(dedup_rows.reserve(), Err(Reject::Capacity));

    let links = DedupLinksV1 {
        left_index_plus_one: DEDUP_ROW_CAPACITY,
        right_index_plus_one: 2,
        expiry_next_index_plus_one: 3,
        red: true,
    };
    let packed = pack_dedup_links(links).expect("maximum link packs");
    assert_eq!(unpack_dedup_links(packed), Ok(links));
    assert_eq!(unpack_dedup_links(packed | (1 << 61)), Err(Reject::Link));
    assert_eq!(
        pack_dedup_links(DedupLinksV1 {
            left_index_plus_one: DEDUP_ROW_CAPACITY + 1,
            ..links
        }),
        Err(Reject::Link),
    );

    let mut bucket = DedupWheelBucketV1 {
        expiry_epoch_second: 0,
        head_index_plus_one: 0,
        count: 0,
    };
    let first_epoch_ns = 121_000_000_000;
    assert_eq!(bucket.insert(first_epoch_ns, 1), Ok(0));
    let before = bucket;
    assert_eq!(bucket.insert(122_000_000_000, 2), Err(Reject::Epoch));
    assert_eq!(bucket, before);
    assert_eq!(DEDUP_RECLAIM_QUANTUM, 1_024);
    assert!(retry_wheel_bucket(30_000_000_000) < RETRY_WHEEL_BUCKETS);
}

#[test]
fn reconnect_is_bounded_identity_bound_and_clears_timers_on_cooldown() {
    assert_eq!(
        PeerReconnectV1::start(
            1,
            1,
            PeerRoleV1::Control,
            0,
            SignedPeerStatusV1::Draining,
            true,
            100,
        ),
        Err(Reject::State),
    );
    let mut reconnect = PeerReconnectV1::start(
        1,
        1,
        PeerRoleV1::Control,
        0,
        SignedPeerStatusV1::Active,
        true,
        100,
    )
    .expect("round starts");
    assert_eq!(reconnect.identity.round, 1);
    assert_eq!(reconnect.attempt, 1);
    let jitter = verify_reconnect_jitter_v1(
        &AllowReconnectJitter,
        reconnect.identity,
        2,
        10,
    )
    .expect("jitter");
    reconnect.schedule_retry(101, jitter).expect("retry waits");
    assert_eq!(reconnect.state, ReconnectStateV1::RetryWait);
    assert_eq!(reconnect.begin_retry(110), Err(Reject::Deadline));
    reconnect.begin_retry(111).expect("retry begins");
    assert_eq!(reconnect.state, ReconnectStateV1::Connecting);

    reconnect.attempt = RECONNECT_ATTEMPT_LIMIT;
    reconnect.enter_cooldown(200).expect("round exhausted");
    assert_eq!(reconnect.state, ReconnectStateV1::Cooldown);
    assert_eq!(reconnect.leg_deadline_ns, 0);
    assert_eq!(reconnect.retry_deadline_ns, 0);
    assert_eq!(reconnect.cooldown_deadline_ns, 200 + RECONNECT_COOLDOWN_NS);
}

#[test]
fn source_boundary_has_no_dynamic_retry_owner_or_wire_indeterminate_path() {
    assert_eq!(retry_cap_ns(2), Ok(100_000_000));
    assert_eq!(retry_cap_ns(10), Ok(5_000_000_000));
    assert_eq!(WireStatus::from_u32(8), Err(Reject::WireIndeterminate));

    let source = include_str!("../src/delivery.rs");
    for forbidden in ["HashMap", "Vec<", "std::net", "exactly-once execution"] {
        assert!(!source.contains(forbidden), "forbidden source: {forbidden}");
    }
}

fn delivery_identity() -> DeliveryIdentityV1 {
    DeliveryIdentityV1 {
        message_id: [2; 16],
        stream_epoch: 3,
        sequence: 1,
        payload_digest: [4; 32],
    }
}

fn delivery_record() -> DeliveryRecordV1 {
    DeliveryRecordV1::new(1, delivery_identity(), 0, 66, 77)
        .expect("delivery record")
}

fn handed_off_record() -> DeliveryRecordV1 {
    let mut record = delivery_record();
    record.queue().expect("queue");
    record.hand_off_before_first_write().expect("handoff");
    record.mark_first_write().expect("write");
    record
}

fn receive_window() -> ReceiveWindowV1 {
    ReceiveWindowV1 {
        stream_handle: 5,
        stream_generation: 7,
        stream_epoch: 3,
        state: StreamState::Open,
        sequence_base: 1,
        reorder_bitmap: 0,
        buffered_count: 0,
        gap_deadline_ns: 0,
    }
}

fn receiver_credits() -> ReceiverCreditsV1 {
    ReceiverCreditsV1 {
        delivery_rows: 10,
        payload_bytes: 10_000,
        mailbox_slots: 10,
        decode_slots: 10,
    }
}

fn ingress(
    sequence: u64,
    message_id: [u8; 16],
    payload_digest: [u8; 32],
) -> IngressMessageV1 {
    IngressMessageV1 {
        stream_handle: 5,
        stream_generation: 7,
        identity: DeliveryIdentityV1 {
            message_id,
            stream_epoch: 3,
            sequence,
            payload_digest,
        },
        payload_bytes: 100,
    }
}

struct AllowCommit;

impl MailboxCommitterV1 for AllowCommit {
    fn commit(&self, _identity: DeliveryIdentityV1) -> Option<u64> {
        Some(41)
    }
}

struct DenyCommit;

impl MailboxCommitterV1 for DenyCommit {
    fn commit(&self, _identity: DeliveryIdentityV1) -> Option<u64> {
        None
    }
}

struct AllowJitter;

impl RetryJitterVerifierV1 for AllowJitter {
    fn verify(
        &self,
        _identity: DeliveryIdentityV1,
        _attempt: u32,
        cap_ns: u64,
        jitter_ns: u64,
    ) -> bool {
        jitter_ns <= cap_ns
    }
}

struct AllowReconnectJitter;

impl ReconnectJitterVerifierV1 for AllowReconnectJitter {
    fn verify(
        &self,
        _identity: ReconnectIdentityV1,
        _attempt: u32,
        cap_ns: u64,
        jitter_ns: u64,
    ) -> bool {
        jitter_ns <= cap_ns
    }
}

fn receipt_bytes(
    identity: DeliveryIdentityV1,
    status: u32,
    receiver_commit_sequence: u64,
    detail_digest: [u8; 16],
) -> [u8; 64] {
    let mut raw = [0u8; 64];
    raw[0..16].copy_from_slice(&identity.message_id);
    raw[16..24].copy_from_slice(&identity.stream_epoch.to_be_bytes());
    raw[24..32].copy_from_slice(&identity.sequence.to_be_bytes());
    raw[32..36].copy_from_slice(&status.to_be_bytes());
    raw[40..48].copy_from_slice(&receiver_commit_sequence.to_be_bytes());
    raw[48..64].copy_from_slice(&detail_digest);
    raw
}
