package semantics

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/runtimeabi"
)

func TestEnsureTypeInfoArraySupportedSubset(t *testing.T) {
	types := baseTypes()
	tests := []struct {
		name string
		elem string
		len  int
	}{
		{name: "[1]i32", elem: "i32", len: 1},
		{name: "[2]bool", elem: "bool", len: 2},
		{name: "[3]u8", elem: "u8", len: 3},
		{name: "[4]u16", elem: "u16", len: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := ensureTypeInfo(tt.name, types)
			if err != nil {
				t.Fatalf("ensureTypeInfo(%q): %v", tt.name, err)
			}
			if info.Kind != TypeArray {
				t.Fatalf("kind = %v, want TypeArray", info.Kind)
			}
			if info.ElemType != tt.elem || info.ArrayLen != tt.len {
				t.Fatalf(
					"array info = elem=%q len=%d, want elem=%q len=%d",
					info.ElemType,
					info.ArrayLen,
					tt.elem,
					tt.len,
				)
			}
			if info.SlotCount != 2 {
				t.Fatalf("slot count = %d, want 2", info.SlotCount)
			}
		})
	}
}

func TestEnsureTypeInfoArrayRejectsUnsupportedSubset(t *testing.T) {
	types := baseTypes()

	if _, err := ensureTypeInfo("[0]i32", types); err == nil ||
		!strings.Contains(err.Error(), "array size must be positive constant") {
		t.Fatalf("expected positive-size error, got: %v", err)
	}

	if _, err := ensureTypeInfo("[2]str", types); err == nil ||
		!strings.Contains(err.Error(), "array element type 'str' is not supported") {
		t.Fatalf("expected unsupported-element error, got: %v", err)
	}
}

func TestActorTypeAndBuiltinSignaturesUseRuntimeABIContractSlots(t *testing.T) {
	types := baseTypes()
	wantActorSlots := runtimeabi.ActorHandleABI().RefSlots
	actorInfo := types["actor"]
	if actorInfo == nil {
		t.Fatalf("missing builtin actor type")
	}
	if actorInfo.SlotCount != wantActorSlots {
		t.Fatalf(
			"actor slot count = %d, want ABI ref slots %d",
			actorInfo.SlotCount,
			wantActorSlots,
		)
	}

	sigs, err := builtinFuncSigs(types)
	if err != nil {
		t.Fatalf("builtinFuncSigs: %v", err)
	}
	tests := []struct {
		name        string
		paramSlots  int
		returnSlots int
	}{
		{name: "core.spawn", paramSlots: 2, returnSlots: wantActorSlots},
		{name: "core.spawn_remote", paramSlots: 3, returnSlots: wantActorSlots},
		{name: "core.send", paramSlots: wantActorSlots + 1, returnSlots: 1},
		{name: "core.send_msg", paramSlots: wantActorSlots + 2, returnSlots: 1},
		{name: "core.send_typed", paramSlots: wantActorSlots + 1, returnSlots: 1},
		{name: "core.self", paramSlots: 0, returnSlots: wantActorSlots},
		{name: "core.sender", paramSlots: 0, returnSlots: wantActorSlots},
		{name: "core.actor_ref_local", paramSlots: 2, returnSlots: wantActorSlots},
		{name: "core.actor_ref_slot", paramSlots: wantActorSlots, returnSlots: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sig, ok := sigs[tt.name]
			if !ok {
				t.Fatalf("missing builtin signature")
			}
			if sig.ParamSlots != tt.paramSlots || sig.ReturnSlots != tt.returnSlots {
				t.Fatalf(
					"signature slots = params=%d returns=%d, want params=%d returns=%d",
					sig.ParamSlots,
					sig.ReturnSlots,
					tt.paramSlots,
					tt.returnSlots,
				)
			}
		})
	}
}

func TestActorLifecycleTypesAndBuiltinSignaturesUseRuntimeABIContractSlots(
	t *testing.T,
) {
	types := baseTypes()
	wantActorSlots := runtimeabi.ActorHandleABI().RefSlots
	typeSlots := map[string]int{
		"actor.status":            1,
		"actor.status_result_raw": 2,
		"actor.exit_reason":       1,
		"actor.exit":              wantActorSlots + 1,
		"actor.wait_result":       2,
		"actor.monitor":           1,
		"actor.spawn_options":     1,
	}
	for name, wantSlots := range typeSlots {
		info := types[name]
		if info == nil {
			t.Fatalf("missing lifecycle type %s", name)
		}
		if info.SlotCount != wantSlots {
			t.Fatalf("%s slot count = %d, want %d", name, info.SlotCount, wantSlots)
		}
	}

	sigs, err := builtinFuncSigs(types)
	if err != nil {
		t.Fatalf("builtinFuncSigs: %v", err)
	}
	tests := []struct {
		name        string
		paramTypes  []string
		paramSlots  int
		returnSlots int
		returnType  string
	}{
		{
			name:        "core.actor_status",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 1,
			returnType:  "actor.status",
		},
		{
			name:        "core.actor_status_raw",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 2,
			returnType:  "actor.status_result_raw",
		},
		{
			name:        "core.actor_wait",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 2,
			returnType:  "actor.wait_result",
		},
		{
			name:        "core.actor_wait_until",
			paramTypes:  []string{"actor", "i32"},
			paramSlots:  wantActorSlots + 1,
			returnSlots: 2,
			returnType:  "actor.wait_result",
		},
		{
			name:        "core.actor_stop",
			paramTypes:  []string{"actor", "actor.exit_reason"},
			paramSlots:  wantActorSlots + 1,
			returnSlots: 1,
			returnType:  "i32",
		},
		{
			name:        "core.actor_exit_reason",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 1,
			returnType:  "actor.exit_reason",
		},
		{
			name:        "core.actor_link",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 1,
			returnType:  "i32",
		},
		{
			name:        "core.actor_unlink",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 1,
			returnType:  "i32",
		},
		{
			name:        "core.actor_monitor",
			paramTypes:  []string{"actor"},
			paramSlots:  wantActorSlots,
			returnSlots: 1,
			returnType:  "actor.monitor",
		},
		{
			name:        "core.actor_demonitor",
			paramTypes:  []string{"actor.monitor"},
			paramSlots:  1,
			returnSlots: 1,
			returnType:  "i32",
		},
		{
			name:        "core.actor_set_trap_exit",
			paramTypes:  []string{"i32"},
			paramSlots:  1,
			returnSlots: 1,
			returnType:  "i32",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sig, ok := sigs[tt.name]
			if !ok {
				t.Fatalf("missing builtin signature")
			}
			if sig.ParamSlots != tt.paramSlots || sig.ReturnSlots != tt.returnSlots ||
				sig.ReturnType != tt.returnType {
				t.Fatalf(
					"signature = params:%d returns:%d type:%s, want params:%d returns:%d type:%s",
					sig.ParamSlots,
					sig.ReturnSlots,
					sig.ReturnType,
					tt.paramSlots,
					tt.returnSlots,
					tt.returnType,
				)
			}
			if !reflect.DeepEqual(sig.ParamTypes, tt.paramTypes) {
				t.Fatalf(
					"%s param types = %#v, want %#v",
					tt.name,
					sig.ParamTypes,
					tt.paramTypes,
				)
			}
			runtimeName := "__tetra_" + strings.TrimPrefix(tt.name, "core.")
			rtSig, ok := runtimeabi.SignatureForSymbol(runtimeName)
			if !ok {
				t.Fatalf("missing runtime ABI signature for %s", runtimeName)
			}
			if rtSig.ParamSlots != tt.paramSlots ||
				rtSig.ReturnSlots != tt.returnSlots {
				t.Fatalf(
					"runtime signature = params:%d returns:%d, want params:%d returns:%d",
					rtSig.ParamSlots,
					rtSig.ReturnSlots,
					tt.paramSlots,
					tt.returnSlots,
				)
			}
		})
	}
}

func TestActorRelationMonitorAuthorityIsAffineV1(t *testing.T) {
	types := baseTypes()
	monitor := types["actor.monitor"]
	if monitor == nil || !monitor.RuntimeOwned || monitor.UserConstructible ||
		monitor.UserAssignable || monitor.ActorSendable {
		t.Fatalf("actor.monitor authority = %#v", monitor)
	}
	sigs, err := builtinFuncSigs(types)
	if err != nil {
		t.Fatal(err)
	}
	demonitor := sigs["core.actor_demonitor"]
	if len(demonitor.ParamOwnership) != 1 ||
		demonitor.ParamOwnership[0] != "consume" {
		t.Fatalf("actor_demonitor ownership = %#v", demonitor.ParamOwnership)
	}
	src := `
func main() -> Int
uses actors:
    let monitor: actor.monitor = core.actor_monitor(core.self())
    let first: Int = core.actor_demonitor(monitor)
    let second: Int = core.actor_demonitor(monitor)
    return first + second
`
	err = checkActorSystemReceiveError(t, src)
	if err == nil || !strings.Contains(err.Error(), "consumed") {
		t.Fatalf("reused MonitorRef diagnostic = %v", err)
	}
}

func TestActorLifecycleStatusIsNamedV1Enum(t *testing.T) {
	info := baseTypes()["actor.status"]
	if info == nil {
		t.Fatalf("missing actor.status type")
	}
	if info.Kind != TypeEnum {
		t.Fatalf("actor.status kind = %v, want enum", info.Kind)
	}
	want := runtimeabi.ActorLifecycleStatusNames()
	if len(info.EnumCases) != len(want) {
		t.Fatalf("actor.status cases = %#v, want %d cases", info.EnumCases, len(want))
	}
	for i, name := range want {
		got := info.EnumCases[i]
		if got.Name != name || got.Ordinal != int32(i) {
			t.Fatalf(
				"actor.status case %d = %s/%d, want %s/%d",
				i,
				got.Name,
				got.Ordinal,
				name,
				i,
			)
		}
		if _, ok := info.CaseMap[name]; !ok {
			t.Fatalf("actor.status missing case map entry %s", name)
		}
	}

	src := `func score(status: actor.status) -> Int:
    match status:
    case actor.status.starting:
        return 0
    case actor.status.ready:
        return 1
    case actor.status.running:
        return 2
    case actor.status.blocked:
        return 3
    case actor.status.sleeping:
        return 4
    case actor.status.waiting:
        return 5
    case actor.status.stopping:
        return 6
    case actor.status.exited_normal:
        return 7
    case actor.status.exited_error:
        return 8
    case actor.status.canceled:
        return 9
    case actor.status.restarting:
        return 10
    case actor.status.dead:
        return 11

func main() -> Int
uses actors:
    return score(core.actor_status(core.self()))
`
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(prog); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestActorLifecycleBuiltinAliasesResolveToCoreNames(t *testing.T) {
	for _, name := range []string{
		"actor_status",
		"actor_wait",
		"actor_wait_until",
		"actor_stop",
		"actor_exit_reason",
		"actor_link",
		"actor_unlink",
		"actor_monitor",
		"actor_demonitor",
		"actor_set_trap_exit",
	} {
		got, ok := ResolveBuiltinAlias(name)
		want := "core." + name
		if !ok || got != want {
			t.Fatalf(
				"ResolveBuiltinAlias(%q) = %q, %v; want %q, true",
				name,
				got,
				ok,
				want,
			)
		}
	}
}

func TestActorSystemReceiveTypesAndBuiltinSignaturesUseRawContractSlots(t *testing.T) {
	types := baseTypes()
	typeSlots := map[string]int{
		"actor.monitor":         1,
		"actor.node":            2,
		"actor.system_recv_raw": 9,
	}
	for name, wantSlots := range typeSlots {
		info := types[name]
		if info == nil {
			t.Fatalf("missing system receive type %s", name)
		}
		if info.SlotCount != wantSlots {
			t.Fatalf("%s slot count = %d, want %d", name, info.SlotCount, wantSlots)
		}
	}

	raw := types["actor.system_recv_raw"]
	wantFields := []struct {
		name  string
		typ   string
		slots int
	}{
		{name: "status", typ: "i32", slots: 1},
		{name: "kind", typ: "i32", slots: 1},
		{name: "subject", typ: "actor", slots: 2},
		{name: "monitor", typ: "actor.monitor", slots: 1},
		{name: "node", typ: "actor.node", slots: 2},
		{name: "reason_kind", typ: "i32", slots: 1},
		{name: "reason_code", typ: "i32", slots: 1},
	}
	if raw.Kind != TypeStruct || raw.Repr != frontend.StructReprC {
		t.Fatalf(
			"actor.system_recv_raw kind/repr = %v/%q, want repr(C) struct",
			raw.Kind,
			raw.Repr,
		)
	}
	if len(raw.Fields) != len(wantFields) {
		t.Fatalf(
			"actor.system_recv_raw fields = %#v, want %d fields",
			raw.Fields,
			len(wantFields),
		)
	}
	for i, want := range wantFields {
		got := raw.Fields[i]
		if got.Name != want.name || got.TypeName != want.typ ||
			got.SlotCount != want.slots {
			t.Fatalf(
				"raw field %d = {%s %s slots=%d}, want {%s %s slots=%d}",
				i,
				got.Name,
				got.TypeName,
				got.SlotCount,
				want.name,
				want.typ,
				want.slots,
			)
		}
	}

	sigs, err := builtinFuncSigs(types)
	if err != nil {
		t.Fatalf("builtinFuncSigs: %v", err)
	}
	tests := []struct {
		name       string
		params     []string
		paramSlots int
		effects    []string
	}{
		{
			name:       "core.actor_recv_system",
			paramSlots: 0,
			effects:    []string{"actors", "runtime"},
		},
		{
			name:       "core.actor_recv_system_poll",
			paramSlots: 0,
			effects:    []string{"actors"},
		},
		{
			name:       "core.actor_recv_system_until",
			params:     []string{"i32"},
			paramSlots: 1,
			effects:    []string{"actors", "runtime"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sig, ok := sigs[tt.name]
			if !ok {
				t.Fatalf("missing builtin signature")
			}
			if sig.ParamSlots != tt.paramSlots || sig.ReturnSlots != 9 ||
				sig.ReturnType != "actor.system_recv_raw" {
				t.Fatalf(
					("signature = params:%d returns:%d type:%s, want params:%d retur" +
						"ns:%d type:actor.system_recv_raw"),
					sig.ParamSlots,
					sig.ReturnSlots,
					sig.ReturnType,
					tt.paramSlots,
					9,
				)
			}
			if !reflect.DeepEqual(sig.ParamTypes, tt.params) {
				t.Fatalf(
					"%s param types = %#v, want %#v",
					tt.name,
					sig.ParamTypes,
					tt.params,
				)
			}
			if got := builtinEffects(tt.name); !reflect.DeepEqual(got, tt.effects) {
				t.Fatalf("%s effects = %#v, want %#v", tt.name, got, tt.effects)
			}
		})
	}
}

func TestActorSystemReceiveEffectsAndOpaqueConstructionDiagnostics(t *testing.T) {
	valid := `
func main() -> Int
uses actors, runtime:
    let blocking: actor.system_recv_raw = core.actor_recv_system()
    let poll: actor.system_recv_raw = core.actor_recv_system_poll()
    let timed: actor.system_recv_raw = core.actor_recv_system_until(10)
    return 0
`
	prog, err := frontend.Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(prog); err != nil {
		t.Fatalf("Check accepted system receive builtins with proper effects: %v", err)
	}

	missingRuntime := `
func main() -> Int
uses actors:
    let raw: actor.system_recv_raw = core.actor_recv_system()
    return raw.status
`
	if err := checkActorSystemReceiveError(t, missingRuntime); err == nil ||
		!strings.Contains(
			err.Error(),
			"uses effect 'runtime' but does not declare it",
		) {
		t.Fatalf("blocking receive missing-runtime diagnostic = %v", err)
	}

	constructMonitor := `
func main() -> Int:
    let monitor: actor.monitor = actor.monitor{value: 1}
    return 0
`
	if err := checkActorSystemReceiveError(t, constructMonitor); err == nil ||
		!strings.Contains(
			err.Error(),
			"runtime-owned actor handle 'actor.monitor' cannot be constructed",
		) {
		t.Fatalf("monitor construction diagnostic = %v", err)
	}

	constructRaw := ("\nfunc main() -> Int:\n    let raw: actor.system_recv_raw = ac" +
		"tor.system_recv_raw{status: 0, kind: 0, subject: core.self(), " +
		"monitor: core.actor_monitor(core.self()), node: actor.node{id:" +
		" 0, epoch: 0}, reason_kind: 0, reason_code: 0}\n    return raw" +
		".status\n")
	if err := checkActorSystemReceiveError(t, constructRaw); err == nil ||
		!strings.Contains(
			err.Error(),
			"runtime-owned actor handle 'actor.system_recv_raw' cannot be constructed",
		) {
		t.Fatalf("raw construction diagnostic = %v", err)
	}
}

func TestLibCoreActorsSystemReceiveSurfaceChecksAgainstRawBuiltins(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	libPath := filepath.Join(root, "lib", "core", "actors", "actors.tetra")
	libSrc, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatalf("read lib.core.actors: %v", err)
	}
	libFile, err := frontend.ParseFile(libSrc, libPath)
	if err != nil {
		t.Fatalf("ParseFile(lib.core.actors): %v", err)
	}
	appSrc := []byte(`module app.main
import lib.core.actors as actors

func main() -> Int
uses actors, runtime:
    let poll: actors.SystemReceiveResult = actors.poll_system()
    let timed: actors.SystemReceiveResult = actors.recv_system_until(0)
    return 0
`)
	appFile, err := frontend.ParseFile(appSrc, "app/main.tetra")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	world := &module.World{
		EntryModule: appFile.Module,
		Files:       []*frontend.FileAST{libFile, appFile},
		ByModule: map[string]*frontend.FileAST{
			libFile.Module: libFile,
			appFile.Module: appFile,
		},
	}
	if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
}

func TestLibCoreActorsSystemReceiveResultPayloadsCanBePatternMatched(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	libPath := filepath.Join(root, "lib", "core", "actors", "actors.tetra")
	libSrc, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatalf("read lib.core.actors: %v", err)
	}
	libFile, err := frontend.ParseFile(libSrc, libPath)
	if err != nil {
		t.Fatalf("ParseFile(lib.core.actors): %v", err)
	}
	appSrc := []byte(`module app.main
import lib.core.actors as actors

func score(result: actors.SystemReceiveResult) -> Int:
    match result:
    case actors.SystemReceiveResult.message(message):
        match message:
        case actors.SystemMessage.exit(exit_peer, exit_reason):
            return 10
        case actors.SystemMessage.down(down_monitor, down_peer, down_reason):
            return 20
        case actors.SystemMessage.node_down(down_node, node_reason):
            return 30
    case actors.SystemReceiveResult.empty:
        return 0
    case actors.SystemReceiveResult.timeout:
        return 1
    case actors.SystemReceiveResult.canceled:
        return 2
    case actors.SystemReceiveResult.runtime_closed:
        return 3
    case actors.SystemReceiveResult.invalid_state(code):
        return code

func main() -> Int
uses actors, runtime:
    let poll: actors.SystemReceiveResult = actors.poll_system()
    let timed: actors.SystemReceiveResult = actors.recv_system_until(0)
    return score(poll) + score(timed)
`)
	appFile, err := frontend.ParseFile(appSrc, "app/main.tetra")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	world := &module.World{
		EntryModule: appFile.Module,
		Files:       []*frontend.FileAST{libFile, appFile},
		ByModule: map[string]*frontend.FileAST{
			libFile.Module: libFile,
			appFile.Module: appFile,
		},
	}
	if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
}

func TestLibCoreActorsLifecycleSurfaceChecksAgainstRawBuiltins(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	libPath := filepath.Join(root, "lib", "core", "actors", "actors.tetra")
	libSrc, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatalf("read lib.core.actors: %v", err)
	}
	libFile, err := frontend.ParseFile(libSrc, libPath)
	if err != nil {
		t.Fatalf("ParseFile(lib.core.actors): %v", err)
	}
	appSrc := []byte(("module app.main\nimport lib.core.actors as actors\n\nfunc scor" +
		"e_status(result: actors.StatusResult) -> Int:\n    match resul" +
		"t:\n    case actors.StatusResult.ok(status):\n        match st" +
		"atus:\n        case actors.ActorStatus.starting:\n            " +
		"return 0\n        case actors.ActorStatus.ready:\n            " +
		"return 1\n        case actors.ActorStatus.running:\n          " +
		"  return 2\n        case actors.ActorStatus.blocked:\n        " +
		"    return 3\n        case actors.ActorStatus.sleeping:\n     " +
		"       return 4\n        case actors.ActorStatus.waiting:\n   " +
		"         return 5\n        case actors.ActorStatus.stopping:\n" +
		"            return 6\n        case actors.ActorStatus.exited_n" +
		"ormal:\n            return 7\n        case actors.ActorStatus." +
		"exited_error(code):\n            return 80 + code\n        cas" +
		"e actors.ActorStatus.canceled:\n            return 9\n        " +
		"case actors.ActorStatus.restarting:\n            return 10\n  " +
		"      case actors.ActorStatus.dead:\n            return 11\n  " +
		"      case actors.ActorStatus.unknown(code):\n            retu" +
		"rn 100 + code\n    case actors.StatusResult.invalid:\n        " +
		"return 200\n    case actors.StatusResult.stale:\n        retur" +
		"n 201\n    case actors.StatusResult.node_down:\n        return" +
		" 202\n\nfunc score_wait(result: actors.WaitResult) -> Int:\n  " +
		"  match result:\n    case actors.WaitResult.exited(reason):\n " +
		"       match reason:\n        case actors.ExitReason.normal:\n" +
		"            return 0\n        case actors.ExitReason.shutdown(" +
		"code):\n            return 10 + code\n        case actors.Exit" +
		"Reason.error(code):\n            return 20 + code\n        cas" +
		"e actors.ExitReason.canceled:\n            return 30\n        " +
		"case actors.ExitReason.killed:\n            return 40\n       " +
		" case actors.ExitReason.node_down(code):\n            return 5" +
		"0 + code\n        case actors.ExitReason.protocol_error(code):" +
		"\n            return 60 + code\n        case actors.ExitReason" +
		".runtime_error(code):\n            return 70 + code\n        c" +
		"ase actors.ExitReason.unknown(kind, code):\n            return" +
		" 80 + kind + code\n    case actors.WaitResult.timeout:\n      " +
		"  return 100\n    case actors.WaitResult.canceled:\n        re" +
		"turn 101\n    case actors.WaitResult.invalid:\n        return " +
		"102\n    case actors.WaitResult.stale:\n        return 103\n  " +
		"  case actors.WaitResult.node_down:\n        return 104\n\nfun" +
		"c score_stop(result: actors.StopResult) -> Int:\n    match res" +
		"ult:\n    case actors.StopResult.requested:\n        return 0" +
		"\n    case actors.StopResult.already_exited(reason):\n        " +
		"return 10\n    case actors.StopResult.invalid:\n        return" +
		" 20\n    case actors.StopResult.stale:\n        return 21\n   " +
		" case actors.StopResult.node_down:\n        return 22\n\nfunc " +
		"score_link(result: actors.LinkResult) -> Int:\n    match resul" +
		"t:\n    case actors.LinkResult.linked:\n        return 0\n    " +
		"case actors.LinkResult.already_linked:\n        return 1\n    " +
		"case actors.LinkResult.target_exited(reason):\n        return " +
		"2\n    case actors.LinkResult.resource_exhausted:\n        ret" +
		"urn 3\n    case actors.LinkResult.invalid:\n        return 4\n" +
		"    case actors.LinkResult.stale:\n        return 5\n    case " +
		"actors.LinkResult.node_down:\n        return 6\n\nfunc score_m" +
		"onitor(result: actors.MonitorResult) -> Int:\n    match result" +
		":\n    case actors.MonitorResult.monitoring(reference):\n     " +
		"   return 0\n    case actors.MonitorResult.target_already_exit" +
		"ed(reference):\n        return 1\n    case actors.MonitorResul" +
		"t.resource_exhausted:\n        return 2\n    case actors.Monit" +
		"orResult.invalid:\n        return 3\n    case actors.MonitorRe" +
		"sult.stale:\n        return 4\n    case actors.MonitorResult.n" +
		"ode_down:\n        return 5\n\nfunc main() -> Int\nuses actors" +
		", runtime:\n    let self_ref: actor = core.self()\n    let sta" +
		"tus: actors.StatusResult = actors.status(self_ref)\n    let wa" +
		"ited: actors.WaitResult = actors.wait_until(self_ref, 0)\n    " +
		"let stopped: actors.StopResult = actors.stop(self_ref, actors." +
		"ExitReason.normal)\n    let linked: actors.LinkResult = actors" +
		".link(self_ref)\n    let unlinked: Bool = actors.unlink(self_r" +
		"ef)\n    let monitored: actors.MonitorResult = actors.monitor(" +
		"self_ref)\n    let trapped: Bool = actors.set_trap_exit(true)" +
		"\n    let _score: Int = score_status(status) + score_wait(wait" +
		"ed) + score_stop(stopped) + score_link(linked) + score_monitor" +
		"(monitored)\n    return 0\n"))
	appFile, err := frontend.ParseFile(appSrc, "app/main.tetra")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	world := &module.World{
		EntryModule: appFile.Module,
		Files:       []*frontend.FileAST{libFile, appFile},
		ByModule: map[string]*frontend.FileAST{
			libFile.Module: libFile,
			appFile.Module: appFile,
		},
	}
	if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
}

func TestLibCoreActorsSystemMessageCannotUseOrdinaryActorMailbox(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	libPath := filepath.Join(root, "lib", "core", "actors", "actors.tetra")
	libSrc, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatalf("read lib.core.actors: %v", err)
	}
	libFile, err := frontend.ParseFile(libSrc, libPath)
	if err != nil {
		t.Fatalf("ParseFile(lib.core.actors): %v", err)
	}
	appSrc := []byte(`module app.main
import lib.core.actors as actors

func main() -> Int
uses actors:
    let msg: actors.SystemMessage = actors.SystemMessage.exit(core.self(), actors.ExitReason.normal)
    return core.send_typed(core.self(), msg)
`)
	appFile, err := frontend.ParseFile(appSrc, "app/main.tetra")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	world := &module.World{
		EntryModule: appFile.Module,
		Files:       []*frontend.FileAST{libFile, appFile},
		ByModule: map[string]*frontend.FileAST{
			libFile.Module: libFile,
			appFile.Module: appFile,
		},
	}
	_, err = CheckWorldOpt(world, CheckOptions{RequireMain: true})
	if err == nil {
		t.Fatalf("expected system-message ordinary mailbox diagnostic")
	}
	if !strings.Contains(
		err.Error(),
		"runtime system messages cannot be sent through the ordinary actor mailbox",
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestLibCoreActorsSystemMessageCannotUseOrdinaryTypedReceive(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	libPath := filepath.Join(root, "lib", "core", "actors", "actors.tetra")
	libSrc, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatalf("read lib.core.actors: %v", err)
	}
	libFile, err := frontend.ParseFile(libSrc, libPath)
	if err != nil {
		t.Fatalf("ParseFile(lib.core.actors): %v", err)
	}
	appSrc := []byte(`module app.main
import lib.core.actors as actors

func main() -> Int
uses actors:
    let msg: actors.SystemMessage = core.recv_typed<actors.SystemMessage>()
    return 0
`)
	appFile, err := frontend.ParseFile(appSrc, "app/main.tetra")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	world := &module.World{
		EntryModule: appFile.Module,
		Files:       []*frontend.FileAST{libFile, appFile},
		ByModule: map[string]*frontend.FileAST{
			libFile.Module: libFile,
			appFile.Module: appFile,
		},
	}
	_, err = CheckWorldOpt(world, CheckOptions{RequireMain: true})
	if err == nil {
		t.Fatalf("expected system-message ordinary typed receive diagnostic")
	}
	if !strings.Contains(
		err.Error(),
		"runtime system messages cannot be sent through the ordinary actor mailbox",
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestUserDefinedSystemMessageCanUseOrdinaryTypedActorMailbox(t *testing.T) {
	src := `module main

enum SystemMessage:
    case ping(Int)

func main() -> Int
uses actors:
    let sent: Int = core.send_typed(core.self(), SystemMessage.ping(7))
    let received: SystemMessage = core.recv_typed<SystemMessage>()
    match received:
    case SystemMessage.ping(value):
        return sent + value
`
	file, err := frontend.ParseFile([]byte(src), "main.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{
			file.Module: file,
		},
	}
	if _, err := CheckWorldOpt(world, CheckOptions{RequireMain: true}); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func checkActorSystemReceiveError(t *testing.T, src string) error {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(prog)
	if err == nil {
		t.Fatalf("expected Check error")
	}
	return err
}

func TestEnsureTypeInfoRejectsTargetLayoutOnlyNativeIntegers(t *testing.T) {
	types := baseTypes()
	for _, name := range []string{
		"size_t",
		"ssize_t",
		"native_int",
		"native_uint",
		"c_long",
		"c_ulong",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ensureTypeInfo(name, types)
			if err == nil {
				t.Fatalf(
					("ensureTypeInfo(%q) succeeded; target-layout-only scalar must " +
						"not become a source type implicitly"),
					name,
				)
			}
			for _, want := range []string{
				"target-layout scalar type '" + name + "'",
				"not supported in source-level Tetra yet",
				"native-int/codegen support",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf(
						"ensureTypeInfo(%q) error = %v, want substring %q",
						name,
						err,
						want,
					)
				}
			}
		})
	}
}

func TestEnsureTypeInfoAcceptsILP32NativeIntegerAliasesWhenEnabled(t *testing.T) {
	types := baseTypes()
	addILP32NativeScalarTypes(types)
	for _, name := range []string{
		"usize",
		"isize",
		"size_t",
		"ssize_t",
		"native_int",
		"native_uint",
		"c_long",
		"c_ulong",
	} {
		t.Run(name, func(t *testing.T) {
			info, err := ensureTypeInfo(name, types)
			if err != nil {
				t.Fatalf("ensureTypeInfo(%q): %v", name, err)
			}
			want := TypeI32
			if name == "usize" {
				want = TypeU32
			}
			if info.Kind != want || info.SlotCount != 1 || !info.Public {
				t.Fatalf("type info = %#v, want public 1-slot scalar kind %v", info, want)
			}
		})
	}
}

func TestEnsureTypeInfoAcceptsILP32PointerAliasesWhenEnabled(t *testing.T) {
	for _, name := range []string{"rawptr", "nullable_ptr", "ref"} {
		t.Run(name, func(t *testing.T) {
			types := baseTypes()
			if _, err := ensureTypeInfo(name, types); err == nil {
				t.Fatalf(
					"ensureTypeInfo(%s) succeeded before ILP32 target scalar enablement",
					name,
				)
			}

			addILP32NativeScalarTypes(types)
			info, err := ensureTypeInfo(name, types)
			if err != nil {
				t.Fatalf("ensureTypeInfo(%s): %v", name, err)
			}
			if info.Kind != TypePtr || info.SlotCount != 1 || !info.Public {
				t.Fatalf("type info = %#v, want public 1-slot TypePtr alias", info)
			}
		})
	}
}
