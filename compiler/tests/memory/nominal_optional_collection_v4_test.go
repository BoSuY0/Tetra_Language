package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNominalOptionalCollectionNativeV4(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 Memory V2")
	}
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(2)
    let present: Packet? = Packet(bytes: fill())
    items[0] = present
    let empty: Packet? = none
    items[1] = empty
    return items.len - 2
`
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct {
		name   string
		policy compiler.MemoryRuntimePolicy
	}{
		{"auto", compiler.MemoryRuntimeAuto},
		{"v2", compiler.MemoryRuntimeV2},
	} {
		t.Run(route.name, func(t *testing.T) {
			output := filepath.Join(dir, route.name)
			stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
				Jobs: 1, MemoryRuntimePolicy: route.policy, ReleaseOptimize: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if stats == nil || stats.MemoryRuntimeSelection == nil {
				t.Fatal("missing native Memory selection")
			}
			selection := stats.MemoryRuntimeSelection
			if selection.SelectedRoute != "v2" || selection.V2Refusal != "" ||
				selection.RequestedPolicy != route.name {
				t.Fatalf("native Memory selection: %+v", selection)
			}
			t.Logf("requested=%s selected=%s no fallback",
				selection.RequestedPolicy, selection.SelectedRoute)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 2)
		})
	}
}
