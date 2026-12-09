use core::mem::{align_of, size_of};
use core::sync::atomic::AtomicU64;

pub const ARENA_BYTES: u64 = 268_435_456;
pub const PAGE_BYTES: u32 = 4_096;
pub const DOMAIN_ROWS: u32 = 2_306;
pub const DOMAIN_MAPPING_BYTES: u64 = 151_552;
pub const DESCRIPTOR_ROWS: u32 = 64_489;
pub const DESCRIPTOR_MAPPING_BYTES: u64 = 4_128_768;
pub const ZERO_SENTINEL_BYTES: u64 = 4_096;
pub const PAYLOAD_BYTES: u64 = 264_146_944;
pub const MAX_TICKET_PARTICIPANTS: u32 = 5;
pub const MAX_BUDDY_ORDER: u32 = 11;

#[repr(C, align(64))]
pub struct ArenaHeaderV2 {
    pub magic: [u8; 8],
    pub abi_version: u32,
    pub struct_bytes: u32,
    pub state: AtomicU64,
    pub arena_base: u64,
    pub arena_bytes: u64,
    pub page_bytes: u32,
    pub payload_page_count: u32,
    pub domain_base: u64,
    pub domain_mapping_bytes: u64,
    pub domain_count: u32,
    pub domain_row_bytes: u32,
    pub descriptor_base: u64,
    pub descriptor_mapping_bytes: u64,
    pub descriptor_count: u32,
    pub descriptor_row_bytes: u32,
    pub zero_sentinel_base: u64,
    pub zero_sentinel_bytes: u64,
    pub payload_base: u64,
    pub payload_bytes: u64,
    pub next_ticket: AtomicU64,
    pub serving_ticket: AtomicU64,
    pub next_allocation_generation: AtomicU64,
    pub live_allocation_count: u64,
    pub live_requested_bytes: u64,
    pub live_actual_bytes: u64,
    pub high_water_requested_bytes: u64,
    pub high_water_actual_bytes: u64,
    pub seal_generation: u64,
    pub maximum_buddy_order: u32,
    pub maximum_ticket_participants: u32,
    pub free_heads: [u32; 12],
    pub free_counts: [u32; 12],
    pub layout_digest: [u8; 32],
    pub domain_registry_digest: [u8; 32],
    pub selected_symbol_digest: [u8; 32],
    pub allocator_projection_digest: [u8; 32],
    pub adapter_edge_manifest_digest: [u8; 32],
    pub class_limit_policy_digest: [u8; 32],
    pub reserved_zero: [u8; 3_600],
}

#[repr(C, align(64))]
pub struct ArenaDomainRowV2 {
    pub control: AtomicU64,
    pub domain_generation: u64,
    pub lease_generation: u64,
    pub handoff_generation: u64,
    pub live_requested_bytes: u64,
    pub live_actual_bytes: u64,
    pub live_allocation_count: u32,
    pub flags: u32,
    pub integrity_tag: u64,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct ArenaHandleV2 {
    pub base: u64,
    pub requested_bytes: u64,
    pub allocation_generation: u64,
    pub domain_generation: u64,
    pub domain_slot: u32,
    pub buddy_order: u16,
    pub flags: u16,
}

pub const fn layout_is_exact() -> bool {
    4_096 + DOMAIN_MAPPING_BYTES + DESCRIPTOR_MAPPING_BYTES + ZERO_SENTINEL_BYTES
        + PAYLOAD_BYTES
        == ARENA_BYTES
        && size_of::<ArenaHeaderV2>() == 4_096
        && align_of::<ArenaHeaderV2>() == 64
        && size_of::<ArenaDomainRowV2>() == 64
        && align_of::<ArenaDomainRowV2>() == 64
        && size_of::<ArenaHandleV2>() == 40
        && align_of::<ArenaHandleV2>() == 8
}

const _: () = assert!(layout_is_exact());
