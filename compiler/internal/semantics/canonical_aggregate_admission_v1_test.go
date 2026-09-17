package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCanonicalAggregateAdmissionPreservesModeAndCalleeBoundary(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, controlFlow := range []bool{false, true} {
			source := `module app.main
struct Box:
    bytes: []u8
func dispose(box: consume Box) -> Int uses mem:
    drop(box.bytes)
    return 0
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let box = Box(bytes: bytes)
    return dispose(box)
`
			if controlFlow {
				source = strings.Replace(source, "    drop(box.bytes)",
					"    if true:\n        drop(box.bytes)", 1)
			}
			file, err := frontend.ParseFile([]byte(source), "app/main.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: enabled})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"app.main.dispose", "app.main.main"} {
				quarantined := checked.FuncSigs[name].ReleaseLifecycleUnsupported != ""
				if quarantined != (!enabled || controlFlow) {
					t.Fatalf("%s: enabled=%t controlFlow=%t quarantine=%t",
						name, enabled, controlFlow, quarantined)
				}
			}
		}
	}
}
