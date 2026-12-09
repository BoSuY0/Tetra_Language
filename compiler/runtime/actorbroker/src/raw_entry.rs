#![cfg_attr(not(test), no_std)]
#![forbid(unsafe_op_in_unsafe_fn)]

#[path = "arena.rs"]
pub mod arena;
#[path = "rings.rs"]
pub mod rings;
#[path = "seccomp.rs"]
pub mod seccomp;
#[path = "seccomp_materialize.rs"]
pub mod seccomp_materialize;
#[path = "workers.rs"]
pub mod workers;

#[cfg(tetra_v1_070)]
#[path = "local_ipc.rs"]
pub mod local_ipc;
#[cfg(tetra_v1_071)]
#[path = "membership.rs"]
pub mod membership;
#[cfg(tetra_v1_072)]
#[path = "delivery.rs"]
pub mod delivery;
#[cfg(tetra_v1_073_handoff)]
#[path = "credential_handoff.rs"]
pub mod credential_handoff;
#[cfg(tetra_v1_073_signer)]
#[path = "locked_signer.rs"]
pub mod locked_signer;
#[cfg(tetra_v1_073_tls)]
#[path = "transport_security.rs"]
pub mod transport_security;
#[cfg(tetra_v1_073r)]
#[path = "remote_lifecycle.rs"]
pub mod remote_lifecycle;

pub const SUBSTRATE_ABI_VERSION: u32 = 1;
pub const NETWORK_ADMISSION_CLOSED: bool = true;
pub const PRODUCTION_NETWORK_SEMANTICS: bool = false;
pub const PRODUCTION_SIGNER: bool = false;
pub const READY: bool = false;

#[repr(C)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SubstrateContractV1 {
    pub abi_version: u32,
    pub arena_bytes: u64,
    pub control_ring_cells: u32,
    pub work_ring_cells: u32,
    pub result_ring_cells: u32,
    pub worker_maximum: u32,
    pub worker_stack_bytes: u64,
    pub worker_shadow_bytes: u64,
    pub post_ready_growth: u32,
    pub network_admission_closed: u32,
}

pub const fn substrate_contract_v1() -> SubstrateContractV1 {
    SubstrateContractV1 {
        abi_version: SUBSTRATE_ABI_VERSION,
        arena_bytes: arena::ARENA_BYTES,
        control_ring_cells: rings::CONTROL_RING_CELLS,
        work_ring_cells: rings::WORK_RING_CELLS,
        result_ring_cells: rings::RESULT_RING_CELLS,
        worker_maximum: workers::WORKER_MAXIMUM,
        worker_stack_bytes: workers::ACTIVE_STACK_BYTES,
        worker_shadow_bytes: workers::SHADOW_STACK_BYTES,
        post_ready_growth: 0,
        network_admission_closed: 1,
    }
}

#[no_mangle]
pub extern "C" fn tetra_broker_substrate_contract_v1() -> SubstrateContractV1 {
    substrate_contract_v1()
}
