//go:build linux && amd64

package memrt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The domain_move transfer-lock tests drive one native program per test. The
// program writes framed records to stdout: a status after every move, and a
// byte snapshot of the runtime root, the first domain slots, the allocator
// authority records and the issued direct metadata rows before and after
// every move that must be mutation-free. The Go side compares the records.

const (
	dmlRax byte = 0
	dmlRcx byte = 1
	dmlRdx byte = 2
	dmlRsp byte = 4
	dmlRsi byte = 6
	dmlRdi byte = 7
	dmlR10 byte = 10
	dmlR12 byte = 12
	dmlR13 byte = 13
	dmlR14 byte = 14
	dmlR15 byte = 15

	dmlFrameBytes = 0x1000
	dmlHeader     = 0x040
	dmlPayload    = 0x050
	dmlHandles    = 0x080
	dmlScratch    = 0x0c0
	dmlShared     = 0x0f8
	dmlAllocs     = 0x200
	dmlBatch      = 0x400

	dmlKindStatus   = 1
	dmlKindSnapshot = 2
	dmlKindHandles  = 3
	dmlKindShared   = 4
	dmlKindFail     = 9

	dmlRootBytes      = 16384
	dmlDomainBytes    = 4096 + 8*128
	dmlAuthorityBytes = 1024
	dmlFixedBytes     = dmlRootBytes + dmlDomainBytes + dmlAuthorityBytes
	dmlBlockBytes     = 65536
	dmlLabelBase      = 1000
	dmlChildBadExit   = 241
	dmlChildEntryBase = 128
	dmlSharedBytes    = 256
	dmlThreadRounds   = 10000
)

type dmlExpect struct {
	tag    uint32
	name   string
	want   runtimeabi.MemoryRuntimeV2StatusCode
	frozen bool
}

type dmlProgram struct {
	e       *x64.Emitter
	relocs  []tobj.Reloc
	fails   []int
	labels  []string
	nextTag uint32
	expects []dmlExpect
	loc     []int
	names   map[uint32]string
}

type dmlMove struct {
	name     string
	entries  []int
	dest     int
	want     runtimeabi.MemoryRuntimeV2StatusCode
	kind     uint32
	kindSet  bool
	count    uint32
	countSet bool
	entryPtr int // 0 batch, 1 null, 2 batch+1
	logical  uint32
	logSet   bool
	flags    uint32
	destAdd  uint64
	authFrom int // 0 means the destination handle
	patch    func(p *dmlProgram)
	frozen   bool
}

func dmlHandleAt(j int) int32 { return int32(dmlHandles + 8*j) }
func dmlAllocAt(i int) int32  { return int32(dmlAllocs + 32*i) }
func dmlBatchAt(k int) int32  { return int32(dmlBatch + 32*k) }

func dmlMem(e *x64.Emitter, op, reg, base byte, disp int32) {
	rex := 0x48 | (reg>>3)<<2 | base>>3
	modrm := 0x80 | (reg&7)<<3 | base&7
	if base&7 == 4 {
		e.Emit(rex, op, modrm, 0x24)
	} else {
		e.Emit(rex, op, modrm)
	}
	emitDomainUint32(e, uint32(disp))
}

func dmlLoad(e *x64.Emitter, reg, base byte, disp int32)       { dmlMem(e, 0x8b, reg, base, disp) }
func dmlStore(e *x64.Emitter, base byte, disp int32, reg byte) { dmlMem(e, 0x89, reg, base, disp) }
func dmlLea(e *x64.Emitter, reg, base byte, disp int32)        { dmlMem(e, 0x8d, reg, base, disp) }
func dmlInc(e *x64.Emitter, base byte, disp int32)             { dmlMem(e, 0xff, 0, base, disp) }

func dmlMovImm(e *x64.Emitter, reg byte, value uint64) {
	e.Emit(0x48|reg>>3, 0xb8+reg&7)
	emitWorkerUint64ForTest(e, value)
}

func dmlMovRR(e *x64.Emitter, dst, src byte) {
	e.Emit(0x48|(src>>3)<<2|dst>>3, 0x89, 0xc0|(src&7)<<3|dst&7)
}

func dmlStoreImm(e *x64.Emitter, base byte, disp int32, value uint64) {
	dmlMovImm(e, dmlRax, value)
	dmlStore(e, base, disp, dmlRax)
}

func dmlStoreDword(e *x64.Emitter, disp int32, value uint32) {
	e.Emit(0xc7, 0x84, 0x24) // mov dword [rsp+disp32], imm32
	emitDomainUint32(e, uint32(disp))
	emitDomainUint32(e, value)
}

func dmlCopy(e *x64.Emitter, dst, src int32) {
	dmlLoad(e, dmlRax, dmlRsp, src)
	dmlStore(e, dmlRsp, dst, dmlRax)
}

func (p *dmlProgram) label(name string) uint32 {
	p.labels = append(p.labels, name)
	return uint32(dmlLabelBase + len(p.labels) - 1)
}

func (p *dmlProgram) failNow(name string) {
	emitLifecycleFailureForTest(p.e, p.label(name), &p.fails)
}

func (p *dmlProgram) expectEax(status runtimeabi.MemoryRuntimeV2StatusCode, name string) {
	p.e.Emit(0x3d) // cmp eax, imm32
	emitDomainUint32(p.e, uint32(status))
	ok := p.e.JzRel32()
	p.failNow(name)
	patchRuntimeJumpForTest(p.e, ok)
}

func (p *dmlProgram) tag() uint32 {
	p.nextTag += 4
	return p.nextTag
}

func (p *dmlProgram) namedTag(name string) uint32 {
	tag := p.tag()
	if p.names == nil {
		p.names = map[uint32]string{}
	}
	p.names[tag] = name
	return tag
}

// lastStatus names the last status record a failed run wrote.
func (p *dmlProgram) lastStatus(r dmlRun) string {
	for n := len(r.records) - 1; n >= 0; n-- {
		if record := r.records[n]; record.kind == dmlKindStatus && len(record.data) == 8 {
			return fmt.Sprintf("%s=%d", p.names[record.tag],
				binary.LittleEndian.Uint32(record.data))
		}
	}
	return "none"
}

// write sends rdx bytes at rsi to stdout and fails unless all were written.
func (p *dmlProgram) write(name string) {
	e := p.e
	e.MovEaxImm32(linuxSysWrite)
	e.MovEdiImm32(1)
	e.Syscall()
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	ok := e.JzRel32()
	p.failNow(name)
	patchRuntimeJumpForTest(e, ok)
}

func (p *dmlProgram) header(tag, kind uint32) {
	dmlStoreDword(p.e, dmlHeader, tag)
	dmlStoreDword(p.e, dmlHeader+4, kind)
}

func (p *dmlProgram) record(tag, kind uint32, src int32, length uint32, name string) {
	e := p.e
	p.header(tag, kind)
	dmlStoreImm(e, dmlRsp, dmlHeader+8, uint64(length))
	dmlLea(e, dmlRsi, dmlRsp, dmlHeader)
	e.MovEdxImm32(16)
	p.write(name + " header")
	dmlLea(e, dmlRsi, dmlRsp, src)
	e.MovEdxImm32(length)
	p.write(name)
}

func (p *dmlProgram) snapshot(tag uint32, name string) {
	e := p.e
	p.header(tag, dmlKindSnapshot)
	dmlLoad(e, dmlR10, dmlR12, int32(linuxX64MemoryRootDirectIssuedOffset))
	e.Emit(0x49, 0xc1, 0xe2, byte(linuxX64MemoryDirectMetadataSlotShift)) // shl r10, 6
	dmlLea(e, dmlRax, dmlR10, dmlFixedBytes)
	dmlStore(e, dmlRsp, dmlHeader+8, dmlRax)
	dmlLea(e, dmlRsi, dmlRsp, dmlHeader)
	e.MovEdxImm32(16)
	p.write(name + " snapshot header")
	dmlMovRR(e, dmlRsi, dmlR12)
	e.MovEdxImm32(dmlRootBytes)
	p.write(name + " snapshot root")
	dmlLoad(e, dmlRsi, dmlR12, int32(linuxX64MemoryRootDomainArenaOffset))
	e.MovEdxImm32(dmlDomainBytes)
	p.write(name + " snapshot domains")
	dmlLoad(e, dmlRsi, dmlR12, int32(linuxX64MemoryRootAllocatorAuthorityArenaOffset))
	e.Emit(0x48, 0x85, 0xf6)       // test rsi, rsi
	e.Emit(0x49, 0x0f, 0x44, 0xf4) // cmovz rsi, r12
	e.MovEdxImm32(dmlAuthorityBytes)
	p.write(name + " snapshot authorities")
	dmlLoad(e, dmlRsi, dmlR12, int32(linuxX64MemoryRootDirectMetadataOffset))
	dmlMovRR(e, dmlRdx, dmlR10)
	p.write(name + " snapshot direct rows")
}

func newDMLProgram(domains int, budget uint64) *dmlProgram {
	p := &dmlProgram{e: &x64.Emitter{}}
	e := p.e
	emitWorkerTestPrologue(e)
	e.SubRspImm32(dmlFrameBytes)
	emitInitCallForTest(e, &p.relocs)
	p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, "init")
	emitDomainBindRequestOwnerForTest(e, &p.relocs)
	emitWorkerAttachForTest(e, &p.relocs, 5901, 0xe1e1, 0, 1)
	p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, "attach")
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitTestRootAddressToRdi(e, &p.relocs)
	dmlMovRR(e, dmlR12, dmlRdi)
	for j := 0; j < 8; j++ {
		dmlStoreImm(e, dmlRsp, dmlHandleAt(j), 0)
	}
	dmlStoreImm(e, dmlRsp, dmlHandleAt(0), runtimeabi.MemoryProcessRootDomainHandleV2)
	for j := 1; j <= domains; j++ {
		emitDomainOpenImmediateForTest(
			e, &p.relocs, runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryDomainRequestV2, runtimeabi.MemoryDomainOwnerRequestV2,
			uint64(8400+j), budget,
		)
		p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, fmt.Sprintf("open D%d", j))
		dmlStore(e, dmlRsp, dmlHandleAt(j), dmlRdx)
	}
	p.record(0, dmlKindHandles, dmlHandles, 64, "handles")
	return p
}

// alloc allocates one direct block in domain j as allocation i.
func (p *dmlProgram) alloc(i, j int) {
	e := p.e
	dmlMovImm(e, dmlRdi, dmlBlockBytes)
	dmlMovImm(e, dmlRsi, 16)
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(j))
	dmlMovRR(e, dmlRcx, dmlRdx)
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
	p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, fmt.Sprintf("allocate a%d", i))
	dmlCopy(e, dmlAllocAt(i), 0)
	dmlCopy(e, dmlAllocAt(i)+8, 8)
	dmlCopy(e, dmlAllocAt(i)+16, dmlHandleAt(j))
	dmlCopy(e, dmlAllocAt(i)+24, dmlHandleAt(j))
	for len(p.loc) <= i {
		p.loc = append(p.loc, 0)
	}
	p.loc[i] = j
}

func (p *dmlProgram) dropCall(i int, symbol string) {
	e := p.e
	dmlLoad(e, dmlR13, dmlRsp, dmlAllocAt(i))
	dmlLoad(e, dmlR14, dmlRsp, dmlAllocAt(i)+8)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	dmlLoad(e, dmlRdx, dmlRsp, dmlAllocAt(i)+16)
	dmlMovRR(e, dmlRcx, dmlRdx)
	emitRuntimeCallForTest(e, &p.relocs, symbol)
}

func (p *dmlProgram) drop(i int) {
	p.dropCall(i, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, fmt.Sprintf("drop begin a%d", i))
	p.dropCall(i, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	p.expectEax(runtimeabi.MemoryRuntimeV2StatusOK, fmt.Sprintf("drop finish a%d", i))
}

func (p *dmlProgram) closeDomain(j int, want runtimeabi.MemoryRuntimeV2StatusCode) {
	dmlLoad(p.e, dmlRdi, dmlRsp, dmlHandleAt(j))
	emitDomainCloseTailForTest(p.e, &p.relocs)
	p.expectEax(want, fmt.Sprintf("close D%d", j))
}

// slotToRax leaves the slot address of domain j in rax.
func (p *dmlProgram) slotToRax(j int) {
	e := p.e
	dmlLoad(e, dmlRax, dmlRsp, dmlHandleAt(j))
	e.Emit(0x89, 0xc0)             // mov eax, eax
	e.Emit(0x48, 0x83, 0xe8, 0x01) // sub rax, 1
	e.Emit(0x48, 0xc1, 0xe0, linuxX64MemoryDomainSlotShift)
	dmlMem(e, 0x03, dmlRax, dmlR12, int32(linuxX64MemoryRootDomainArenaOffset))
}

func (p *dmlProgram) poke(j int, offset int32, value uint64) {
	p.slotToRax(j)
	dmlMovImm(p.e, dmlRcx, value)
	dmlStore(p.e, dmlRax, int32(linuxX64MemoryDomainHeaderBytes)+offset, dmlRcx)
}

func (p *dmlProgram) peek(j int, offset int32, scratch int) {
	p.slotToRax(j)
	dmlLoad(p.e, dmlRcx, dmlRax, int32(linuxX64MemoryDomainHeaderBytes)+offset)
	dmlStore(p.e, dmlRsp, int32(dmlScratch+8*scratch), dmlRcx)
}

func (p *dmlProgram) pokeScratch(j int, offset int32, scratch int, delta int32) {
	p.slotToRax(j)
	dmlLoad(p.e, dmlRcx, dmlRsp, int32(dmlScratch+8*scratch))
	p.e.Emit(0x48, 0x81, 0xc1) // add rcx, imm32
	emitDomainUint32(p.e, uint32(delta))
	dmlStore(p.e, dmlRax, int32(linuxX64MemoryDomainHeaderBytes)+offset, dmlRcx)
}

func (p *dmlProgram) move(m dmlMove) uint32 {
	e := p.e
	for k, i := range m.entries {
		for q := int32(0); q < 32; q += 8 {
			dmlCopy(e, dmlBatchAt(k)+q, dmlAllocAt(i)+q)
		}
	}
	if m.patch != nil {
		m.patch(p)
	}
	tag := p.namedTag(m.name)
	if m.frozen {
		p.snapshot(tag+1, m.name+" before")
	}
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(m.dest))
	if m.destAdd != 0 {
		dmlMovImm(e, dmlRax, m.destAdd)
		e.Emit(0x48, 0x01, 0xc2) // add rdx, rax
	}
	dmlMovRR(e, dmlRcx, dmlRdx)
	if m.authFrom != 0 {
		dmlLoad(e, dmlRcx, dmlRsp, dmlHandleAt(m.authFrom))
	}
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24) // mov qword [rsp], imm32 (flags)
	emitDomainUint32(e, m.flags)
	switch m.entryPtr {
	case 0:
		dmlLea(e, dmlRdi, dmlRsp, 16+dmlBatch)
	case 1:
		e.Emit(0x31, 0xff) // xor edi, edi
	default:
		dmlLea(e, dmlRdi, dmlRsp, 16+dmlBatch+1)
	}
	count := uint32(len(m.entries))
	if m.countSet {
		count = m.count
	}
	e.MovEsiImm32(count)
	kind := uint32(runtimeabi.MemoryTransferActorMessageV2)
	if m.kindSet {
		kind = m.kind
	}
	e.MovR8dImm32(kind)
	logical := uint32(len(m.entries)) * dmlBlockBytes
	if m.logSet {
		logical = m.logical
	}
	e.MovR9dImm32(logical)
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
	dmlStore(e, dmlRsp, dmlPayload, dmlRax)
	p.record(tag, dmlKindStatus, dmlPayload, 8, m.name+" status")
	if m.frozen {
		p.snapshot(tag+2, m.name+" after")
	}
	dmlLoad(e, dmlRax, dmlRsp, dmlPayload)
	p.expectEax(m.want, m.name)
	if m.want == runtimeabi.MemoryRuntimeV2StatusOK && count != 0 {
		for _, i := range m.entries {
			dmlCopy(e, dmlAllocAt(i)+16, dmlHandleAt(m.dest))
			dmlCopy(e, dmlAllocAt(i)+24, dmlHandleAt(m.dest))
			p.loc[i] = m.dest
		}
	}
	p.expects = append(p.expects, dmlExpect{tag: tag, name: m.name, want: m.want, frozen: m.frozen})
	return tag
}

func (p *dmlProgram) ok(name string, dest int, entries ...int) {
	p.move(dmlMove{name: name, entries: entries, dest: dest, want: runtimeabi.MemoryRuntimeV2StatusOK})
}

// finish drops every allocation, closes domains 1..domains, detaches, shuts
// down and returns the linked main object.
func (p *dmlProgram) finish(domains int) *tobj.Object {
	e := p.e
	for i := range p.loc {
		p.drop(i)
	}
	for j := 1; j <= domains; j++ {
		p.closeDomain(j, runtimeabi.MemoryRuntimeV2StatusOK)
	}
	first := p.label("detach")
	p.label("shutdown")
	emitDirectDetachAndShutdownForTest(e, &p.relocs, first, &p.fails)
	e.XorEaxEax()
	done := e.JmpRel32()
	failAt := len(e.Buf)
	for _, jump := range p.fails {
		patchMemoryRuntimeJump(e, jump, failAt)
	}
	dmlStore(e, dmlRsp, dmlPayload, dmlRax)
	p.header(0, dmlKindFail)
	dmlStoreImm(e, dmlRsp, dmlHeader+8, 8)
	dmlLea(e, dmlRsi, dmlRsp, dmlHeader)
	e.MovEdxImm32(24)
	e.MovEaxImm32(linuxSysWrite)
	e.MovEdiImm32(1)
	e.Syscall()
	e.MovEaxImm32(1)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
	e.AddRspImm32(dmlFrameBytes)
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, p.relocs)
}

type dmlRecord struct {
	tag  uint32
	kind uint32
	data []byte
}

type dmlRun struct {
	records []dmlRecord
	stderr  []byte
	exit    int
}

func runDMLBinary(t *testing.T, main *tobj.Object, name string, timeout time.Duration) dmlRun {
	t.Helper()
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t, addLifecycleRootProbeForTest(candidate), main, name,
	)
	var stdout, stderr bytes.Buffer
	command := exec.Command(path)
	command.Stdout, command.Stderr = &stdout, &stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var runErr error
	select {
	case runErr = <-done:
	case <-timer.C:
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		<-done
		t.Fatalf("%s exceeded its native timeout", name)
	}
	run := dmlRun{stderr: stderr.Bytes()}
	if exitErr, ok := runErr.(*exec.ExitError); ok {
		run.exit = exitErr.ExitCode()
	} else if runErr != nil {
		t.Fatalf("%s: %v", name, runErr)
	}
	data := stdout.Bytes()
	for len(data) >= 16 {
		length := binary.LittleEndian.Uint64(data[8:])
		if uint64(len(data)-16) < length {
			t.Fatalf("%s: truncated record", name)
		}
		run.records = append(run.records, dmlRecord{
			tag:  binary.LittleEndian.Uint32(data),
			kind: binary.LittleEndian.Uint32(data[4:]),
			data: data[16 : 16+length],
		})
		data = data[16+length:]
	}
	if len(data) != 0 {
		t.Fatalf("%s: %d trailing stdout bytes", name, len(data))
	}
	return run
}

func (r dmlRun) find(tag, kind uint32) []byte {
	for _, record := range r.records {
		if record.tag == tag && record.kind == kind {
			return record.data
		}
	}
	return nil
}

func (p *dmlProgram) failureLabel(r dmlRun) string {
	data := r.find(0, dmlKindFail)
	if data == nil {
		return fmt.Sprintf("exit %d without a failure record; stderr=%q", r.exit, r.stderr)
	}
	code := binary.LittleEndian.Uint64(data)
	if code >= dmlLabelBase && int(code-dmlLabelBase) < len(p.labels) {
		return p.labels[code-dmlLabelBase]
	}
	return fmt.Sprintf("code %d", code)
}

func (r dmlRun) handleKeys(t *testing.T) []uint32 {
	t.Helper()
	data := r.find(0, dmlKindHandles)
	if len(data) != 64 {
		t.Fatalf("handles record = %d bytes", len(data))
	}
	keys := make([]uint32, 8)
	for j := range keys {
		keys[j] = uint32(binary.LittleEndian.Uint64(data[8*j:]))
	}
	return keys
}

func dmlSlotWord(snapshot []byte, key uint32, offset int) uint64 {
	at := dmlRootBytes + 4096 + int(key-1)*128 + offset
	return binary.LittleEndian.Uint64(snapshot[at:])
}

func dmlRegion(offset int) string {
	switch {
	case offset < dmlRootBytes:
		return fmt.Sprintf("root+%d", offset)
	case offset < dmlRootBytes+4096:
		return fmt.Sprintf("domain-header+%d", offset-dmlRootBytes)
	case offset < dmlRootBytes+dmlDomainBytes:
		slot := offset - dmlRootBytes - 4096
		return fmt.Sprintf("slot%d+%d", slot/128, slot%128)
	case offset < dmlFixedBytes:
		return fmt.Sprintf("authority+%d", offset-dmlRootBytes-dmlDomainBytes)
	default:
		return fmt.Sprintf("direct+%d", offset-dmlFixedBytes)
	}
}

func dmlDiff(before, after []byte) string {
	if len(before) != len(after) {
		return fmt.Sprintf("length %d -> %d", len(before), len(after))
	}
	var out []string
	for at := 0; at+8 <= len(before); at += 8 {
		b := binary.LittleEndian.Uint64(before[at:])
		a := binary.LittleEndian.Uint64(after[at:])
		if a != b && len(out) < 8 {
			out = append(out, fmt.Sprintf("%s: %#x -> %#x", dmlRegion(at), b, a))
		}
	}
	return fmt.Sprint(out)
}

// check verifies the run succeeded, every move status and every frozen pair.
func (p *dmlProgram) check(t *testing.T, r dmlRun) {
	t.Helper()
	if r.exit != 0 {
		t.Fatalf("native program failed at %q (exit %d, stderr %q, last status %s)",
			p.failureLabel(r), r.exit, r.stderr, p.lastStatus(r))
	}
	for _, expect := range p.expects {
		status := r.find(expect.tag, dmlKindStatus)
		if len(status) != 8 {
			t.Fatalf("%s: missing status record", expect.name)
		}
		got := runtimeabi.MemoryRuntimeV2StatusCode(binary.LittleEndian.Uint32(status))
		if got != expect.want {
			t.Fatalf("%s: status = %d, want %d", expect.name, got, expect.want)
		}
		if !expect.frozen {
			continue
		}
		before := r.find(expect.tag+1, dmlKindSnapshot)
		after := r.find(expect.tag+2, dmlKindSnapshot)
		if before == nil || after == nil {
			t.Fatalf("%s: missing snapshot", expect.name)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("%s: mutated state: %s", expect.name, dmlDiff(before, after))
		}
	}
}

const (
	dmlPins      = int32(linuxX64MemoryDomainOperationPinsOffset)
	dmlBudget    = int32(linuxX64MemoryDomainBudgetOffset)
	dmlLive      = int32(linuxX64MemoryDomainLiveBytesOffset)
	dmlRequested = int32(linuxX64MemoryDomainRequestedBytesOffset)
	dmlUsable    = int32(linuxX64MemoryDomainUsableBytesOffset)
	dmlLockBit   = uint64(1) << 63
)

func dmlBusy(name string, entries []int, dest int) dmlMove {
	return dmlMove{
		name: name, entries: entries, dest: dest, frozen: true,
		want: runtimeabi.MemoryRuntimeV2StatusBusy,
	}
}

func TestLinuxX64DomainMoveLockContentionIsBusyAndMutationFree(t *testing.T) {
	p := newDMLProgram(3, runtimeabi.MemoryDomainBudgetRequestV2)
	p.alloc(0, 1)
	p.alloc(1, 2)
	p.alloc(2, 3)
	busyTags := map[string]uint32{}
	type row struct {
		name    string
		domain  int
		word    uint64
		entries []int
		dest    int
	}
	rows := []row{
		{"source-pin", 1, 1, []int{0}, 2},
		{"destination-pin", 2, 1, []int{0}, 2},
		{"source-lock", 1, dmlLockBit, []int{0}, 2},
		{"destination-lock", 2, dmlLockBit, []int{0}, 2},
		{"mixed-second-source-pin", 3, 1, []int{0, 2}, 2},
		{"mixed-second-source-lock", 3, dmlLockBit, []int{0, 2}, 2},
	}
	for _, r := range rows {
		p.poke(r.domain, dmlPins, r.word)
		busyTags[r.name] = p.move(dmlBusy(r.name, r.entries, r.dest))
		p.poke(r.domain, dmlPins, 0)
		p.ok(r.name+" retry", r.dest, r.entries...)
		p.ok(r.name+" home a0", 1, 0)
		if len(r.entries) == 2 {
			p.ok(r.name+" home a2", 3, 2)
		}
	}
	final := p.tag()
	p.snapshot(final, "final")
	run := runDMLBinary(t, p.finish(3), "domain-move-lock-contention", time.Minute)
	p.check(t, run)
	keys := run.handleKeys(t)
	for _, r := range rows {
		before := run.find(busyTags[r.name]+1, dmlKindSnapshot)
		if got := dmlSlotWord(before, keys[r.domain], int(dmlPins)); got != r.word {
			t.Fatalf("%s: held pins word = %#x, want %#x", r.name, got, r.word)
		}
	}
	snapshot := run.find(final, dmlKindSnapshot)
	for j := 1; j <= 3; j++ {
		if got := dmlSlotWord(snapshot, keys[j], int(dmlPins)); got != 0 {
			t.Fatalf("final D%d pins word = %#x", j, got)
		}
	}
}

func TestLinuxX64DomainMoveLocksAscendingAndReleasesReverse(t *testing.T) {
	p := newDMLProgram(3, runtimeabi.MemoryDomainBudgetRequestV2)
	p.alloc(0, 1)
	p.alloc(1, 2)
	words := []uint64{dmlLockBit, 1}
	tags := make([]uint32, len(words))
	for n, word := range words {
		p.poke(3, dmlPins, word)
		tags[n] = p.move(dmlBusy(fmt.Sprintf("held-highest-%#x", word), []int{0, 1}, 3))
		p.poke(3, dmlPins, 0)
	}
	p.ok("unheld", 3, 0, 1)
	p.ok("home a0", 1, 0)
	p.ok("home a1", 2, 1)
	final := p.tag()
	p.snapshot(final, "final")
	run := runDMLBinary(t, p.finish(3), "domain-move-lock-order", time.Minute)
	p.check(t, run)
	keys := run.handleKeys(t)
	if !(keys[1] < keys[2] && keys[2] < keys[3]) {
		t.Fatalf("domain ordinals are not ascending: %v", keys[1:4])
	}
	for n, word := range words {
		after := run.find(tags[n]+2, dmlKindSnapshot)
		low1 := dmlSlotWord(after, keys[1], int(dmlPins))
		low2 := dmlSlotWord(after, keys[2], int(dmlPins))
		high := dmlSlotWord(after, keys[3], int(dmlPins))
		if low1 != 0 || low2 != 0 || high != word {
			t.Fatalf("held %#x: pins after BUSY = %#x %#x %#x", word, low1, low2, high)
		}
	}
	snapshot := run.find(final, dmlKindSnapshot)
	for j := 1; j <= 3; j++ {
		if got := dmlSlotWord(snapshot, keys[j], int(dmlPins)); got != 0 {
			t.Fatalf("final D%d pins word = %#x", j, got)
		}
	}
}

func TestLinuxX64DomainMoveFaultSweepIsMutationFree(t *testing.T) {
	const (
		inv  = runtimeabi.MemoryRuntimeV2StatusInvalidArgument
		res  = runtimeabi.MemoryRuntimeV2StatusResourceExhausted
		size = runtimeabi.MemoryRuntimeV2StatusSizeOverflow
		bud  = runtimeabi.MemoryRuntimeV2StatusBudgetExceeded
		stl  = runtimeabi.MemoryRuntimeV2StatusStaleHandle
		cls  = runtimeabi.MemoryRuntimeV2StatusDomainClosed
		busy = runtimeabi.MemoryRuntimeV2StatusBusy
		okay = runtimeabi.MemoryRuntimeV2StatusOK
	)
	p := newDMLProgram(4, runtimeabi.MemoryDomainBudgetRequestV2)
	p.alloc(0, 1)
	p.alloc(1, 1)
	p.alloc(2, 2)
	recover := func(name string) {
		p.ok(name+" recovery", 2, 0)
		p.ok(name+" home", 1, 0)
	}
	faultThen := func(m dmlMove, restore func()) {
		m.frozen = true
		if m.entries == nil {
			m.entries = []int{0}
		}
		if m.dest == 0 {
			m.dest = 2
		}
		p.move(m)
		if restore != nil {
			restore()
		}
		recover(m.name)
	}
	fault := func(m dmlMove) { faultThen(m, nil) }
	fault(dmlMove{name: "kind", kindSet: true, kind: 0, want: inv})
	fault(dmlMove{name: "kind-high", kindSet: true, kind: 4, want: inv})
	fault(dmlMove{name: "count-257", countSet: true, count: 257, want: res})
	fault(dmlMove{name: "null-entries", entryPtr: 1, want: inv})
	fault(dmlMove{name: "misaligned-entries", entryPtr: 2, want: inv})
	fault(dmlMove{name: "flags", flags: 1, want: inv})
	fault(dmlMove{name: "duplicate", entries: []int{0, 0}, want: inv})
	fault(dmlMove{name: "duplicate-mixed", entries: []int{0, 2, 0}, dest: 3, want: inv})
	fault(dmlMove{
		name: "source-authority", want: stl,
		patch: func(p *dmlProgram) { dmlCopy(p.e, dmlBatchAt(0)+24, dmlHandleAt(3)) },
	})
	fault(dmlMove{name: "destination-authority", authFrom: 3, want: stl})
	fault(dmlMove{name: "destination-generation", destAdd: 1 << 32, want: stl})
	for _, counter := range []struct {
		name   string
		offset int32
		value  uint64
		want   runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"requested-overflow", dmlRequested, ^uint64(0), size},
		{"usable-overflow", dmlUsable, ^uint64(0), size},
		{"live-overflow", dmlLive, ^uint64(0) - 1, bud},
	} {
		p.peek(2, counter.offset, 0)
		p.poke(2, counter.offset, counter.value)
		offset := counter.offset
		faultThen(dmlMove{name: counter.name, want: counter.want}, func() {
			p.pokeScratch(2, offset, 0, 0)
		})
	}
	// Budget short by one: measure the debit on a fresh destination.
	p.ok("measure", 4, 0)
	p.peek(4, dmlLive, 1)
	p.ok("measure home", 1, 0)
	p.pokeScratch(4, dmlBudget, 1, -1)
	p.move(dmlMove{name: "budget-short-by-one", entries: []int{0}, dest: 4, want: bud, frozen: true})
	p.pokeScratch(4, dmlBudget, 1, 0)
	p.ok("budget-exact", 4, 0)
	p.ok("budget-exact home", 1, 0)
	p.poke(4, dmlBudget, runtimeabi.MemoryDomainBudgetRequestV2)
	p.poke(2, dmlPins, 1)
	faultThen(dmlMove{name: "contention", want: busy}, func() { p.poke(2, dmlPins, 0) })
	p.closeDomain(3, okay)
	fault(dmlMove{name: "closed-destination", dest: 3, want: cls})
	p.move(dmlMove{
		name: "zero-count-nonnull", entries: []int{0}, dest: 2, countSet: true, count: 0,
		logSet: true, logical: 0, want: okay, frozen: true,
	})
	p.move(dmlMove{
		name: "logical-mismatch", entries: []int{0}, dest: 2, logSet: true, logical: 1,
		want: okay,
	})
	p.ok("logical-mismatch home", 1, 0)
	final := p.tag()
	p.snapshot(final, "final")
	// D3 is closed already; finish closes D1, D2 and D4.
	main := p.finishSkipping(4, 3)
	run := runDMLBinary(t, main, "domain-move-fault-sweep", time.Minute)
	p.check(t, run)
	keys := run.handleKeys(t)
	snapshot := run.find(final, dmlKindSnapshot)
	for j := 1; j <= 4; j++ {
		if got := dmlSlotWord(snapshot, keys[j], int(dmlPins)); got != 0 {
			t.Fatalf("final D%d pins word = %#x", j, got)
		}
	}
	t.Run("fatal", testDomainMoveFatalFaults)
}

// finishSkipping is finish for a program that already closed domain skip.
func (p *dmlProgram) finishSkipping(domains, skip int) *tobj.Object {
	e := p.e
	for i := range p.loc {
		p.drop(i)
	}
	for j := 1; j <= domains; j++ {
		if j != skip {
			p.closeDomain(j, runtimeabi.MemoryRuntimeV2StatusOK)
		}
	}
	p.closeOnlyTail(e)
	return memoryRuntimeMainObjectForTest(e.Buf, p.relocs)
}

func (p *dmlProgram) closeOnlyTail(e *x64.Emitter) {
	first := p.label("detach")
	p.label("shutdown")
	emitDirectDetachAndShutdownForTest(e, &p.relocs, first, &p.fails)
	e.XorEaxEax()
	done := e.JmpRel32()
	failAt := len(e.Buf)
	for _, jump := range p.fails {
		patchMemoryRuntimeJump(e, jump, failAt)
	}
	dmlStore(e, dmlRsp, dmlPayload, dmlRax)
	p.header(0, dmlKindFail)
	dmlStoreImm(e, dmlRsp, dmlHeader+8, 8)
	dmlLea(e, dmlRsi, dmlRsp, dmlHeader)
	e.MovEdxImm32(24)
	e.MovEaxImm32(linuxSysWrite)
	e.MovEdiImm32(1)
	e.Syscall()
	e.MovEaxImm32(1)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
	e.AddRspImm32(dmlFrameBytes)
	emitWorkerTestRestoreAndReturn(e)
}

// testDomainMoveFatalFaults covers the fault phases whose contract is a
// fatal exit: the before snapshot proves the preconditions, the fatal exit
// and message prove the call never returned a status.
func testDomainMoveFatalFaults(t *testing.T) {
	for _, row := range []struct {
		name string
		code string
		prep func(p *dmlProgram)
	}{
		{"stale-token", "MEMRT2006", func(p *dmlProgram) {
			p.alloc(1, 1)
			for q := int32(0); q < 32; q += 8 {
				dmlCopy(p.e, dmlAllocAt(2)+q, dmlAllocAt(0)+q)
			}
			p.drop(0)
			for q := int32(0); q < 32; q += 8 {
				dmlCopy(p.e, dmlAllocAt(0)+q, dmlAllocAt(2)+q)
			}
		}},
		{"changed-source-pair", "MEMRT2007", func(p *dmlProgram) {
			dmlCopy(p.e, dmlAllocAt(0)+16, dmlHandleAt(3))
			dmlCopy(p.e, dmlAllocAt(0)+24, dmlHandleAt(3))
		}},
		{"closed-source", "MEMRT2007", func(p *dmlProgram) {
			p.closeDomain(3, runtimeabi.MemoryRuntimeV2StatusOK)
			dmlCopy(p.e, dmlAllocAt(0)+16, dmlHandleAt(3))
			dmlCopy(p.e, dmlAllocAt(0)+24, dmlHandleAt(3))
		}},
	} {
		row := row
		t.Run(row.name, func(t *testing.T) {
			p := newDMLProgram(3, runtimeabi.MemoryDomainBudgetRequestV2)
			p.alloc(0, 1)
			row.prep(p)
			tag := p.move(dmlMove{
				name: row.name, entries: []int{0}, dest: 2, frozen: true,
				want: runtimeabi.MemoryRuntimeV2StatusOK,
			})
			p.failNow(row.name + " returned")
			run := runDMLBinary(t, p.finish(0), "domain-move-fatal-"+row.name, time.Minute)
			want, _ := runtimeabi.MemoryRuntimeV2FatalMessage(row.code)
			if run.exit != int(runtimeabi.MemoryRuntimeV2FatalExitCode) ||
				string(run.stderr) != want {
				t.Fatalf("exit %d stderr %q, want %d %q (label %q)", run.exit, run.stderr,
					runtimeabi.MemoryRuntimeV2FatalExitCode, want, p.failureLabel(run))
			}
			if run.find(tag+1, dmlKindSnapshot) == nil || run.find(tag, dmlKindStatus) != nil {
				t.Fatalf("fatal row did not stop inside the call")
			}
		})
	}
}

func TestLinuxX64DomainMoveAdmissionRespectsTransferLock(t *testing.T) {
	busy := runtimeabi.MemoryRuntimeV2StatusBusy
	okay := runtimeabi.MemoryRuntimeV2StatusOK
	p := newDMLProgram(3, runtimeabi.MemoryDomainBudgetRequestV2)
	p.alloc(0, 1)
	e := p.e
	type step struct {
		name string
		tag  uint32
	}
	var steps []step
	observe := func(name string, want runtimeabi.MemoryRuntimeV2StatusCode, call func()) {
		tag := p.namedTag(name)
		p.snapshot(tag+1, name+" before")
		call()
		dmlStore(e, dmlRsp, dmlPayload, dmlRax)
		p.record(tag, dmlKindStatus, dmlPayload, 8, name+" status")
		p.snapshot(tag+2, name+" after")
		dmlLoad(e, dmlRax, dmlRsp, dmlPayload)
		p.expectEax(want, name)
		steps = append(steps, step{name, tag})
	}
	// A child open reaches the parent pin only for a typed TASK parent, so
	// D1 is presented as one, as the nested-open tests do.
	dmlLoad(e, dmlR13, dmlRsp, dmlHandleAt(1))
	emitDomainForgeNestedParentForTest(e, &p.relocs, 13, 8401, 8450)
	p.poke(1, dmlPins, dmlLockBit)
	observe("drop-begin", busy, func() {
		p.dropCall(0, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	})
	observe("child-open", busy, func() {
		dmlLoad(e, dmlR13, dmlRsp, dmlHandleAt(1))
		emitDomainOpenRegisterForTest(
			e, &p.relocs, 13, runtimeabi.MemoryDomainRequestV2,
			runtimeabi.MemoryDomainOwnerRequestV2, 8450, runtimeabi.MemoryDomainBudgetRequestV2,
		)
	})
	p.poke(1, dmlPins, 0)
	p.poke(3, dmlPins, dmlLockBit)
	observe("close", busy, func() {
		dmlLoad(e, dmlRdi, dmlRsp, dmlHandleAt(3))
		emitDomainCloseTailForTest(e, &p.relocs)
	})
	p.poke(3, dmlPins, 0)
	// Allocate is probed last: its status is logged, not asserted.
	p.poke(1, dmlPins, dmlLockBit)
	allocTag := p.namedTag("allocate")
	dmlMovImm(e, dmlRdi, dmlBlockBytes)
	dmlMovImm(e, dmlRsi, 16)
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(1))
	dmlMovRR(e, dmlRcx, dmlRdx)
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
	dmlStore(e, dmlRsp, dmlPayload, dmlRax)
	p.record(allocTag, dmlKindStatus, dmlPayload, 8, "allocate status")
	p.poke(1, dmlPins, 0)
	dmlLoad(e, dmlRax, dmlRsp, dmlPayload)
	e.Emit(0x3d) // cmp eax, OK
	emitDomainUint32(e, uint32(okay))
	skipAt := e.JnzRel32()
	dmlCopy(e, dmlAllocAt(1), 0)
	dmlCopy(e, dmlAllocAt(1)+8, 8)
	dmlCopy(e, dmlAllocAt(1)+16, dmlHandleAt(1))
	p.drop(1)
	patchRuntimeJumpForTest(e, skipAt)
	// Admission resumes once the word is clear.
	dmlLoad(e, dmlR13, dmlRsp, dmlHandleAt(1))
	emitDomainForgeNestedParentForTest(e, &p.relocs, 13, 8401, 8451)
	dmlLoad(e, dmlR13, dmlRsp, dmlHandleAt(1))
	emitDomainOpenRegisterForTest(
		e, &p.relocs, 13, runtimeabi.MemoryDomainRequestV2,
		runtimeabi.MemoryDomainOwnerRequestV2, 8451, runtimeabi.MemoryDomainBudgetRequestV2,
	)
	p.expectEax(okay, "child-open retry")
	dmlStore(e, dmlRsp, dmlHandleAt(7), dmlRdx)
	p.closeDomain(7, okay)
	dmlLoad(e, dmlR13, dmlRsp, dmlHandleAt(1))
	emitDomainRestoreNestedParentForTest(e, &p.relocs, 13)
	p.ok("move after admission", 2, 0)
	p.ok("move home", 1, 0)
	final := p.tag()
	p.snapshot(final, "final")
	run := runDMLBinary(t, p.finishLoc(3, []int{0}), "domain-move-admission", time.Minute)
	p.check(t, run)
	keys := run.handleKeys(t)
	for _, s := range steps {
		status := run.find(s.tag, dmlKindStatus)
		if got := binary.LittleEndian.Uint32(status); got != uint32(busy) {
			t.Fatalf("%s: status %d, want BUSY", s.name, got)
		}
		before := run.find(s.tag+1, dmlKindSnapshot)
		after := run.find(s.tag+2, dmlKindSnapshot)
		if s.name == "close" {
			// Close publishes CLOSING before it waits for the word to clear.
			at := dmlRootBytes + 4096 + int(keys[3]-1)*128
			copy(after[at:at+4], before[at:at+4])
			t.Logf("close under the transfer lock published CLOSING before BUSY")
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("%s: mutated state: %s", s.name, dmlDiff(before, after))
		}
	}
	allocStatus := binary.LittleEndian.Uint32(run.find(allocTag, dmlKindStatus))
	t.Logf("allocate while bit 63 is set returned status %d", allocStatus)
	snapshot := run.find(final, dmlKindSnapshot)
	for j := 1; j <= 3; j++ {
		if got := dmlSlotWord(snapshot, keys[j], int(dmlPins)); got != 0 {
			t.Fatalf("final D%d pins word = %#x", j, got)
		}
	}
}

// finishLoc drops only the listed allocations, then closes every domain.
func (p *dmlProgram) finishLoc(domains int, allocs []int) *tobj.Object {
	for _, i := range allocs {
		p.drop(i)
	}
	for j := 1; j <= domains; j++ {
		p.closeDomain(j, runtimeabi.MemoryRuntimeV2StatusOK)
	}
	p.closeOnlyTail(p.e)
	return memoryRuntimeMainObjectForTest(p.e.Buf, p.relocs)
}

// The two-thread test shares one page: counters at 16..63, a bad status at
// 64, the two moving entries at 128 and 160 and the A and B handles at 192.
const (
	dmlSharedT1OK   = 16
	dmlSharedT1Busy = 24
	dmlSharedT2OK   = 32
	dmlSharedT2Busy = 40
	dmlSharedT3OK   = 48
	dmlSharedT3Busy = 56
	dmlSharedBad    = 64
	dmlSharedA      = 192
	dmlSharedB      = 200
)

func (p *dmlProgram) emitMoveThread(entry, okAt, busyAt int32) int {
	e := p.e
	start := len(e.Buf)
	e.SubRspImm32(64)
	e.Emit(0x41, 0xbd) // mov r13d, imm32
	emitDomainUint32(e, dmlThreadRounds)
	loop := len(e.Buf)
	dmlLoad(e, dmlRax, dmlR15, entry+16)
	dmlLoad(e, dmlRdx, dmlR15, dmlSharedA)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	keep := e.JnzRel32()
	dmlLoad(e, dmlRdx, dmlR15, dmlSharedB)
	patchRuntimeJumpForTest(e, keep)
	dmlMovRR(e, dmlR14, dmlRdx)
	dmlMovRR(e, dmlRcx, dmlRdx)
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0) // flags = 0
	dmlLea(e, dmlRdi, dmlR15, entry)
	e.MovEsiImm32(1)
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferActorMessageV2))
	e.MovR9dImm32(dmlBlockBytes)
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
	e.Emit(0x3d)
	emitDomainUint32(e, uint32(runtimeabi.MemoryRuntimeV2StatusOK))
	notOK := e.JnzRel32()
	dmlStore(e, dmlR15, entry+16, dmlR14)
	dmlStore(e, dmlR15, entry+24, dmlR14)
	dmlInc(e, dmlR15, okAt)
	next := e.JmpRel32()
	patchRuntimeJumpForTest(e, notOK)
	e.Emit(0x3d)
	emitDomainUint32(e, uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	bad := e.JnzRel32()
	dmlInc(e, dmlR15, busyAt)
	next2 := e.JmpRel32()
	patchRuntimeJumpForTest(e, bad)
	dmlStore(e, dmlR15, dmlSharedBad, dmlRax)
	emitWorkerChildExitForTest(e, dmlChildBadExit)
	patchRuntimeJumpForTest(e, next)
	patchRuntimeJumpForTest(e, next2)
	e.Emit(0x41, 0xff, 0xcd) // dec r13d
	again := e.JnzRel32()
	patchMemoryRuntimeJump(e, again, loop)
	emitWorkerChildExitForTest(e, 0)
	return start
}

func TestLinuxX64DomainMoveTwoThreadContentionConserves(t *testing.T) {
	okay := runtimeabi.MemoryRuntimeV2StatusOK
	busy := runtimeabi.MemoryRuntimeV2StatusBusy
	p := newDMLProgram(2, runtimeabi.MemoryDomainBudgetRequestV2)
	e := p.e
	p.alloc(0, 1)
	p.alloc(1, 2)
	emitLifecycleMmapForTest(e, 4096)
	emitLifecycleMmapCheckForTest(e, p.label("mmap shared"), &p.fails)
	dmlStore(e, dmlRsp, dmlShared, dmlRax)
	dmlMovRR(e, dmlR15, dmlRax)
	for q := int32(0); q < 32; q += 8 {
		dmlLoad(e, dmlRax, dmlRsp, dmlAllocAt(0)+q)
		dmlStore(e, dmlR15, dmlChildEntryBase+q, dmlRax)
		dmlLoad(e, dmlRax, dmlRsp, dmlAllocAt(1)+q)
		dmlStore(e, dmlR15, dmlChildEntryBase+32+q, dmlRax)
	}
	dmlLoad(e, dmlRax, dmlRsp, dmlHandleAt(1))
	dmlStore(e, dmlR15, dmlSharedA, dmlRax)
	dmlLoad(e, dmlRax, dmlRsp, dmlHandleAt(2))
	dmlStore(e, dmlR15, dmlSharedB, dmlRax)
	before := p.tag()
	p.snapshot(before, "before threads")
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, p.label("mmap stack 1"), &p.fails)
	dmlMovRR(e, dmlR13, dmlRax)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, p.label("mmap stack 2"), &p.fails)
	dmlMovRR(e, dmlR14, dmlRax)
	dmlLoad(e, dmlR15, dmlRsp, dmlShared)
	child1 := emitLifecycleCloneForTest(e, 13, p.label("clone 1"), &p.fails)
	child2 := emitLifecycleCloneForTest(e, 14, p.label("clone 2"), &p.fails)
	// T3: allocate and drop in A, retrying a drop that reports BUSY.
	dmlStoreImm(e, dmlRsp, dmlScratch, dmlThreadRounds)
	loop := len(e.Buf)
	dmlMovImm(e, dmlRdi, dmlBlockBytes)
	dmlMovImm(e, dmlRsi, 16)
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(1))
	dmlMovRR(e, dmlRcx, dmlRdx)
	e.Emit(0x49, 0x89, 0xe0) // mov r8, rsp
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
	p.expectEax(okay, "T3 allocate")
	dmlLoad(e, dmlR13, dmlRsp, 0)
	dmlLoad(e, dmlR14, dmlRsp, 8)
	retry := len(e.Buf)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi, r14
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(1))
	dmlMovRR(e, dmlRcx, dmlRdx)
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	e.Emit(0x3d)
	emitDomainUint32(e, uint32(busy))
	begun := e.JnzRel32()
	dmlInc(e, dmlR15, dmlSharedT3Busy)
	e.Emit(0xf3, 0x90) // pause
	patchMemoryRuntimeJump(e, e.JmpRel32(), retry)
	patchRuntimeJumpForTest(e, begun)
	p.expectEax(okay, "T3 drop begin")
	e.Emit(0x4c, 0x89, 0xef)
	e.Emit(0x4c, 0x89, 0xf6)
	dmlLoad(e, dmlRdx, dmlRsp, dmlHandleAt(1))
	dmlMovRR(e, dmlRcx, dmlRdx)
	emitRuntimeCallForTest(e, &p.relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	p.expectEax(okay, "T3 drop finish")
	dmlInc(e, dmlR15, dmlSharedT3OK)
	e.Emit(0x48, 0xff, 0x8c, 0x24) // dec qword [rsp+disp32]
	emitDomainUint32(e, dmlScratch)
	patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
	emitRemoteWaitChildForTest(e, p.label("wait 1"), &p.fails)
	emitRemoteWaitChildForTest(e, p.label("wait 2"), &p.fails)
	dmlLoad(e, dmlR15, dmlRsp, dmlShared)
	for q := int32(0); q < dmlSharedBytes; q += 8 {
		dmlLoad(e, dmlRax, dmlR15, q)
		dmlStore(e, dmlRsp, dmlBatch+q, dmlRax)
	}
	p.record(0, dmlKindShared, dmlBatch, dmlSharedBytes, "shared")
	after := p.tag()
	p.snapshot(after, "after threads")
	// The moving entries now name their current domains.
	for q := int32(0); q < 32; q += 8 {
		dmlLoad(e, dmlRax, dmlR15, dmlChildEntryBase+q)
		dmlStore(e, dmlRsp, dmlAllocAt(0)+q, dmlRax)
		dmlLoad(e, dmlRax, dmlR15, dmlChildEntryBase+32+q)
		dmlStore(e, dmlRsp, dmlAllocAt(1)+q, dmlRax)
	}
	main := p.finish(2)
	thread1 := p.emitMoveThread(dmlChildEntryBase, dmlSharedT1OK, dmlSharedT1Busy)
	patchMemoryRuntimeJump(e, child1, thread1)
	thread2 := p.emitMoveThread(dmlChildEntryBase+32, dmlSharedT2OK, dmlSharedT2Busy)
	patchMemoryRuntimeJump(e, child2, thread2)
	main = memoryRuntimeMainObjectForTest(e.Buf, p.relocs)
	run := runDMLBinary(t, main, "domain-move-two-thread", 2*time.Minute)
	if run.exit == dmlChildBadExit || run.exit != 0 {
		shared := run.find(0, dmlKindShared)
		t.Fatalf("two-thread run failed at %q (exit %d, shared %x)",
			p.failureLabel(run), run.exit, shared)
	}
	p.check(t, run)
	keys := run.handleKeys(t)
	shared := run.find(0, dmlKindShared)
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(shared[at:]) }
	t1ok, t1busy := word(dmlSharedT1OK), word(dmlSharedT1Busy)
	t2ok, t2busy := word(dmlSharedT2OK), word(dmlSharedT2Busy)
	t3ok, t3busy := word(dmlSharedT3OK), word(dmlSharedT3Busy)
	t.Logf("T1 OK=%d BUSY=%d, T2 OK=%d BUSY=%d, T3 drops=%d drop BUSY=%d",
		t1ok, t1busy, t2ok, t2busy, t3ok, t3busy)
	if t1ok+t1busy != dmlThreadRounds || t2ok+t2busy != dmlThreadRounds ||
		t3ok != dmlThreadRounds {
		t.Fatalf("round counts do not add up")
	}
	b := run.find(before, dmlKindSnapshot)
	a := run.find(after, dmlKindSnapshot)
	for _, offset := range []int32{
		int32(linuxX64MemoryDomainLiveBlocksOffset), dmlLive, dmlRequested, dmlUsable,
	} {
		sumB := dmlSlotWord(b, keys[1], int(offset)) + dmlSlotWord(b, keys[2], int(offset))
		sumA := dmlSlotWord(a, keys[1], int(offset)) + dmlSlotWord(a, keys[2], int(offset))
		if sumA != sumB {
			t.Fatalf("counter at %d not conserved: %d -> %d", offset, sumB, sumA)
		}
	}
	for j := 1; j <= 2; j++ {
		if got := dmlSlotWord(a, keys[j], int(dmlPins)); got != 0 {
			t.Fatalf("D%d pins word after threads = %#x", j, got)
		}
	}
}
