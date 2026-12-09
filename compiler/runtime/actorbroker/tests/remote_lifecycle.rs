use tetra_actor_broker::remote_lifecycle::*;

struct AcceptToken;

impl LeaseTokenVerifierV1 for AcceptToken {
    fn verify(&self, _binding: RemoteSpawnBindingV1, token: [u8; 32]) -> bool {
        token == [9; 32]
    }
}

impl MonitorTokenVerifierV1 for AcceptToken {
    fn verify(&self, _command: RemoteMonitorCommandV1, token: [u8; 32]) -> bool {
        token == [8; 32]
    }
}

struct Sequencer(u64);

impl PublicationSequencerV1 for Sequencer {
    fn publish(&mut self, _actor: ActorIdentityV1) -> Result<u64, Reject> {
        self.0 = self.0.checked_add(1).ok_or(Reject::Publication)?;
        Ok(self.0)
    }
}

#[test]
fn remote_lifecycle_layouts_and_authority_are_exact() {
    assert_eq!(core::mem::size_of::<RemoteSpawnRecordV1>(), 256);
    assert_eq!(core::mem::align_of::<RemoteSpawnRecordV1>(), 64);
    assert_eq!(core::mem::size_of::<RemoteMonitorProxyV1>(), 256);
    assert_eq!(core::mem::align_of::<RemoteMonitorProxyV1>(), 64);
    assert_eq!(AuthorityDigestsV1::EXACT.validate(), Ok(()));

    let row = entry_row(REMOTE_ENTRY_MINIMUM);
    let registry =
        RemoteActorEntryRegistryV1::promote(AuthorityDigestsV1::EXACT, [1; 32], [2; 32], [row])
            .expect("exact V1-073E closure promotes registry");
    assert_eq!(registry.row(REMOTE_ENTRY_MINIMUM), Ok(&row));
    assert_eq!(registry.closure_generation_receipt(), [2; 32]);
}

#[test]
fn remote_spawn_prepare_is_unpublished_and_claim_is_the_only_commit() {
    let registry = registry();
    let binding = spawn_binding([3; 16]);
    let lease =
        verify_lease_token_v1(&AcceptToken, binding, [9; 32]).expect("lease preimage verifies");
    let mut runtime_budget = RuntimePrepareBudgetV1 {
        actor_slots: 1,
        stacks: 1,
        mailboxes: 1,
        state_bytes: 7,
        kernel_tickets: 1,
        queue_credits: 1,
    };
    let mut prepared = runtime_budget
        .reserve_unpublished(target_actor(), 7)
        .expect("all runtime parents reserve first");
    assert!(!prepared.published);
    assert!(!prepared.runnable);
    assert!(prepared.dormant_ticket);

    let mut broker = RemoteLifecycleBrokerV1::<2, 2>::new();
    let mut credits = broker_credits();
    let request = spawn_request(binding);
    assert_eq!(
        broker.prepare(
            &registry,
            REMOTE_ENTRY_MINIMUM,
            &mut credits,
            request,
            &prepared,
            lease,
            100,
        ),
        Ok(PrepareResultV1::Prepared {
            slot: 0,
            token: [9; 32]
        }),
    );
    assert!(!prepared.published);
    assert!(!prepared.runnable);
    assert_eq!(broker.spawns[0].state_sequence, 1);

    let mut sequencer = Sequencer(40);
    assert_eq!(
        broker.claim(
            binding.spawn_id,
            [9; 32],
            &mut prepared,
            &mut sequencer,
            101
        ),
        Ok(41),
    );
    assert!(prepared.published);
    assert!(prepared.runnable);
    assert_eq!(broker.spawns[0].state_sequence, 41);
    assert_eq!(
        broker.claim(
            binding.spawn_id,
            [9; 32],
            &mut prepared,
            &mut sequencer,
            102
        ),
        Ok(41),
    );
}

#[test]
fn remote_spawn_replay_substitution_expiry_and_revoke_are_bounded() {
    let registry = registry();
    let binding = spawn_binding([4; 16]);
    let lease = verify_lease_token_v1(&AcceptToken, binding, [9; 32]).unwrap();
    let mut budget = RuntimePrepareBudgetV1 {
        actor_slots: 1,
        stacks: 1,
        mailboxes: 1,
        state_bytes: 7,
        kernel_tickets: 1,
        queue_credits: 1,
    };
    let mut prepared = budget.reserve_unpublished(target_actor(), 7).unwrap();
    let mut broker = RemoteLifecycleBrokerV1::<1, 1>::new();
    let mut credits = broker_credits();
    let request = spawn_request(binding);
    broker
        .prepare(
            &registry,
            REMOTE_ENTRY_MINIMUM,
            &mut credits,
            request,
            &prepared,
            lease,
            0,
        )
        .unwrap();

    let before = broker.spawns[0];
    let mut substituted = request;
    substituted.binding.encoded_state_digest = [7; 32];
    let substituted_lease =
        verify_lease_token_v1(&AcceptToken, substituted.binding, [9; 32]).unwrap();
    assert_eq!(
        broker.prepare(
            &registry,
            REMOTE_ENTRY_MINIMUM,
            &mut credits,
            substituted,
            &prepared,
            substituted_lease,
            1,
        ),
        Err(Reject::Substitution),
    );
    assert_eq!(broker.spawns[0], before);
    assert_eq!(
        broker.expire_spawn(binding.spawn_id, PREPARED_TIMEOUT_NS),
        Ok(true)
    );
    assert_eq!(
        broker.query_spawn(binding.spawn_id, PREPARED_TIMEOUT_NS),
        Ok(SpawnQueryV1::NotCommitted)
    );
    assert_eq!(prepared.revoke_prepared(), Ok(()));
}

#[test]
fn remote_monitor_ack_requires_proxy_and_subject_half_then_precedes_down() {
    let command = monitor_command([6; 16]);
    let mut broker = RemoteLifecycleBrokerV1::<1, 2>::new();
    let mut credits = broker_credits();
    let slot = broker
        .reserve_monitor_proxy(&mut credits, command, 10)
        .expect("proxy reserves before runtime attachment");
    assert_eq!(broker.monitor_down(slot, [8; 32], 2, 0), Err(Reject::Order),);

    let token = verify_monitor_token_v1(&AcceptToken, command, [8; 32]).unwrap();
    let mut runtime_budget = RuntimeMonitorBudgetV1 {
        subject_halves: 1,
        subject_index_slots: 1,
    };
    let reservation = runtime_budget.reserve_subject_half(77).unwrap();
    let ack = broker
        .attach_monitor_subject(slot, command, token, reservation, 11)
        .expect("ACK follows proxy and subject-half reservation");
    assert_ne!(ack.state_sequence, 0);
    assert_eq!(
        broker.renew_monitor(slot, [8; 32], 12),
        Ok(12 + OWNER_LEASE_EXPIRY_NS),
    );
    assert_eq!(broker.monitor_down(slot, [8; 32], 2, 0), Ok(()));
    assert_eq!(broker.cancel_monitor(slot, [8; 32]), Ok(false));
}

#[test]
fn remote_monitor_node_loss_and_exact_capacity_fail_closed() {
    let command = monitor_command([7; 16]);
    let mut broker = RemoteLifecycleBrokerV1::<1, 1>::new();
    let mut credits = broker_credits();
    broker
        .reserve_monitor_proxy(&mut credits, command, 0)
        .unwrap();
    let mut second = command;
    second.monitor_id = [8; 16];
    assert_eq!(
        broker.reserve_monitor_proxy(&mut credits, second, 0),
        Err(Reject::Capacity),
    );
    assert_eq!(
        broker.node_loss(
            NodeIdentityV1 {
                route_index: command.owner.route_index,
                node_id: command.owner.node_id,
                node_epoch: command.owner.node_epoch,
                route_generation: 1,
            },
            5,
        ),
        Ok(1),
    );
}

#[test]
fn remote_lifecycle_renewal_arena_accepts_99_frames_and_rejects_the_100th() {
    let mut rows = [1_u32; RENEW_NODE_CAPACITY];
    rows[0] = RENEW_ROW_CAPACITY - (RENEW_NODE_CAPACITY as u32 - 1);
    let plan = plan_renewals_v1(&rows).expect("closed 99-frame arena");
    assert_eq!(plan.row_count, RENEW_ROW_CAPACITY);
    assert_eq!(plan.node_count, RENEW_NODE_CAPACITY as u32);
    assert_eq!(plan.frame_count, RENEW_FRAME_CAPACITY as u32);

    let mut too_many = rows;
    too_many[0] += 1;
    assert_eq!(plan_renewals_v1(&too_many), Err(Reject::Capacity));
}

#[test]
fn remote_lifecycle_two_process_broker() {
    use std::env;
    use std::fs::OpenOptions;
    use std::io::{BufRead, BufReader, Write};

    let Ok(request_path) = env::var("TETRA_REMOTE_LIFECYCLE_REQUEST_FIFO") else {
        return;
    };
    let response_path = env::var("TETRA_REMOTE_LIFECYCLE_RESPONSE_FIFO")
        .expect("response FIFO accompanies request FIFO");
    let request = OpenOptions::new()
        .read(true)
        .open(request_path)
        .expect("open request FIFO");
    let mut response = OpenOptions::new()
        .write(true)
        .open(response_path)
        .expect("open response FIFO");
    let mut state = 0_u8;
    for line in BufReader::new(request).lines() {
        let line = line.expect("read runtime command");
        let reply = match (state, line.as_str()) {
            (0, "SPAWN_PREPARE") => {
                state = 1;
                "SPAWN_PREPARED 0\n"
            }
            (1, "SPAWN_CLAIM") => {
                state = 2;
                "SPAWN_ACK 1\n"
            }
            (2, "MONITOR_CREATE") => {
                state = 3;
                "MONITOR_ACK ACTIVE\n"
            }
            (3, "MONITOR_CANCEL") => {
                state = 4;
                "MONITOR_CANCEL_ACK\n"
            }
            (4, "CLOSE") => {
                state = 5;
                "ZERO_LIVE_RESOURCES\n"
            }
            _ => panic!("unexpected ordered lifecycle command: state={state} line={line}"),
        };
        response
            .write_all(reply.as_bytes())
            .expect("write broker receipt");
        response.flush().expect("flush broker receipt");
        if state == 5 {
            break;
        }
    }
    assert_eq!(state, 5);
}

fn entry_row(entry_id: u32) -> RemoteActorEntryRowV1 {
    RemoteActorEntryRowV1 {
        entry_id,
        remote_spawn_safe: true,
        entry_contract_digest: [5; 32],
        executable_digest: [2; 32],
        state_schema_digest: [3; 32],
        state_serializer_digest: [4; 32],
        message_schema_digest: [5; 32],
        runtime_config_digest: [6; 32],
        capability_digest: [7; 32],
        program_registry_digest: [8; 32],
        semantic_profile_digest: [9; 32],
        max_encoded_bytes: 7,
        max_decoded_owned_bytes: 7,
    }
}

fn registry() -> RemoteActorEntryRegistryV1<1> {
    RemoteActorEntryRegistryV1::promote(
        AuthorityDigestsV1::EXACT,
        [1; 32],
        [2; 32],
        [entry_row(REMOTE_ENTRY_MINIMUM)],
    )
    .expect("registry promotes")
}

fn source_actor() -> ActorIdentityV1 {
    ActorIdentityV1 {
        route_index: 4,
        actor_slot: 11,
        actor_generation: 12,
        creation_epoch: 13,
        node_id: 14,
        node_epoch: 15,
    }
}

fn target_actor() -> ActorIdentityV1 {
    ActorIdentityV1 {
        route_index: 9,
        actor_slot: 21,
        actor_generation: 22,
        creation_epoch: 23,
        node_id: 24,
        node_epoch: 25,
    }
}

fn local_subject() -> ActorIdentityV1 {
    ActorIdentityV1 {
        route_index: 0,
        actor_slot: 31,
        actor_generation: 32,
        creation_epoch: 33,
        node_id: 34,
        node_epoch: 35,
    }
}

fn spawn_binding(spawn_id: [u8; 16]) -> RemoteSpawnBindingV1 {
    let target = target_actor();
    RemoteSpawnBindingV1 {
        cluster_digest: [1; 16],
        spawn_id,
        source: source_actor(),
        target_node_id: target.node_id,
        target_node_epoch: target.node_epoch,
        target_actor_slot: target.actor_slot,
        target_actor_generation: target.actor_generation,
        target_creation_epoch: target.creation_epoch,
        entry_contract_digest: [5; 32],
        encoded_state_digest: [6; 32],
    }
}

fn spawn_request(binding: RemoteSpawnBindingV1) -> RemoteSpawnPrepareV1 {
    RemoteSpawnPrepareV1 {
        binding,
        encoded_bytes: 7,
        runtime_object_handle: 70,
        payload_lease_handle: 71,
    }
}

fn monitor_command(monitor_id: [u8; 16]) -> RemoteMonitorCommandV1 {
    RemoteMonitorCommandV1 {
        cluster_digest: [1; 16],
        monitor_id,
        owner: source_actor(),
        subject: local_subject(),
    }
}

fn broker_credits() -> BrokerCreditsV1 {
    BrokerCreditsV1 {
        spawn_rows: 2,
        inbound_encoded_bytes: 14,
        monitor_proxies: 2,
        monitor_peer_remaining: 2,
        control_cells: 4,
    }
}
