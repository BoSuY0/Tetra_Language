pub const CONTROL_RING_CELLS: u32 = 1_024;
pub const WORK_RING_CELLS: u32 = 256;
pub const RESULT_RING_CELLS: u32 = 256;
pub const DATA_COMPLETIONS_PER_CONTROL_QUANTUM: u32 = 8;
pub const RESERVED_RESULT_CREDIT: bool = true;

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CellState {
    Empty = 0,
    Reserved = 1,
    Published = 2,
    Claimed = 3,
    Completed = 4,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RingContractV1 {
    pub capacity: u32,
    pub maximum_live: u32,
    pub generation: u64,
    pub fixed_storage: u32,
    pub reserved_result_credit: u32,
}

pub const fn control_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: CONTROL_RING_CELLS,
        maximum_live: CONTROL_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 0,
    }
}

pub const fn work_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: WORK_RING_CELLS,
        maximum_live: WORK_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 1,
    }
}

pub const fn result_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: RESULT_RING_CELLS,
        maximum_live: RESULT_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 1,
    }
}

pub const fn admission_has_result_credit(
    work_live: u32,
    result_reserved: u32,
) -> bool {
    work_live < WORK_RING_CELLS
        && result_reserved < RESULT_RING_CELLS
        && work_live == result_reserved
}
