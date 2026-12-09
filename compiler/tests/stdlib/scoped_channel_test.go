package stdlib_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeScopedChannelMovesOwnedRecords(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 3 {
		t.Skip("needs Linux x86-64 with three available CPUs")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "scoped_channels.tetra")
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			program := filepath.Join(t.TempDir(), "fixture")
			opt := compiler.BuildOptions{
				Jobs: 1, ActorWorkers: 3, ActorLimit: 3, MemoryRuntimeV2: true,
				ReleaseOptimize: lane == "optimized",
				DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			}
			if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Two message owners for each accepted or rejected delivery,
			// plus the three queues' backing and staging allocations.
			const delivered, abandoned, packed = 101, 8, 3
			testkit.RequireGlobalOwnedNativeReleaseV7(t, program, 0, delivered+abandoned+packed)
		})
	}
}

func TestNativeScopedChannelRejectsStaleAndWrongTypeTickets(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 2 {
		t.Skip("needs Linux x86-64 with two available CPUs")
	}
	const source = `module app

import lib.core.capability as capability

func main() -> Int
uses alloc, capability, io, mem, tasks:
    var control = core.make_i32(9)
    let too_short = core.make_i32(8)
    let storage = core.collection_new<Int>(1)
    let memory = capability.mem()
    let first_scope = core.task_scope_open(-1)
    unsafe:
        if core.__channel_open_internal<Int>(first_scope, too_short, storage, memory) != 0u64:
            return 1
        let first = core.__channel_open_internal<Int>(first_scope, control, storage, memory)
        if first == 0u64 || core.__channel_control_internal<Int>(first, memory).len != 9:
            return 2
        if core.__channel_control_internal<UInt8>(first, memory).len != 0:
            return 3
        control[7] = 2
        if core.task_scope_close(first_scope) != 0:
            return 4
        control[7] = 0
        let second_scope = core.task_scope_open(-1)
        let second = core.__channel_open_internal<Int>(second_scope, control, storage, memory)
        if second == 0u64 || second == first:
            return 5
        if core.__channel_control_internal<Int>(first, memory).len != 0:
            return 6
        if core.__channel_control_internal<Int>(second, memory).len != 9:
            return 7
        control[7] = 2
        return core.task_scope_close(second_scope)
`
	dir := t.TempDir()
	entry, program := filepath.Join(dir, "app.tetra"), filepath.Join(dir, "fixture")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{
		Jobs: 1, ActorWorkers: 2, ActorLimit: 2, MemoryRuntimeV2: true,
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, program, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, program, 0, 3)
}
