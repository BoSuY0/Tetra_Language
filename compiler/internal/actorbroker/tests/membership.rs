use tetra_actor_broker::membership::*;

#[test]
fn authority_bundle_requires_exact_seal_layout_and_signatures() {
    let raw = bundle_bytes(1, 2);
    let verified = verify_authority_bundle_v1(&AllowBundle, &raw)
        .expect("valid bundle");
    assert_eq!(verified.header().bundle_generation, 1);
    assert_eq!(verified.header().bootstrap_digest, [8; 32]);
    assert_eq!(verified.header().profile_digest, [9; 32]);

    assert_eq!(
        verify_authority_bundle_v1(&DenySeal, &raw),
        Err(Reject::Seal),
    );
    assert_eq!(
        verify_authority_bundle_v1(&DenyMembershipSignature, &raw),
        Err(Reject::Signature),
    );

    let mut malformed = raw.clone();
    malformed.push(0);
    assert_eq!(
        AuthorityBundleHeaderV1::parse(&malformed),
        Err(Reject::Size),
    );
    let mut bad_reserved = raw;
    let first_section = AUTHORITY_BUNDLE_HEADER_BYTES;
    bad_reserved[first_section + 6] = 1;
    assert_eq!(
        AuthorityBundleHeaderV1::parse(&bad_reserved),
        Err(Reject::Header),
    );
}

#[test]
fn authority_install_is_validate_then_publish_and_last_good_preserving() {
    let members = [local_member()];
    let routes = [local_route()];
    let mut state = install_state();
    let before = state;
    let candidate = verified_candidate(1, 1, 2, &members, &routes);
    let prepared = state
        .prepare_install(candidate, &[])
        .expect("candidate validates");
    assert_eq!(state, before, "prepare must not publish");
    state.publish(prepared);
    assert!(state.active);
    assert_eq!(state.bundle_generation, 1);
    assert_eq!(state.view_sequence, 1);

    let installed = state;
    let mut wrong_local = members;
    let mut wrong_local_routes = routes;
    wrong_local[0].node_epoch += 1;
    wrong_local_routes[0].node_epoch += 1;
    let rejected = verified_candidate(2, 2, 3, &wrong_local, &wrong_local_routes);
    assert_eq!(
        state.prepare_install(rejected, &[]),
        Err(Reject::LocalRow),
    );
    assert_eq!(state, installed);

    let skipped = verified_candidate(3, 2, 3, &members, &routes);
    assert_eq!(
        state.prepare_install(skipped, &[]),
        Err(Reject::Version),
    );
    assert_eq!(state, installed);
}

#[test]
fn equal_version_mutation_and_bundle_link_split_reject_without_publication() {
    let members = [local_member()];
    let routes = [local_route()];
    let mut state = install_state();
    let initial = verified_candidate(1, 1, 2, &members, &routes);
    let prepared = state.prepare_install(initial, &[]).expect("initial");
    state.publish(prepared);
    let installed = state;

    let mutated = verified_candidate(2, 1, 7, &members, &routes);
    assert_eq!(
        state.prepare_install(mutated, &[]),
        Err(Reject::Version),
    );
    assert_eq!(state, installed);

    let mut raw = bundle_bytes(2, 2);
    raw[224..256].copy_from_slice(&[3; 32]);
    let bundle = verify_authority_bundle_v1(&AllowBundle, &raw).expect("signed");
    let data = candidate_data(2, &members, &routes);
    let candidate = verify_authority_candidate_v1(&AllowCandidate, bundle, data)
        .expect("semantic proof");
    assert_eq!(
        state.prepare_install(candidate, &[]),
        Err(Reject::BundleLink),
    );
    assert_eq!(state, installed);
}

#[test]
fn bad_schema_floor_endpoint_and_remote_identity_reject_before_mutation() {
    let local = local_member();
    let local_route = local_route();
    let remote = MembershipRowV1 {
        node_id: 2,
        node_epoch: 20,
        status: MembershipStatus::Active,
        leaf_spki_digest: [12; 32],
        capability_digest: [13; 32],
    };
    let remote_route = RouteRowV1 {
        node_id: 2,
        node_epoch: 20,
        address: [2; 16],
        control_port: 2001,
        data_port: 2002,
        leaf_spki_digest: [12; 32],
        capability_digest: [13; 32],
    };
    let members = [local, remote];
    let routes = [local_route, remote_route];
    let state = install_state();

    let raw = bundle_bytes(1, 2);
    let bundle = verify_authority_bundle_v1(&AllowBundle, &raw).expect("bundle");
    let data = candidate_data(1, &members, &routes);
    assert!(matches!(
        verify_authority_candidate_v1(&DenyCandidate, bundle, data),
        Err(Reject::Schema),
    ));

    let mut wrong_endpoint = routes;
    wrong_endpoint[1].data_port = wrong_endpoint[1].control_port;
    let candidate = verified_candidate(1, 1, 2, &members, &wrong_endpoint);
    assert_eq!(
        state.prepare_install(candidate, &[]),
        Err(Reject::Endpoint),
    );

    let existing = [ExistingRouteIdentityV1 {
        cluster_digest: [1; 16],
        node_id: 2,
        node_epoch: 20,
        route_identity_digest: [14; 32],
        leaf_spki_digest: [99; 32],
        capability_digest: [13; 32],
    }];
    let candidate = verified_candidate(1, 1, 2, &members, &routes);
    assert_eq!(
        state.prepare_install(candidate, &existing),
        Err(Reject::Identity),
    );

    let mut wrong_floor = candidate_data(2, &members, &routes);
    wrong_floor.membership_version = 2;
    let raw = bundle_bytes(1, 2);
    let bundle = verify_authority_bundle_v1(&AllowBundle, &raw).expect("bundle");
    let candidate = verify_authority_candidate_v1(
        &AllowCandidate,
        bundle,
        wrong_floor,
    )
    .expect("semantic proof");
    assert_eq!(
        state.prepare_install(candidate, &[]),
        Err(Reject::Version),
    );
}

#[test]
fn node_1025_and_application_route_131072_backpressure() {
    let members = vec![local_member(); MAX_NODES + 1];
    let routes = vec![local_route(); MAX_NODES + 1];
    let candidate = verified_candidate(1, 1, 2, &members, &routes);
    assert_eq!(
        install_state().prepare_install(candidate, &[]),
        Err(Reject::Capacity),
    );

    let mut allocator = RouteAllocatorV1 {
        next_index: MAX_APPLICATION_ROUTES,
    };
    assert_eq!(allocator.reserve(), Ok(MAX_APPLICATION_ROUTES));
    let before = allocator;
    assert_eq!(allocator.reserve(), Err(Reject::Capacity));
    assert_eq!(allocator, before);
    assert_eq!(route_lookup_bucket([0xff; 32]), ROUTE_LOOKUP_BUCKETS - 1);
}

#[test]
fn route_tokens_are_process_local_and_identity_bound() {
    let token = ApplicationRouteTokenV1 {
        process_epoch: [1; 16],
        route_index: 7,
        route_generation: 3,
        node_id: 2,
        node_epoch: 20,
        route_identity_digest: [4; 32],
    };
    assert_eq!(token.validate([1; 16], 2, 20, [4; 32]), Ok(()));
    assert_eq!(
        token.validate([2; 16], 2, 20, [4; 32]),
        Err(Reject::Process),
    );
    assert_eq!(
        token.validate([1; 16], 3, 20, [4; 32]),
        Err(Reject::Identity),
    );
}

#[test]
fn heartbeat_replay_skip_and_identity_mismatch_do_not_mutate() {
    let mut member = active_member(100);
    assert_eq!(
        member.accept_heartbeat(
            100 + HEARTBEAT_INTERVAL_NS,
            2,
            20,
            1,
            1,
            1,
        ),
        Ok(HeartbeatOutcomeV1::Accepted),
    );
    let accepted = member;
    assert_eq!(
        member.accept_heartbeat(
            100 + 2 * HEARTBEAT_INTERVAL_NS,
            2,
            20,
            1,
            1,
            1,
        ),
        Err(Reject::Heartbeat),
    );
    assert_eq!(member, accepted);
    assert_eq!(
        member.accept_heartbeat(
            100 + 2 * HEARTBEAT_INTERVAL_NS,
            2,
            20,
            1,
            1,
            3,
        ),
        Err(Reject::Heartbeat),
    );
    assert_eq!(member, accepted);
    assert_eq!(
        member.accept_heartbeat(
            100 + 2 * HEARTBEAT_INTERVAL_NS,
            3,
            20,
            1,
            1,
            2,
        ),
        Err(Reject::Identity),
    );
    assert_eq!(member, accepted);
}

#[test]
fn deadline_wins_tie_and_down_event_is_generation_exact_once() {
    let mut member = active_member(100);
    let outcome = member
        .accept_heartbeat(
            100 + DOWN_AFTER_NS,
            2,
            20,
            1,
            1,
            1,
        )
        .expect("deadline is an ordered transition");
    let event = match outcome {
        HeartbeatOutcomeV1::Down(event) => event,
        HeartbeatOutcomeV1::Accepted => panic!("deadline must win"),
    };
    assert_eq!(member.state, NodeState::Down);
    assert_eq!(event.reason, NodeDownReason::HeartbeatTimeout);
    assert_eq!(event.outage_generation, 1);
    assert_eq!(member.advance_time(u64::MAX, NodeDownReason::HeartbeatTimeout), Ok(None));

    let mut gate = WatchDownGateV1 {
        route_generation: 9,
        delivered_outage_generation: 0,
    };
    assert_eq!(gate.admit(9, event), Ok(true));
    assert_eq!(gate.admit(9, event), Ok(false));
    let before = gate;
    assert_eq!(gate.admit(8, event), Err(Reject::Route));
    assert_eq!(gate, before);
}

#[test]
fn suspect_recovery_control_loss_and_signed_drain_follow_fixed_deadlines() {
    let mut member = active_member(100);
    member
        .advance_time(100 + SUSPECT_AFTER_NS, NodeDownReason::HeartbeatTimeout)
        .expect("suspect transition");
    assert_eq!(member.state, NodeState::Suspect);
    assert_eq!(
        member.accept_heartbeat(
            100 + SUSPECT_AFTER_NS + 1,
            2,
            20,
            1,
            1,
            1,
        ),
        Ok(HeartbeatOutcomeV1::Accepted),
    );
    assert_eq!(member.state, NodeState::Active);
    let down_deadline = member.down_deadline_ns;
    member.control_lost();
    assert_eq!(member.state, NodeState::Suspect);
    assert_eq!(member.down_deadline_ns, down_deadline);

    let mut draining = active_member(100);
    draining.begin_draining(500).expect("drain begins");
    assert_eq!(draining.state, NodeState::Draining);
    assert_eq!(
        draining.accept_heartbeat(600, 2, 20, 1, 1, 1),
        Ok(HeartbeatOutcomeV1::Accepted),
    );
    assert_eq!(draining.state, NodeState::Draining);
    let event = draining
        .advance_time(500 + DRAIN_AFTER_NS, NodeDownReason::SignedDrain)
        .expect("drain deadline")
        .expect("down event");
    assert_eq!(event.reason, NodeDownReason::SignedDrain);
}

#[test]
fn self_down_and_mirror_events_validate_before_mutation() {
    let mut member = active_member(100);
    let before = member;
    assert_eq!(
        member.accept_self_down(3, 20, 1),
        Err(Reject::Identity),
    );
    assert_eq!(member, before);
    let event = member
        .accept_self_down(2, 20, 1)
        .expect("authenticated self down");

    let mut mirror = application_mirror();
    let mirror_before = mirror;
    assert_eq!(
        mirror.apply_event([2; 16], event),
        Err(Reject::Process),
    );
    assert_eq!(mirror, mirror_before);
    assert_eq!(mirror.apply_event([1; 16], event), Ok(()));
    assert_eq!(mirror.state, RouteState::Down);
    let applied = mirror;
    assert_eq!(
        mirror.apply_event([1; 16], event),
        Err(Reject::Sequence),
    );
    assert_eq!(mirror, applied);
}

#[test]
fn priority_and_source_boundary_exclude_forbidden_membership_paths() {
    assert!(EventPriorityV1::AuthorityOrRevocation < EventPriorityV1::DownDeadline);
    assert!(EventPriorityV1::DownDeadline < EventPriorityV1::AuthenticatedIngress);
    assert_eq!(TD_005_D_DIGEST[0..4], [0x5d, 0x8e, 0x28, 0x6e]);

    let source = include_str!("../src/membership.rs");
    for forbidden in ["HashMap", "Vec<", "std::net", "gossip", "Dns", "DNS"] {
        assert!(!source.contains(forbidden), "forbidden source: {forbidden}");
    }
}

fn install_state() -> AuthorityInstallStateV1 {
    AuthorityInstallStateV1::new([8; 32], [9; 32], [10; 32], 1)
}

fn local_member() -> MembershipRowV1 {
    MembershipRowV1 {
        node_id: 1,
        node_epoch: 10,
        status: MembershipStatus::Active,
        leaf_spki_digest: [10; 32],
        capability_digest: [11; 32],
    }
}

fn local_route() -> RouteRowV1 {
    RouteRowV1 {
        node_id: 1,
        node_epoch: 10,
        address: [1; 16],
        control_port: 1001,
        data_port: 1002,
        leaf_spki_digest: [10; 32],
        capability_digest: [11; 32],
    }
}

fn candidate_data<'a>(
    membership_version: u64,
    members: &'a [MembershipRowV1],
    routes: &'a [RouteRowV1],
) -> AuthorityCandidateDataV1<'a> {
    AuthorityCandidateDataV1 {
        authority_epoch: 1,
        membership_version,
        route_version: membership_version,
        revocation_version: membership_version,
        membership_valid_from_s: 1,
        membership_valid_until_s: 100,
        now_wall_s: 2,
        local_node_id: 1,
        local_node_epoch: 10,
        cluster_digest: [1; 16],
        membership_rows: members,
        route_rows: routes,
    }
}

fn verified_candidate<'a>(
    bundle_generation: u64,
    membership_version: u64,
    membership_digest_byte: u8,
    members: &'a [MembershipRowV1],
    routes: &'a [RouteRowV1],
) -> VerifiedAuthorityCandidateV1<'a> {
    let raw = bundle_bytes(bundle_generation, membership_digest_byte);
    let bundle = verify_authority_bundle_v1(&AllowBundle, &raw).expect("bundle");
    verify_authority_candidate_v1(
        &AllowCandidate,
        bundle,
        candidate_data(membership_version, members, routes),
    )
    .expect("candidate")
}

fn active_member(hello_ack_ns: u64) -> MemberLivenessV1 {
    let mut member = MemberLivenessV1 {
        node_id: 2,
        node_epoch: 20,
        membership_version: 1,
        revocation_version: 1,
        cluster_digest: [1; 16],
        route_identity_digest: [2; 32],
        capability_digest: [3; 32],
        state: NodeState::Connecting,
        heartbeat_counter: 0,
        last_heartbeat_ns: 0,
        suspect_deadline_ns: 0,
        down_deadline_ns: 0,
        outage_generation: 0,
        state_sequence: 0,
    };
    member.activate(hello_ack_ns).expect("member activates");
    member
}

fn application_mirror() -> ApplicationRouteMirrorV1 {
    ApplicationRouteMirrorV1 {
        process_epoch: [1; 16],
        route_index: 1,
        route_generation: 9,
        state: RouteState::Live,
        state_sequence: 0,
        node_id: 2,
        node_epoch: 20,
        membership_version: 1,
        cluster_digest: [1; 16],
        route_identity_digest: [2; 32],
        capability_digest: [3; 32],
        outage_generation: 0,
    }
}

struct AllowBundle;

impl BundleVerifierV1 for AllowBundle {
    fn verify_seal(&self, exact_size: usize) -> bool {
        exact_size <= MAX_AUTHORITY_BUNDLE_BYTES
    }

    fn verify_section(
        &self,
        section: BundleSectionV1<'_>,
        bootstrap_digest: [u8; 32],
    ) -> bool {
        !section.jcs.is_empty() && section.signature == &[7; 64] &&
            section.digest != [0; 32] && bootstrap_digest != [0; 32]
    }
}

struct DenySeal;

impl BundleVerifierV1 for DenySeal {
    fn verify_seal(&self, _exact_size: usize) -> bool {
        false
    }

    fn verify_section(
        &self,
        _section: BundleSectionV1<'_>,
        _bootstrap_digest: [u8; 32],
    ) -> bool {
        true
    }
}

struct DenyMembershipSignature;

impl BundleVerifierV1 for DenyMembershipSignature {
    fn verify_seal(&self, _exact_size: usize) -> bool {
        true
    }

    fn verify_section(
        &self,
        section: BundleSectionV1<'_>,
        _bootstrap_digest: [u8; 32],
    ) -> bool {
        section.kind != BundleSectionKind::Membership
    }
}

struct AllowCandidate;

impl CandidateSemanticVerifierV1 for AllowCandidate {
    fn verify_candidate(
        &self,
        header: AuthorityBundleHeaderV1,
        candidate: AuthorityCandidateDataV1<'_>,
    ) -> bool {
        header.bundle_generation != 0 && !candidate.membership_rows.is_empty()
    }
}

struct DenyCandidate;

impl CandidateSemanticVerifierV1 for DenyCandidate {
    fn verify_candidate(
        &self,
        _header: AuthorityBundleHeaderV1,
        _candidate: AuthorityCandidateDataV1<'_>,
    ) -> bool {
        false
    }
}

fn bundle_bytes(bundle_generation: u64, membership_digest_byte: u8) -> Vec<u8> {
    let mut raw = vec![0u8; AUTHORITY_BUNDLE_HEADER_BYTES];
    raw[0..8].copy_from_slice(b"T4AUTH01");
    raw[8..10].copy_from_slice(&1u16.to_be_bytes());
    raw[10..12].copy_from_slice(&(AUTHORITY_BUNDLE_HEADER_BYTES as u16).to_be_bytes());
    let section_digests = [
        [1; 32],
        [membership_digest_byte; 32],
        [3; 32],
        [4; 32],
    ];
    let descriptor_offsets = [24usize, 32, 40, 48];
    for index in 0..4 {
        let offset = raw.len();
        let jcs = [b'{', b'0' + index as u8, b'}'];
        let logical_bytes = 8 + jcs.len() + 64;
        let section_bytes = (logical_bytes + 7) & !7;
        raw.resize(offset + section_bytes, 0);
        raw[offset..offset + 4].copy_from_slice(&(jcs.len() as u32).to_be_bytes());
        raw[offset + 4..offset + 6].copy_from_slice(&64u16.to_be_bytes());
        raw[offset + 8..offset + 8 + jcs.len()].copy_from_slice(&jcs);
        raw[offset + 8 + jcs.len()..offset + logical_bytes].fill(7);
        let descriptor = descriptor_offsets[index];
        raw[descriptor..descriptor + 4].copy_from_slice(&(offset as u32).to_be_bytes());
        raw[descriptor + 4..descriptor + 8]
            .copy_from_slice(&(section_bytes as u32).to_be_bytes());
    }
    let total_bytes = raw.len() as u64;
    raw[16..24].copy_from_slice(&total_bytes.to_be_bytes());
    raw[56..88].copy_from_slice(&section_digests[0]);
    raw[88..120].copy_from_slice(&section_digests[1]);
    raw[120..152].copy_from_slice(&section_digests[2]);
    raw[152..184].copy_from_slice(&section_digests[3]);
    raw[184..216].copy_from_slice(&[9; 32]);
    raw[216..224].copy_from_slice(&bundle_generation.to_be_bytes());
    raw[224..256].copy_from_slice(&[8; 32]);
    raw
}
