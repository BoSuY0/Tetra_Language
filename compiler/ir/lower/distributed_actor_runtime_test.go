package lower

import (
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func TestLowerDistributedActorRuntimeBuiltins(t *testing.T) {
	src := []byte(`
func worker() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let _connected: Int = core.actor_node_connect(2, 5010)
    let peer: actor = core.spawn_remote(2, "worker")
    let _status: Int = core.actor_node_status(2)
    return core.send(peer, 7)
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	mainFn := findIRFuncByName(t, irProg.Funcs, "main")
	for _, name := range []string{
		"__tetra_actor_node_connect",
		"__tetra_actor_spawn_remote",
		"__tetra_actor_node_status",
		"__tetra_actor_send",
	} {
		if !hasIRCallName(mainFn, name) {
			t.Fatalf("main is missing %s call: %#v", name, mainFn.Instrs)
		}
	}
}

func TestLowerActorRefInternalBuiltins(t *testing.T) {
	src := []byte(`
func main() -> Int
uses actors:
    unsafe:
        let peer: actor = core.actor_ref_local(7, 1)
        return core.actor_ref_slot(peer)
    return 0
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	mainFn := findIRFuncByName(t, irProg.Funcs, "main")
	for _, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRCall {
			t.Fatalf(
				"actor_ref helpers should lower without runtime calls, got %#v",
				instr,
			)
		}
	}
	hasStoreLocal := false
	for _, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRStoreLocal {
			hasStoreLocal = true
			break
		}
	}
	if !hasStoreLocal {
		t.Fatalf(
			"actor_ref_slot should discard the high actor slot: %#v",
			mainFn.Instrs,
		)
	}
}

func TestLowerActorRelationLifecycleRuntimeBuiltins(t *testing.T) {
	src := []byte(`
func worker() -> Int:
    return 0

func main() -> Int
uses actors:
    let peer: actor = core.spawn("worker")
    let _status: actor.status = core.actor_status(peer)
    let _raw_status: actor.status_result_raw = core.actor_status_raw(peer)
    let _waited: actor.wait_result = core.actor_wait(peer)
    let _waited_until: actor.wait_result = core.actor_wait_until(peer, 10)
    let reason: actor.exit_reason = core.actor_exit_reason(peer)
    let monitor: actor.monitor = core.actor_monitor(peer)
    let linked: Int = core.actor_link(peer)
    let unlinked: Int = core.actor_unlink(peer)
    let demonitored: Int = core.actor_demonitor(monitor)
    let stopped: Int = core.actor_stop(peer, reason)
    let trapped: Int = core.actor_set_trap_exit(1)
    return linked + unlinked + demonitored + stopped + trapped
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	mainFn := findIRFuncByName(t, irProg.Funcs, "main")
	actorSlots := runtimeabi.ActorHandleABI().RefSlots
	tests := []struct {
		name string
		args int
		rets int
	}{
		{name: "__tetra_actor_status", args: actorSlots, rets: 1},
		{name: "__tetra_actor_status_raw", args: actorSlots, rets: 2},
		{name: "__tetra_actor_wait", args: actorSlots, rets: 2},
		{name: "__tetra_actor_wait_until", args: actorSlots + 1, rets: 2},
		{name: "__tetra_actor_exit_reason", args: actorSlots, rets: 1},
		{name: "__tetra_actor_monitor", args: actorSlots, rets: 1},
		{name: "__tetra_actor_link", args: actorSlots, rets: 1},
		{name: "__tetra_actor_unlink", args: actorSlots, rets: 1},
		{name: "__tetra_actor_demonitor", args: 1, rets: 1},
		{name: "__tetra_actor_stop", args: actorSlots + 1, rets: 1},
		{name: "__tetra_actor_set_trap_exit", args: 1, rets: 1},
	}
	for _, tt := range tests {
		if countCall(mainFn.Instrs, tt.name, tt.args, tt.rets) != 1 {
			t.Fatalf(
				"main missing call %s/%d/%d: %#v",
				tt.name,
				tt.args,
				tt.rets,
				mainFn.Instrs,
			)
		}
	}
}

func TestLowerActorSystemReceiveRuntimeBuiltins(t *testing.T) {
	src := []byte(`
func blocking() -> actor.system_recv_raw
uses actors, runtime:
    return core.actor_recv_system()

func poll() -> actor.system_recv_raw
uses actors:
    return core.actor_recv_system_poll()

func timed() -> actor.system_recv_raw
uses actors, runtime:
    return core.actor_recv_system_until(10)

func main() -> Int:
    return 0
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	allInstrs := append(
		append(
			findIRFuncByName(t, irProg.Funcs, "blocking").Instrs,
			findIRFuncByName(t, irProg.Funcs, "poll").Instrs...,
		),
		findIRFuncByName(t, irProg.Funcs, "timed").Instrs...,
	)
	if got := countCall(allInstrs, "__tetra_actor_recv_system_begin", 2, 1); got != 3 {
		t.Fatalf("system receive begin calls = %d, want 3: %#v", got, allInstrs)
	}
	rawSlots := runtimeabi.ActorHandleABI().RefSlots + 7
	if got, want := countCall(allInstrs, ("__tetra_actor_recv_sys"+
		"tem_slot"), 1, 1), 3*(rawSlots-1); got != want {
		t.Fatalf("system receive slot calls = %d, want %d: %#v", got, want, allInstrs)
	}
	if got := countCall(allInstrs, "__tetra_actor_recv_system_count", 0, 1); got != 3 {
		t.Fatalf("system receive count calls = %d, want 3: %#v", got, allInstrs)
	}
	requireConstPairBeforeCall(t, allInstrs, "__tetra_actor_recv_system_begin", 0, 0)
	requireConstPairBeforeCall(t, allInstrs, "__tetra_actor_recv_system_begin", 1, 0)
	requireConstPairBeforeCall(t, allInstrs, "__tetra_actor_recv_system_begin", 2, 10)
}

func requireConstPairBeforeCall(
	t *testing.T,
	instrs []ir.IRInstr,
	name string,
	first int32,
	second int32,
) {
	t.Helper()
	for i, instr := range instrs {
		if instr.Kind != ir.IRCall || instr.Name != name {
			continue
		}
		if i < 2 {
			continue
		}
		a := instrs[i-2]
		b := instrs[i-1]
		if a.Kind == ir.IRConstI32 && a.Imm == first &&
			b.Kind == ir.IRConstI32 && b.Imm == second {
			return
		}
	}
	t.Fatalf(
		"missing const pair (%d,%d) before %s call: %#v",
		first,
		second,
		name,
		instrs,
	)
}
