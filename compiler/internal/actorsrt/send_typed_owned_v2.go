package actorsrt

import (
	"encoding/binary"
	"sync"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	buildactors "tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
)

// These factories are selected only after the compiler verifies an explicit-V2
// owned send or receive. The ordinary factories keep the predecessor bytes.
func BuildLinuxX64SendTypedOwnedV2(entries []string) (*tobj.Object, error) {
	object, err := buildLinuxX64SendTypedOwnedV2(entries, true)
	if err != nil {
		return nil, err
	}
	if err := buildactors.AppendActorSwitchV2LinuxX64(object); err != nil {
		return nil, err
	}
	return object, nil
}

// Native protocol fixtures use the ordinary variant with the real Memory provider.
func BuildLinuxX64OrdinaryDynamicSendTypedOwnedV2(entries []string) (*tobj.Object, error) {
	return buildLinuxX64SendTypedOwnedV2(entries, false)
}

func buildLinuxX64SendTypedOwnedV2(entries []string, integrated bool) (*tobj.Object, error) {
	abi := x64abi.LinuxSysV()
	return buildSysVUnixX64(entries, abi.SysMmap, abi.SysMunmap, 0x22,
		integrated, true, SurfaceHostIPCOptions{}, true)
}

// The 96-byte predecessor node and scheduler offsets stay unchanged. A node
// at pool offset n has a private row at 2*n. Only explicit-V2 lowering can
// configure the root callbacks or publish a nonzero fingerprint in a row.
const (
	ownedRootDomainV2          = 0
	ownedRootAuthorityV2       = 8
	ownedRootBindingCallbackV2 = 16
	ownedDropBeginCallbackV2   = 24
	ownedDropFinishCallbackV2  = 32
	ownedSendStatusV2          = 40
	ownedSendNodeV2            = 48
	ownedSendActiveV2          = 56
	ownedRecvRowV2             = 64
	ownedRecvActorV2           = 144
	ownedRecvIntentV2          = 160
	ownedFailedRowV2           = 1280
	ownedFailedSlotsV2         = 1360
	ownedRowsMappingV2         = 2040
	ownedNodeRowsV2            = 2048
	ownedMailboxDataBytesV2    = ownedNodeRowsV2 + 2*msgPoolSize
	ownedRowTypeV2             = 0
	ownedRowTokenV2            = 8
)

type ownedMailboxEmitterV2 struct {
	e         *x64.Emitter
	calls     *[]callPatch
	relocs    []tobj.Reloc
	poolBytes uint32
}

var ownedMailboxEmittersV2 sync.Map // *x64.Emitter -> *ownedMailboxEmitterV2

func newOwnedMailboxEmitterV2(
	e *x64.Emitter, mmap uint32, calls *[]callPatch, needed bool,
	poolBytes uint32,
) *ownedMailboxEmitterV2 {
	if !needed || mmap != 9 { // Gate sidecar, helper definitions and all inline hooks together.
		return nil
	}
	c := &ownedMailboxEmitterV2{e: e, calls: calls, poolBytes: poolBytes}
	ownedMailboxEmittersV2.Store(e, c)
	return c
}

func (c *ownedMailboxEmitterV2) close() {
	if c != nil {
		ownedMailboxEmittersV2.Delete(c.e)
	}
}

func (c *ownedMailboxEmitterV2) object(obj *tobj.Object) *tobj.Object {
	if c != nil {
		// Use the predecessor's ordinary mutable Data placement. Ordinary
		// NOBITS would require a separate P68 placement proof. These bounded
		// zero bytes and their exact relocations remain in the trusted object.
		base := (len(obj.Data) + 15) &^ 15
		staticBytes := ownedMailboxDataBytesV2
		if c.poolBytes != msgPoolSize {
			staticBytes = ownedNodeRowsV2
		}
		obj.Data = append(obj.Data, make([]byte, base-len(obj.Data)+staticBytes)...)
		for _, reloc := range c.relocs {
			reloc.Addend += uint32(base)
			obj.Relocs = append(obj.Relocs, reloc)
		}
	}
	return obj
}

// Larger pools keep only the root fields in the image. Linux commits row
// pages as messages use them; the pool budget also bounds this mapping.
func (c *ownedMailboxEmitterV2) mapRows(mmap, mapFlags uint32) error {
	if c.poolBytes == msgPoolSize {
		return nil
	}
	emitMmapAnon(c.e, int32(2*c.poolBytes), mmap, mapFlags)
	if err := emitRequireActorMapping(c.e); err != nil {
		return err
	}
	c.metadata(2, ownedRowsMappingV2)
	c.store(2, 0, 0)
	return nil
}

func (c *ownedMailboxEmitterV2) appendFunctions(emit func(string, func() error) error) error {
	if c == nil {
		return nil
	}
	for _, fn := range []struct {
		name string
		body func()
	}{
		{"__tetra_actor_owned_configure_v2", c.configure},
		{"__tetra_actor_owned_row_v2", c.row},
		{"__tetra_actor_owned_drop_v2", c.drop},
		{"__tetra_actor_owned_release_row_v2", c.releaseRow},
		{"__tetra_actor_owned_recycle_v2", c.recycle},
		{"__tetra_actor_owned_drain_actor_v2", c.drainActor},
		{"__tetra_actor_owned_drain_all_v2", c.drainAll},
		{"__tetra_actor_owned_send_begin_v2", c.sendBegin},
		{"__tetra_actor_owned_send_slot_v2", c.sendSlot},
		{"__tetra_actor_owned_send_leaf_v2", c.sendLeaf},
		{"__tetra_actor_owned_send_commit_v2", c.sendCommit},
		{"__tetra_actor_owned_recv_transfer_v2", c.recvTransfer},
		{"__tetra_actor_owned_recv_discard_v2", c.recvDiscard},
		{"__tetra_actor_owned_recv_begin_v2", c.recvBegin},
		{"__tetra_actor_owned_recv_token_v2", c.recvToken},
		{"__tetra_actor_owned_recv_claim_v2", c.recvClaim},
		{"__tetra_actor_owned_fatal_v2", c.fatal},
	} {
		if err := emit(fn.name, func() error { fn.body(); return nil }); err != nil {
			return err
		}
	}
	return nil
}

// Small private assembler helpers use only volatile registers. Each native
// C-ABI helper saves RBP and aligns its own frame, including internal recycle
// calls made from predecessor paths at different stack depths.
func (c *ownedMailboxEmitterV2) rex(wide bool, reg, base int) {
	rex := byte(0x40 | (reg>>3)<<2 | base>>3)
	if wide {
		rex |= 8
	}
	if rex != 0x40 {
		c.e.Emit(rex)
	}
}

func (c *ownedMailboxEmitterV2) mov(dst, src int) {
	c.rex(true, src, dst)
	c.e.Emit(0x89, byte(0xc0|(src&7)<<3|dst&7))
}

func (c *ownedMailboxEmitterV2) mem(op byte, reg, base int, disp int32) {
	c.rex(true, reg, base)
	c.e.Emit(op, byte(0x80|(reg&7)<<3|base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(disp))
}

func (c *ownedMailboxEmitterV2) load(reg, base int, disp int32) {
	c.mem(0x8b, reg, base, disp)
}
func (c *ownedMailboxEmitterV2) store(base int, disp int32, reg int) {
	c.mem(0x89, reg, base, disp)
}
func (c *ownedMailboxEmitterV2) load32(reg, base int, disp int32) {
	c.rex(false, reg, base)
	c.e.Emit(0x8b, byte(0x80|(reg&7)<<3|base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(disp))
}
func (c *ownedMailboxEmitterV2) imm(reg int, value uint64) {
	c.rex(true, 0, reg)
	c.e.Emit(0xb8 | byte(reg&7))
	c.e.Buf = binary.LittleEndian.AppendUint64(c.e.Buf, value)
}
func (c *ownedMailboxEmitterV2) bin(op byte, dst, src int) {
	c.rex(true, src, dst)
	c.e.Emit(op, byte(0xc0|(src&7)<<3|dst&7))
}
func (c *ownedMailboxEmitterV2) call(name string) {
	*c.calls = append(*c.calls, callPatch{at: c.e.CallRel32(), name: name})
}
func (c *ownedMailboxEmitterV2) indirect(reg int) {
	c.rex(false, 0, reg)
	c.e.Emit(0xff, byte(0xd0|reg&7))
}
func (c *ownedMailboxEmitterV2) metadata(reg int, offset uint32) {
	c.rex(true, reg, 0)
	c.e.Emit(0x8d, byte(0x05|(reg&7)<<3), 0, 0, 0, 0)
	c.relocs = append(c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(c.e.Buf) - 4), Addend: offset})
}
func (c *ownedMailboxEmitterV2) frame(bytes uint32) {
	c.e.PushRbp()
	c.e.MovRbpRsp()
	c.e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp,-16
	c.e.SubRspImm32(int32(bytes))
}
func (c *ownedMailboxEmitterV2) ret() { c.e.Leave(); c.e.Ret() }
func (c *ownedMailboxEmitterV2) patch(at int) {
	if err := x64.PatchRel32(c.e.Buf, at, len(c.e.Buf)); err != nil {
		panic(err)
	}
}
func (c *ownedMailboxEmitterV2) requireEqual() {
	ok := c.e.JzRel32()
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(ok)
}
func (c *ownedMailboxEmitterV2) requireNonzero(reg int) {
	c.bin(0x85, reg, reg)
	ok := c.e.JnzRel32()
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(ok)
}

func (c *ownedMailboxEmitterV2) configure() {
	// rdi/domain, rsi/authority, rdx/root accessor, rcx/drop_begin, r8/drop_finish.
	c.frame(64)
	for index, reg := range []int{7, 6, 2, 1, 8} {
		c.store(5, -8*int32(index+1), reg)
		c.requireNonzero(reg)
	}
	c.indirect(2) // Root accessor returns the frozen (RAX,RDX) pair.
	c.load(1, 5, -8)
	c.bin(0x39, 0, 1)
	c.requireEqual()
	c.load(1, 5, -16)
	c.bin(0x39, 2, 1)
	c.requireEqual()
	c.metadata(10, 0)
	c.load(0, 10, ownedRootDomainV2)
	c.bin(0x85, 0, 0)
	fresh := c.e.JzRel32()
	for index := 0; index < 5; index++ {
		c.load(0, 10, int32(index*8))
		c.load(1, 5, -8*int32(index+1))
		c.bin(0x39, 0, 1)
		c.requireEqual()
	}
	c.patch(fresh)
	for index := 0; index < 5; index++ {
		c.load(0, 5, -8*int32(index+1))
		c.store(10, int32(index*8), 0)
	}
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) row() {
	// rdi is an exact predecessor pool node; return its private row in RAX.
	c.mov(0, 7)
	c.load(1, 15, schedMsgBaseOff)
	c.bin(0x29, 0, 1)
	c.imm(1, uint64(c.poolBytes-msgSize))
	c.bin(0x39, 0, 1)
	c.e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	inRange := len(c.e.Buf) - 4
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(inRange)
	c.bin(0x01, 0, 0)
	if c.poolBytes == msgPoolSize {
		c.metadata(1, ownedNodeRowsV2)
	} else {
		c.metadata(1, ownedRowsMappingV2)
		c.load(1, 1, 0)
		c.requireNonzero(1)
	}
	c.bin(0x01, 0, 1)
	c.e.Ret()
}

func (c *ownedMailboxEmitterV2) fatal() {
	message := []byte("tetra: fatal actor ACTOROWN2001 process_root_payload_contract_violation\n")
	c.e.MovEaxImm32(1)
	c.e.MovEdiImm32(2)
	addr := c.e.LeaRsiRipDisp()
	c.e.MovEdxImm32(uint32(len(message)))
	c.e.Syscall()
	c.e.MovEaxImm32(60)
	c.e.MovEdiImm32(70)
	c.e.Syscall()
	c.e.Emit(0x0f, 0x0b)
	c.patch(addr)
	c.e.Buf = append(c.e.Buf, message...)
}
