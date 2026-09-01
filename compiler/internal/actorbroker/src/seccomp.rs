pub const COMPILER_PROJECTION_SHA256: &str =
    "a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f";
pub const OBJECT_BUNDLE_COUNT: u32 = 32;
pub const HISTORICAL_OBJECT_BUNDLE_COUNT: u32 = 20;
pub const BOOTSTRAP_RULE_COUNT: u32 = 61;
pub const WORKER_RULE_COUNT: u32 = 8;
pub const REACTOR_RULE_COUNT: u32 = 22;
pub const BROKER_SPECIFIC_CBPF_ENCODER: bool = false;

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum FilterRole {
    Bootstrap = 0,
    Common = 1,
    Worker = 2,
    Reactor = 3,
}

#[repr(C)]
#[derive(Clone, Copy)]
pub struct CompilerObjectRefV2 {
    pub object_ordinal: u32,
    pub instruction_count: u32,
    pub object_sha256: [u8; 32],
    pub semantic_ir_sha256: [u8; 32],
    pub relocation_table_sha256: [u8; 32],
}

pub const fn accepts_compiler_bundle(object_count: u32, projection: &str) -> bool {
    object_count == OBJECT_BUNDLE_COUNT && equal_projection(projection)
}

const fn equal_projection(value: &str) -> bool {
    let left = value.as_bytes();
    let right = COMPILER_PROJECTION_SHA256.as_bytes();
    if left.len() != right.len() {
        return false;
    }
    let mut index = 0;
    while index < left.len() {
        if left[index] != right[index] {
            return false;
        }
        index += 1;
    }
    true
}
