package compiler_test

import "testing"

func TestSurfaceAssetsUseFullSHA256BoundedTransactionalCache(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.assets as assets

func hash(seed: Int) -> assets.ContentHash256:
    return assets.content_hash256(seed, seed + 1, seed + 2, seed + 3, seed + 4, seed + 5, seed + 6, seed + 7)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(assets.asset_entry_stride() * 3)
    var store: assets.AssetStore = assets.asset_store(words, 1024)
    let limits: assets.DecodeLimits = assets.decode_limits(512, 64, 64, 1024, 25)
    if !assets.decode_limits_valid(limits):
        return 1
    let first: assets.AssetDeclareResult = assets.asset_declare(store, hash(10), assets.asset_kind_image(), assets.content_type_png(), 100)
    let duplicate: assets.AssetDeclareResult = assets.asset_declare(store, hash(10), assets.asset_kind_image(), assets.content_type_png(), 100)
    let second: assets.AssetDeclareResult = assets.asset_declare(store, hash(20), assets.asset_kind_image(), assets.content_type_webp(), 120)
    if first.status != assets.asset_result_ok() || first.index != 0 || duplicate.status != assets.asset_result_ok() || !duplicate.deduplicated || duplicate.index != first.index || second.index != 1:
        return 2
    let collision: assets.AssetDeclareResult = assets.asset_declare(store, hash(10), assets.asset_kind_image(), assets.content_type_png(), 101)
    if collision.status != assets.asset_result_hash_collision():
        return 3

    let old_ticket: assets.AssetLoadTicket = assets.asset_begin_load(store, first.index)
    let ticket: assets.AssetLoadTicket = assets.asset_begin_load(store, first.index)
    if assets.asset_commit_load(store, old_ticket, hash(10), 1001, 10, 15, 600) != assets.asset_result_stale():
        return 4
    if assets.asset_commit_load(store, ticket, hash(11), 1001, 10, 15, 600) != assets.asset_result_hash_mismatch() || assets.asset_state(store, first.index) != assets.asset_state_missing():
        return 5
    let ready_ticket: assets.AssetLoadTicket = assets.asset_begin_load(store, first.index)
    if assets.asset_commit_load(store, ready_ticket, hash(10), 1001, 10, 15, 600) != assets.asset_result_ok() || assets.asset_store_used_bytes(store) != 600:
        return 6
    if assets.asset_acquire(store, first.index) != assets.asset_result_ok():
        return 7

    let second_ticket: assets.AssetLoadTicket = assets.asset_begin_load(store, second.index)
    if assets.asset_commit_load(store, second_ticket, hash(20), 2002, 10, 12, 480) != assets.asset_result_budget():
        return 8
    if assets.asset_select_eviction(store) != -1:
        return 9
    if assets.asset_release(store, first.index) != assets.asset_result_ok() || assets.asset_select_eviction(store) != first.index:
        return 10
    if assets.asset_evict(store, first.index) != 1001 || assets.asset_store_used_bytes(store) != 0:
        return 11
    let second_retry: assets.AssetLoadTicket = assets.asset_begin_load(store, second.index)
    if assets.asset_commit_load(store, second_retry, hash(20), 2002, 10, 12, 480) != assets.asset_result_ok():
        return 12

    let reload: assets.AssetLoadTicket = assets.asset_begin_load(store, second.index)
    if assets.asset_fail_load(store, reload, 77) != assets.asset_result_ok() || assets.asset_resource_id(store, second.index) != 2002 || assets.asset_state(store, second.index) != assets.asset_state_ready() || assets.asset_diagnostic(store, second.index) != 77:
        return 13
    if assets.asset_decode_request_valid(limits, 513, 16, 16, 600) || assets.asset_decode_request_valid(limits, 100, 65, 16, 600) || assets.asset_decode_request_valid(limits, 100, 16, 16, 1025) || !assets.asset_decode_request_valid(limits, 100, 16, 16, 1024):
        return 14
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("asset cache contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
