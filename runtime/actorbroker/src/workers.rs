use core::mem::{align_of, size_of};

pub const WORKER_MINIMUM: u32 = 1;
pub const WORKER_MAXIMUM: u32 = 4;
pub const ACTIVE_STACK_BYTES: u64 = 2_097_152;
pub const SHADOW_STACK_BYTES: u64 = 2_097_152;
pub const LOW_GUARD_BYTES: u64 = 65_536;
pub const HIGH_GUARD_BYTES: u64 = 65_536;
pub const TLS_TCB_TAIL_MAX: u64 = 65_536;
pub const PAGE_PAD_MAX: u64 = 4_095;
pub const WORKER_SCRATCH_BYTES: u64 = 262_144;

#[repr(C)]
#[derive(Clone, Copy)]
pub struct WorkerDescriptorV1 {
    pub abi_size: u32,
    pub abi_version: u32,
    pub ordinal: u32,
    pub worker_count: u32,
    pub generation: u64,
    pub reservation_base: u64,
    pub reservation_bytes: u64,
    pub low_guard_base: u64,
    pub low_guard_bytes: u64,
    pub active_stack_base: u64,
    pub active_stack_bytes: u64,
    pub tls_tcb_tail_bytes: u64,
    pub page_pad_bytes: u64,
    pub high_guard_base: u64,
    pub high_guard_bytes: u64,
    pub start_routine: u64,
    pub start_arg: u64,
    pub entry_receipt_ptr: u64,
    pub entry_receipt_generation: u64,
    pub geometry_digest: [u8; 32],
    pub pad_canary_seed: [u8; 32],
    pub reserved_zero: [u8; 24],
}

#[repr(C)]
#[derive(Clone, Copy)]
pub struct WorkerEntryReceiptV1 {
    pub abi_size: u32,
    pub abi_version: u32,
    pub ordinal: u32,
    pub worker_count: u32,
    pub generation: u64,
    pub descriptor_ptr: u64,
    pub normal_base: u64,
    pub normal_extent: u64,
    pub entry_rsp: u64,
    pub shadow_base: u64,
    pub shadow_extent: u64,
    pub entry_ssp: u64,
    pub pthread_pd: u64,
    pub tls_self: u64,
    pub status_word: u64,
    pub disable_shstk_rc: i64,
    pub enable_wrss_rc: i64,
    pub geometry_digest: [u8; 32],
    pub reserved_zero: [u8; 32],
    pub state: u64,
}

pub const fn worker_count(affinity_count: u32, quota_count: u32) -> u32 {
    let available = if affinity_count < quota_count {
        affinity_count
    } else {
        quota_count
    };
    if available < WORKER_MINIMUM {
        WORKER_MINIMUM
    } else if available > WORKER_MAXIMUM {
        WORKER_MAXIMUM
    } else {
        available
    }
}

pub const fn reservation_bytes(tls_tcb_tail: u64) -> Option<u64> {
    if tls_tcb_tail == 0 || tls_tcb_tail > TLS_TCB_TAIL_MAX {
        return None;
    }
    let unpadded = ACTIVE_STACK_BYTES + tls_tcb_tail;
    let rounded = (unpadded + PAGE_PAD_MAX) & !PAGE_PAD_MAX;
    Some(LOW_GUARD_BYTES + rounded + HIGH_GUARD_BYTES)
}

pub const fn abi_is_exact() -> bool {
    size_of::<WorkerDescriptorV1>() == 224
        && align_of::<WorkerDescriptorV1>() == 8
        && size_of::<WorkerEntryReceiptV1>() == 192
        && align_of::<WorkerEntryReceiptV1>() == 8
}

const _: () = assert!(abi_is_exact());
