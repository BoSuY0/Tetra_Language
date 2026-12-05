package compiler_test

import "testing"

func TestSurfaceReloadStateMigrationIsSchemaCheckedAndTransactional(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface_reload as reload

func fill(schema: inout []i32, seed: Int) -> Int
uses mem:
    var index: Int = 0
    while index < reload.schema_words():
        schema[index] = seed + index
        index = index + 1
    return 0

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(8)
    var schemas: []i32 = core.make_i32(18)
    var schema_a: []i32 = core.make_i32(8)
    var schema_b: []i32 = core.make_i32(8)
    var initial: []i32 = core.make_i32(2)
    let _a: Int = fill(schema_a, 10)
    let _b: Int = fill(schema_b, 20)
    initial[0] = 41
    initial[1] = 42
    var runtime: reload.ReloadRuntime = reload.runtime(words, schemas)
    if reload.install_initial(runtime, schema_a, initial) != reload.status_ok() || runtime.generation != 1:
        return 1
    if reload.stage_compatible(runtime, schema_b, 2) != -reload.status_schema_mismatch():
        return 2
    if runtime.generation != 1 || reload.active_state_at(runtime, 0) != 41:
        return 3
    let rejected: Int = reload.stage_compatible(runtime, schema_a, 2)
    if rejected <= 0 || reload.reject(runtime, rejected) != reload.status_ok():
        return 4
    if runtime.generation != 1 || reload.active_state_at(runtime, 1) != 42:
        return 5
    let compatible: Int = reload.stage_compatible(runtime, schema_a, 2)
    if compatible <= 0 || reload.commit(runtime, compatible) != reload.status_ok():
        return 6
    if runtime.generation != 2 || reload.active_state_at(runtime, 0) != 41 || reload.active_state_at(runtime, 1) != 42:
        return 7
    let migration: Int = reload.stage_migration(runtime, schema_b, 3)
    if migration <= 0 || reload.candidate_put(runtime, migration, 0, 51) != reload.status_ok() || reload.candidate_put(runtime, migration, 1, 52) != reload.status_ok() || reload.candidate_put(runtime, migration, 2, 53) != reload.status_ok() || reload.commit(runtime, migration) != reload.status_ok():
        return 8
    if runtime.generation != 3 || runtime.active_slots != 3 || !reload.schema_matches_active(runtime, schema_b):
        return 9
    if reload.active_state_at(runtime, 0) != 51 || reload.active_state_at(runtime, 2) != 53:
        return 10
    if reload.commit(runtime, migration) != reload.status_stale():
        return 11
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 reload transaction mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
