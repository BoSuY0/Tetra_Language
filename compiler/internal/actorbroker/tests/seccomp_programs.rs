use tetra_actor_broker::seccomp::{
    accepts_compiler_bundle, COMPILER_PROJECTION_SHA256, OBJECT_BUNDLE_COUNT,
};
use tetra_actor_broker::seccomp_materialize::{
    validate_immediate_relocations, ImmediateRelocationV2,
};
use tetra_actor_broker::seccomp::CompilerObjectRefV2;

#[test]
fn exact_compiler_bundle_is_required() {
    assert!(accepts_compiler_bundle(
        OBJECT_BUNDLE_COUNT,
        COMPILER_PROJECTION_SHA256,
    ));
    assert!(!accepts_compiler_bundle(
        OBJECT_BUNDLE_COUNT - 1,
        COMPILER_PROJECTION_SHA256,
    ));
}

#[test]
fn only_ordered_immediate_relocations_are_materialized() {
    let object = CompilerObjectRefV2 {
        object_ordinal: 0,
        instruction_count: 4,
        object_sha256: [1; 32],
        semantic_ir_sha256: [2; 32],
        relocation_table_sha256: [3; 32],
    };
    let valid = [
        ImmediateRelocationV2 {
            instruction_ordinal: 1,
            immediate: 7,
        },
        ImmediateRelocationV2 {
            instruction_ordinal: 3,
            immediate: 9,
        },
    ];
    assert!(validate_immediate_relocations(&object, &valid));
    let duplicate = [valid[0], valid[0]];
    assert!(!validate_immediate_relocations(&object, &duplicate));
}
