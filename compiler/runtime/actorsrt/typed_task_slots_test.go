package actorsrt

import (
	"bytes"
	"strings"
	"testing"
	"tetra_language/compiler/codegen/backend/x64"
)

func TestEmitTaskJoinEntrypointsTreatReclaimableTargetsAsDone(t *testing.T) {
	tests := []struct {
		name string
		emit func(e *x64.Emitter, patches *[]callPatch) error
		want []byte
	}{
		{
			name: "join_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinI32(e, false, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "join_result_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinI32(e, true, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "join_until_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinUntilI32(e, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "poll_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskPollI32(e)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "typed_compact",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinTyped(e, 4, patches)
			},
			want: movMem32RdiDispImm32Encoding(actorTaskCountOff, 0),
		},
		{
			name: "typed_staged",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinTyped(e, 5, patches)
			},
			want: movMem32RdiDispImm32Encoding(actorTaskCountOff, 0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &x64.Emitter{}
			var patches []callPatch
			if err := tt.emit(e, &patches); err != nil {
				t.Fatalf("%s emit: %v", tt.name, err)
			}
			if !containsFragmentsInOrder(
				e.Buf,
				movEaxFromRdiDispEncoding(actorStatusOff),
				cmpEaxImm32Encoding(statusDone),
				cmpEaxImm32Encoding(statusReclaimable),
				tt.want,
			) {
				t.Fatalf("%s must treat reclaimable task targets as done terminal targets", tt.name)
			}
		})
	}
}

func TestEmitTaskJoinEntrypointsMarkDoneTargetsReclaimableAfterResultRead(t *testing.T) {
	reclaimStore := movMem32RdiDispImm32Encoding(actorStatusOff, statusReclaimable)
	tests := []struct {
		name string
		emit func(e *x64.Emitter, patches *[]callPatch) error
		want []byte
	}{
		{
			name: "join_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinI32(e, false, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "join_result_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinI32(e, true, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "join_until_i32",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinUntilI32(e, patches)
			},
			want: movEaxFromRdiDispEncoding(actorExitCodeOff),
		},
		{
			name: "typed_compact",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinTyped(e, 4, patches)
			},
			want: movMem32RdiDispImm32Encoding(actorTaskCountOff, 0),
		},
		{
			name: "typed_staged",
			emit: func(e *x64.Emitter, patches *[]callPatch) error {
				return emitTaskJoinTyped(e, 5, patches)
			},
			want: movMem32RdiDispImm32Encoding(actorTaskCountOff, 0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &x64.Emitter{}
			var patches []callPatch
			if err := tt.emit(e, &patches); err != nil {
				t.Fatalf("%s emit: %v", tt.name, err)
			}
			if !containsFragmentsInOrder(
				e.Buf,
				movEaxFromRdiDispEncoding(actorStatusOff),
				cmpEaxImm32Encoding(statusDone),
				cmpEaxImm32Encoding(statusReclaimable),
				tt.want,
				reclaimStore,
			) {
				t.Fatalf(
					"%s must mark joined done task targets reclaimable after reading result",
					tt.name,
				)
			}
		})
	}
}

func TestEmitTaskJoinTypedSlotBounds(t *testing.T) {
	tests := []struct {
		name  string
		slots int
		ok    bool
	}{
		{name: "slot_1_rejected", slots: 1, ok: false},
		{name: "slot_2_allowed", slots: 2, ok: true},
		{name: "slot_4_allowed", slots: 4, ok: true},
		{name: "slot_5_allowed", slots: 5, ok: true},
		{name: "slot_8_allowed", slots: 8, ok: true},
		{name: "slot_9_rejected", slots: 9, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &x64.Emitter{}
			var patches []callPatch
			err := emitTaskJoinTyped(e, tt.slots, &patches)
			if tt.ok {
				if err != nil {
					t.Fatalf("emitTaskJoinTyped(%d): %v", tt.slots, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error for slot count %d", tt.slots)
			}
			if !strings.Contains(err.Error(), "unsupported typed task join slot count") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestEmitTaskJoinTypedClearsTargetResultSlotsAfterJoin(t *testing.T) {
	tests := []struct {
		name             string
		slots            int
		minSlotZeroCount int
	}{
		{name: "compact", slots: 4, minSlotZeroCount: 1},
		{name: "staged", slots: 5, minSlotZeroCount: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &x64.Emitter{}
			var patches []callPatch
			if err := emitTaskJoinTyped(e, tt.slots, &patches); err != nil {
				t.Fatalf("emitTaskJoinTyped(%d): %v", tt.slots, err)
			}

			countClear := movMem32RdiDispImm32Encoding(actorTaskCountOff, 0)
			if got := bytes.Count(e.Buf, countClear); got < 1 {
				t.Fatalf(
					"emitTaskJoinTyped(%d) task count clears = %d, want target result count clear",
					tt.slots,
					got,
				)
			}
			for slot := 0; slot < tt.slots; slot++ {
				slotClear := movMem32RdiDispImm32Encoding(
					actorTaskSlot0Off+int32(slot*4),
					0,
				)
				if got := bytes.Count(e.Buf, slotClear); got < tt.minSlotZeroCount {
					t.Fatalf(
						"emitTaskJoinTyped(%d) slot %d clears = %d, want at least %d",
						tt.slots,
						slot,
						got,
						tt.minSlotZeroCount,
					)
				}
			}
		})
	}
}

func TestEmitTaskResultGetClearsCurrentStagedSlotAfterRead(t *testing.T) {
	e := &x64.Emitter{}
	if err := emitTaskResultGet(e); err != nil {
		t.Fatalf("emitTaskResultGet: %v", err)
	}
	slotClear := movMem32RdiDispImm32Encoding(0, 0)
	if got := bytes.Count(e.Buf, slotClear); got < 1 {
		t.Fatalf("emitTaskResultGet slot clears = %d, want current staged slot clear", got)
	}
}

func TestEmitTaskJoinTypedWrapperWindowsX64SlotBounds(t *testing.T) {
	tests := []struct {
		name  string
		slots int
		ok    bool
	}{
		{name: "slot_1_rejected", slots: 1, ok: false},
		{name: "slot_2_allowed", slots: 2, ok: true},
		{name: "slot_4_allowed", slots: 4, ok: true},
		{name: "slot_5_allowed", slots: 5, ok: true},
		{name: "slot_8_allowed", slots: 8, ok: true},
		{name: "slot_9_rejected", slots: 9, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &x64.Emitter{}
			var patches []callPatch
			err := emitTaskJoinTypedWrapperWindowsX64(
				e,
				tt.slots,
				"__tetra_task_join_typed_impl",
				&patches,
			)
			if tt.ok {
				if err != nil {
					t.Fatalf("emitTaskJoinTypedWrapperWindowsX64(%d): %v", tt.slots, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error for slot count %d", tt.slots)
			}
			if !strings.Contains(err.Error(), "unsupported typed task join wrapper slots") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
