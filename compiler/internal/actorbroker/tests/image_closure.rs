use tetra_actor_broker::arena;
use tetra_actor_broker::rings;
use tetra_actor_broker::seccomp;
use tetra_actor_broker::workers;
use tetra_actor_broker::{
    substrate_contract_v1, NETWORK_ADMISSION_CLOSED, PRODUCTION_NETWORK_SEMANTICS,
    PRODUCTION_SIGNER, READY,
};

#[test]
fn substrate_image_closure_is_fixed_and_network_closed() {
    let contract = substrate_contract_v1();
    assert_eq!(contract.arena_bytes, 268_435_456);
    assert_eq!(contract.control_ring_cells, 1_024);
    assert_eq!(contract.work_ring_cells, 256);
    assert_eq!(contract.result_ring_cells, 256);
    assert_eq!(contract.worker_maximum, 4);
    assert_eq!(contract.worker_stack_bytes, 2_097_152);
    assert_eq!(contract.worker_shadow_bytes, 2_097_152);
    assert!(NETWORK_ADMISSION_CLOSED);
    assert!(!PRODUCTION_NETWORK_SEMANTICS);
    assert!(!PRODUCTION_SIGNER);
    assert!(!READY);
}

#[test]
fn arena_and_worker_abis_have_exact_sizes() {
    assert!(arena::layout_is_exact());
    assert!(workers::abi_is_exact());
    assert_eq!(workers::worker_count(0, 0), 1);
    assert_eq!(workers::worker_count(32, 32), 4);
    assert_eq!(workers::reservation_bytes(0), None);
    assert!(workers::reservation_bytes(65_536).is_some());
}

#[test]
fn rings_reserve_result_credit_before_work() {
    assert!(rings::RESERVED_RESULT_CREDIT);
    assert!(rings::admission_has_result_credit(0, 0));
    assert!(!rings::admission_has_result_credit(256, 256));
    assert!(!rings::admission_has_result_credit(1, 0));
}

#[test]
fn seccomp_is_consumed_from_the_shared_v2_compiler() {
    assert_eq!(seccomp::OBJECT_BUNDLE_COUNT, 32);
    assert_eq!(seccomp::HISTORICAL_OBJECT_BUNDLE_COUNT, 20);
    assert!(seccomp::accepts_compiler_bundle(
        32,
        seccomp::COMPILER_PROJECTION_SHA256,
    ));
    assert!(!seccomp::accepts_compiler_bundle(
        20,
        seccomp::COMPILER_PROJECTION_SHA256,
    ));
    assert!(!seccomp::BROKER_SPECIFIC_CBPF_ENCODER);
}

#[test]
fn relink_liveness_patch_names_only_the_nonexecuting_note() {
    let patch = include_str!("../native/patches/glibc/0005-relink-liveness-note.patch");
    assert!(patch.contains("csu/tetra-relink-liveness.c"));
    assert!(patch.contains(".note.tetra.relink"));
    assert!(patch.contains("TETRA_RELINK_LIVENESS_V1=0"));
    assert!(!patch.contains("-z shstk"));
}
