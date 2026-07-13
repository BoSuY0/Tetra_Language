package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestInterproceduralCallsAllowSelectiveImportedEnumConstructor(t *testing.T) {
	world := interproceduralSelectiveWorld(t, `module lib.messages

enum Msg:
    case ok(Int)
`, `module app.main
import lib.messages.{Msg}

func make_message() -> Msg:
    return Msg.ok(7)

func main() -> Int:
    let _message: Msg = make_message()
    return 0
`)

	if _, err := CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld rejected selective imported enum constructor: %v", err)
	}
}

func TestInterproceduralCallsPreserveSelectiveImportNamespaceDiagnostic(t *testing.T) {
	world := interproceduralSelectiveWorld(t, `module lib.tools

func run() -> Int:
    return 0
`, `module app.main
import lib.tools.{run}

func main() -> Int:
    return run.extra()
`)

	_, err := CheckWorld(world)
	if err == nil || !strings.Contains(
		err.Error(),
		"selective import 'run' cannot be used as a namespace",
	) {
		t.Fatalf("CheckWorld error = %v, want selective namespace diagnostic", err)
	}
}

func interproceduralSelectiveWorld(
	t *testing.T,
	libSource string,
	appSource string,
) *module.World {
	t.Helper()
	lib, err := frontend.ParseFile([]byte(libSource), "lib/module.tetra")
	if err != nil {
		t.Fatalf("parse library module: %v", err)
	}
	app, err := frontend.ParseFile([]byte(appSource), "app/main.tetra")
	if err != nil {
		t.Fatalf("parse app module: %v", err)
	}
	return &module.World{
		EntryModule: app.Module,
		Files:       []*frontend.FileAST{lib, app},
		ByModule: map[string]*frontend.FileAST{
			lib.Module: lib,
			app.Module: app,
		},
	}
}
