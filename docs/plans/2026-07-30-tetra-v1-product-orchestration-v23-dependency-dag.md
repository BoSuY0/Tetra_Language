# Tetra v1 Product Orchestration V23 dependency projection

V23 preserves the immutable Product V22 pointer and removes the ambient-PATH actionlint dependency from V1-003 implementation. The actionlint gate now executes only in evidence, through the required absolute-path `TETRA_ACTIONLINT` typed parameter and the V1-000-owned evidence-phase toolchain lock. The 146-task proof closure is recomputed; no toolchain lock or evidence receipt is synthesized.
