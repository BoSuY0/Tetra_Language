package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
)

func TestActorPayloadConsumeRequiresCompleteNonActorAggregateLowering(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main.bin")
	source := `
struct Box:
    bytes: []u8
func dispose(box: consume Box) -> Int uses mem:
    drop(box.bytes)
    return 0
func main() -> Int uses alloc, mem:
    let bytes = core.make_u8(1)
    let box = Box(bytes: bytes)
    return dispose(box)
`
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := BuildFile(input, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "ACTV1098") {
		t.Fatalf("non-actor aggregate reached unsupported native cleanup: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unsupported aggregate cleanup emitted an executable: %v", err)
	}
	// An explicit drop error must not be the only protection. Implicit cleanup
	// also requires the aggregate ABI instead of silently compiling legacy code.
	source = strings.Replace(source, "drop(box.bytes)", "let length = box.bytes.len", 1)
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := BuildFile(input, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "ACTV1098") {
		t.Fatalf("implicit aggregate cleanup bypassed its ABI boundary: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("implicit aggregate cleanup emitted an executable: %v", err)
	}
}

func TestActorPayloadConsumeInterfaceKeepsReleaseContract(t *testing.T) {
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers
pub struct Box:
    bytes: []u8
pub func dispose(box: consume Box) -> Int uses mem:
    drop(box.bytes)
    return 0
`), "lib/buffers.t4")
	if err != nil {
		t.Fatal(err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Functions) != 1 || len(report.Functions[0].Contract.Params) != 1 ||
		report.Functions[0].Contract.Params[0].ReleaseDescriptor == nil ||
		report.ReleaseDescriptorPool == nil {
		t.Fatal("public aggregate consume lost its authenticated release closure")
	}
	for _, borrowed := range []bool{false, true} {
		value := "bytes"
		if borrowed {
			value += ".borrow()"
		}
		app := `
module app.main
import lib.buffers as buffers
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let box: buffers.Box = buffers.Box(bytes: VALUE)
    return buffers.dispose(box)
`
		app = strings.Replace(app, "VALUE", value, 1)
		checked, err := checkAppWithInterface(raw, []byte(app))
		if borrowed {
			if err == nil {
				t.Fatal("imported consume accepted a borrowed aggregate")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if checked.FuncSigs["lib.buffers.dispose"].ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatal("interface import erased the aggregate native cleanup quarantine")
		}
	}
}
