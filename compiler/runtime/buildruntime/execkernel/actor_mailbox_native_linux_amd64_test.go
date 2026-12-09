//go:build linux && amd64

package execkernel

import (
	"testing"
	"time"
)

// The race fixture runs the unselected Actor MailboxV2 native Code in one
// static ELF with native clone threads: producers loop RESERVE (retry on
// FULL), POSITION (retry on BUSY) and PUBLISH; one consumer loops RECEIVE
// and counts every node it gets. Every region is fixture-only RW memory.
const (
	amnRaceEnvV2       = uint64(0x1100000)
	amnRaceRingV2      = uint64(0x1200000)
	amnRaceNodesV2     = uint64(0x2000000)
	amnRaceReceivedV2  = uint64(0x3000000)
	amnRaceStackV2     = uint64(0x1800000)
	amnRaceStackSizeV2 = 16384

	amnRaceReadyV2    = 8
	amnRaceDoneV2     = 16
	amnRaceBadV2      = 24
	amnRaceNotifyV2   = 32
	amnRaceTornV2     = 40
	amnRaceFullV2     = 48
	amnRaceBusyV2     = 56
	amnRaceEmptyV2    = 64
	amnRaceMaxProdV2  = 72
	amnRaceMaxMsgV2   = 80
	amnRaceBudgetAtV2 = 1024
)

func amnRaceEntryLabelsV2(code ActorMailboxNativeCodeV2) map[string]uint32 {
	return map[string]uint32{
		"amn.e.init": code.InitOffset, "amn.e.reserve": code.ReserveOffset,
		"amn.e.position": code.PositionOffset, "amn.e.publish": code.PublishOffset,
		"amn.e.receive": code.ReceiveOffset,
	}
}

// amnRaceNodesImageV2 builds producers*messages valid user nodes. Node id
// has SenderGeneration id+1 and id%97 payload bytes.
func amnRaceNodesImageV2(total int) []byte {
	nodes := make([]byte, total*ActorMailboxNativeNodeBytesV2)
	for id := 0; id < total; id++ {
		node := nodes[id*ActorMailboxNativeNodeBytesV2:]
		payload := uint64(id % 97)
		units := (payload + 15) >> 4
		asnTestPutV1(node, 0, amnNodeHeadV2)
		asnTestPutV1(node, amnNodeTypeV2, 5)
		asnTestPutV1(node, amnNodeOwnerV2, 9)
		asnTestPutV1(node, amnNodeBytesV2, payload|units<<32)
		asnTestPutV1(node, amnNodeFlagsV2, uint64(1+id%2))
		asnTestPutV1(node, amnNodeSenderV2, 0x100000001)
		asnTestPutV1(node, amnNodeSenderGenV2, uint64(id)+1)
		asnTestPutV1(node, amnNodeDestV2, 7)
		if payload != 0 {
			asnTestPutV1(node, amnNodePayloadV2, 0x7000_0000_0000+uint64(id)<<8)
		}
		asnTestPutV1(node, amnNodeAllocV2, (payload+15)&^15+144)
	}
	return nodes
}

// amnRaceMagicCheckV2 jumps to bad unless RBX, RBP and R15 hold magic.
func amnRaceMagicCheckV2(e *kernelTurnEmitterV2) {
	for _, reg := range []int{3, tRBP, 15} {
		e.imm64(tR11, asnTestMagicV1(reg))
		e.regOp(0x39, true, reg, tR11)
		e.jcc(ccNE, "bad")
	}
}

// amnRaceAbortCheckV2 ends a retrying thread once another thread failed,
// so a failure exits instead of spinning until the timeout. R11 = control.
func amnRaceAbortCheckV2(e *kernelTurnEmitterV2) {
	e.cmpMemZero(tR11, amnRaceBadV2)
	e.jcc(ccNE, "finish")
	e.cmpMemZero(tR11, amnRaceTornV2)
	e.jcc(ccNE, "finish")
}

func amnRaceArgsV2(e *kernelTurnEmitterV2) {
	e.imm64(tRDI, amnRaceRingV2)
	e.imm64(tRSI, amnRaceEnvV2)
}

func runActorMailboxNativeRaceV2(t *testing.T, producers, messages int) [][]byte {
	t.Helper()
	mailbox, err := BuildActorMailboxNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorMailboxNativeCodeV2(mailbox); err != nil {
		t.Fatal(err)
	}
	total := producers * messages
	threads := producers + 1
	env := make([]byte, 4096)
	asnTestPutV1(env, ActorMailboxNativeEnvKindV2, 1)
	asnTestPutV1(env, ActorMailboxNativeEnvByteCapacityV2, ActorMailboxNativeByteCapacityMaxV2)
	asnTestPutV1(env, ActorMailboxNativeEnvGenerationV2, 7)
	asnTestPutV1(env, ActorMailboxNativeEnvBudgetWordV2, amnRaceEnvV2+amnRaceBudgetAtV2)
	asnTestPutV1(env, ActorMailboxNativeEnvBudgetLimitV2, ActorMailboxNativeUserBudgetV2)
	ring := make([]byte, 8192)
	received := make([]byte, (total*8+4095)&^4095)
	control := make([]byte, 4096)

	e := &kernelTurnEmitterV2{}
	e.jmp("main")
	e.align16()
	stub := asnTestCodeV1 + uint64(len(e.code))
	asnTestPutV1(env, ActorMailboxNativeEnvNotifyV2, stub)
	// Notify stub: count the call and prove 16-byte stack alignment.
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceNotifyV2)
	e.movRR(tRAX, tRSP)
	e.arith(4, true, tRAX, 15)
	e.arith(7, true, tRAX, 8)
	e.jcc(ccE, "stub.ok")
	e.lockInc(tR11, amnRaceBadV2)
	e.label("stub.ok")
	asnXor32(e, tRAX)
	asnRet(e)

	e.label("main")
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, 0, tRSP)
	amnRaceArgsV2(e)
	e.imm64(tRDX, amnRaceRingV2+ActorMailboxNativeRingBytesV2)
	e.call("amn.e.init")
	e.arith(7, false, tRAX, ActorMailboxNativeDoneV2)
	e.jcc(ccNE, "failure")
	for index := 0; index < threads; index++ {
		e.imm32(12, uint32(index))
		e.imm32(tRAX, 56)
		e.imm32(tRDI, 0x50f00) // VM|FS|FILES|SIGHAND|THREAD|SYSVSEM
		e.imm64(tRSI, amnRaceStackV2+uint64(index+1)*amnRaceStackSizeV2-64)
		e.imm32(tRDX, 0)
		e.imm32(tR10, 0)
		e.imm32(tR8, 0)
		e.emit(0x0f, 0x05)
		asnTest(e, tRAX)
		e.jcc(ccE, "thread")
		e.jcc(0x8c, "failure") // jl: clone failed
	}
	e.label("wait")
	e.emit(0xf3, 0x90)
	e.imm64(tR11, asnTestControlV1)
	e.cmpMemImm(tR11, amnRaceDoneV2, int32(threads))
	e.jcc(ccNE, "wait")
	for _, reg := range asnTestCalleeV1 {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	dumps := []asnTestRegionV1{
		{asnTestControlV1, control},
		{amnRaceEnvV2, env},
		{amnRaceRingV2, ring},
		{amnRaceReceivedV2, received},
	}
	asnTestEpilogueV1(e, dumps)

	// Thread: R12 index, R13 counter, R14 node; RBX, RBP, R15 hold magic.
	e.label("thread")
	for _, reg := range []int{3, tRBP, 15} {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	asnXor32(e, 13)
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceReadyV2)
	e.label("barrier")
	e.emit(0xf3, 0x90)
	e.cmpMemImm(tR11, amnRaceReadyV2, int32(threads))
	e.jcc(ccNE, "barrier")
	e.arith(7, true, 12, int32(producers))
	e.jcc(ccE, "consumer")

	e.label("produce")
	e.arith(7, true, 13, int32(messages))
	e.jcc(ccE, "finish")
	e.imul(14, 12, int32(messages))
	e.regOp(0x01, true, 14, 13) // add r14, r13
	e.shift(4, 14, 7)
	e.imm64(tR11, amnRaceNodesV2)
	e.regOp(0x01, true, 14, tR11)
	e.label("reserve")
	amnRaceArgsV2(e)
	e.movRR(tRDX, 14)
	e.call("amn.e.reserve")
	amnRaceMagicCheckV2(e)
	e.arith(7, false, tRAX, ActorMailboxNativeDoneV2)
	e.jcc(ccE, "position")
	e.arith(7, false, tRAX, ActorMailboxNativeFullV2)
	e.jcc(ccNE, "bad")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceFullV2)
	amnRaceAbortCheckV2(e)
	e.emit(0xf3, 0x90)
	e.jmp("reserve")
	e.label("position")
	amnRaceArgsV2(e)
	e.call("amn.e.position")
	amnRaceMagicCheckV2(e)
	e.arith(7, false, tRAX, ActorMailboxNativeDoneV2)
	e.jcc(ccE, "publish")
	e.arith(7, false, tRAX, ActorMailboxNativeBusyV2)
	e.jcc(ccNE, "bad")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceBusyV2)
	amnRaceAbortCheckV2(e)
	e.emit(0xf3, 0x90)
	e.jmp("position")
	e.label("publish")
	e.movRR(tRCX, tRDX)
	amnRaceArgsV2(e)
	e.movRR(tRDX, 14)
	e.imm32(tR8, 0)
	e.call("amn.e.publish")
	amnRaceMagicCheckV2(e)
	e.arith(7, false, tRAX, ActorMailboxNativeDoneV2)
	e.jcc(ccNE, "bad")
	e.arith(0, true, 13, 1)
	e.jmp("produce")

	// Consumer: R13 received count; R14 the received node.
	e.label("consumer")
	e.arith(7, true, 13, int32(total))
	e.jcc(ccE, "finish")
	amnRaceArgsV2(e)
	e.call("amn.e.receive")
	amnRaceMagicCheckV2(e)
	e.arith(7, false, tRAX, ActorMailboxNativeDoneV2)
	e.jcc(ccE, "got")
	e.arith(7, false, tRAX, ActorMailboxNativeEmptyV2)
	e.jcc(ccNE, "bad")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceEmptyV2)
	amnRaceAbortCheckV2(e)
	e.emit(0xf3, 0x90)
	e.jmp("consumer")
	e.label("got")
	e.movRR(14, tRDX)
	e.imm64(tR11, amnRaceNodesV2)
	e.regOp(0x29, true, 14, tR11) // sub r14, r11
	e.jcc(ccB, "torn")
	e.movRR(tRAX, 14)
	e.arith(4, true, tRAX, 127)
	e.jcc(ccNE, "torn")
	e.shift(5, 14, 7)
	e.arith(7, true, 14, int32(total))
	e.jcc(ccAE, "torn")
	e.load(tRAX, tRDX, amnNodeSenderGenV2)
	e.arith(5, true, tRAX, 1)
	asnCmp(e, tRAX, 14)
	e.jcc(ccNE, "torn")
	e.shift(4, 14, 3)
	e.imm64(tR11, amnRaceReceivedV2)
	e.regOp(0x01, true, 14, tR11)
	e.lockInc(14, 0)
	// Track the largest producer and message counts the consumer observes.
	e.imm64(tR11, amnRaceRingV2)
	e.load(tRAX, tR11, amnReservationV2)
	e.imm64(tR11, asnTestControlV1)
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 1)
	e.arith(4, true, tRCX, 127)
	e.cmpRegMem(tRCX, tR11, amnRaceMaxProdV2)
	e.jcc(ccB, "maxmsg")
	e.store(tR11, amnRaceMaxProdV2, tRCX)
	e.label("maxmsg")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 8)
	e.arith(4, true, tRCX, 1023)
	e.cmpRegMem(tRCX, tR11, amnRaceMaxMsgV2)
	e.jcc(ccB, "counted")
	e.store(tR11, amnRaceMaxMsgV2, tRCX)
	e.label("counted")
	e.arith(0, true, 13, 1)
	e.jmp("consumer")

	e.label("torn")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceTornV2)
	e.jmp("finish")
	e.label("bad")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceBadV2)
	e.label("finish")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, amnRaceDoneV2)
	e.imm32(tRAX, 60) // exit this thread only
	e.imm32(tRDI, 0)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)

	e.align16()
	start := len(e.code)
	for name, offset := range amnRaceEntryLabelsV2(mailbox) {
		e.labels[name] = start + int(offset)
	}
	e.code = append(e.code, mailbox.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	data := append([]asnTestRegionV1{}, dumps...)
	data = append(data,
		asnTestRegionV1{amnRaceNodesV2, amnRaceNodesImageV2(total)},
		asnTestRegionV1{amnRaceStackV2, make([]byte, threads*amnRaceStackSizeV2)})
	return asnTestExecV1(t, code, data, dumps, 120*time.Second)
}

func TestActorMailboxNativeV2RaceConservesCredits(t *testing.T) {
	for _, producers := range []int{4, 8} {
		const messages = 4096
		out := runActorMailboxNativeRaceV2(t, producers, messages)
		control, env, ring, received := out[0], out[1], out[2], out[3]
		total := producers * messages
		for _, counter := range []struct {
			name   string
			offset int
		}{{"bad", amnRaceBadV2}, {"torn", amnRaceTornV2}} {
			if value := asnTestGetV1(control, counter.offset); value != 0 {
				t.Fatalf("%d producers: %s = %d", producers, counter.name, value)
			}
		}
		if done := asnTestGetV1(control, amnRaceDoneV2); done != uint64(producers+1) {
			t.Fatalf("%d producers: %d threads finished", producers, done)
		}
		for id := 0; id < total; id++ {
			if count := asnTestGetV1(received, id*8); count != 1 {
				t.Fatalf("%d producers: node %d received %d times", producers, id, count)
			}
		}
		word := asnTestGetV1(ring, amnReservationV2)
		budget := asnTestGetV1(env, amnRaceBudgetAtV2)
		enqueue := asnTestGetV1(ring, amnEnqueueV2)
		dequeue := asnTestGetV1(ring, amnDequeueV2)
		notify := asnTestGetV1(control, amnRaceNotifyV2)
		if word != 0 || budget != 0 || enqueue != uint64(total) || dequeue != uint64(total) ||
			notify != uint64(total) {
			t.Fatalf("%d producers: word %#x budget %d enq %d deq %d notify %d",
				producers, word, budget, enqueue, dequeue, notify)
		}
		maxProducers := asnTestGetV1(control, amnRaceMaxProdV2)
		maxMessages := asnTestGetV1(control, amnRaceMaxMsgV2)
		if maxProducers > uint64(producers) || maxMessages > ActorMailboxNativeUserCellsV2 {
			t.Fatalf("%d producers: observed %d producers, %d messages",
				producers, maxProducers, maxMessages)
		}
		for cell := 0; cell < ActorMailboxNativeUserCellsV2; cell++ {
			at := ActorMailboxNativeRingBytesV2 + cell*ActorMailboxNativeCellBytesV2
			sequence, node := asnTestGetV1(ring, at), asnTestGetV1(ring, at+8)
			// total is a multiple of the capacity, so cell c was last
			// received at total-capacity+c and now waits for total+c.
			if node != 0 || sequence != uint64(total+cell) {
				t.Fatalf("%d producers: cell %d seq %d node %#x", producers, cell, sequence, node)
			}
		}
		t.Logf("race producers=%d consumer=1 messages=%d received_once=%d full_retries=%d "+
			"busy_retries=%d empty_polls=%d max_producers=%d max_messages=%d notify=%d",
			producers, total, total, asnTestGetV1(control, amnRaceFullV2),
			asnTestGetV1(control, amnRaceBusyV2), asnTestGetV1(control, amnRaceEmptyV2),
			maxProducers, maxMessages, notify)
	}
}
