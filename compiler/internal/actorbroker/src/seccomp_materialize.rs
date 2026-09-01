use crate::seccomp::CompilerObjectRefV2;

pub const MATERIALIZER_SCRATCH_BYTES: usize = 65_536;
pub const MATERIALIZER_REPORT_BYTES: usize = 2_097_152;

#[repr(C)]
#[derive(Clone, Copy)]
pub struct ImmediateRelocationV2 {
    pub instruction_ordinal: u32,
    pub immediate: u32,
}

pub fn validate_immediate_relocations(
    object: &CompilerObjectRefV2,
    relocations: &[ImmediateRelocationV2],
) -> bool {
    if object.instruction_count == 0 || relocations.len() > object.instruction_count as usize {
        return false;
    }
    let mut previous = None;
    for row in relocations {
        if row.instruction_ordinal >= object.instruction_count
            || previous.is_some_and(|value| value >= row.instruction_ordinal)
        {
            return false;
        }
        previous = Some(row.instruction_ordinal);
    }
    true
}
