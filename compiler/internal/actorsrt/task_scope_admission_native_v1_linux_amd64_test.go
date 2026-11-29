//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// The native fixture maps only the slots one owner and one scope row use:
// the registry head, owner row 1 and scope row 33 (owner 1, local 1) at a
// 4096-aligned mapping base, plus the 264-byte owner authority block. Each
// case copies its cell into those slots, calls one entry and copies the slots
// back, so a write anywhere else in the mapped pages is visible at the end.
const (
	tsadBaseV1      = uint64(0x10000000)
	tsadBlockV1     = uint64(0x11000040)
	tsadBlockPageV1 = tsadBlockV1 &^ 4095
	tsadOwnerV1     = 1
	tsadLocalV1     = 1
	tsadOrdinalV1   = tsadOwnerV1*TaskScopeRowsPerOwnerV1 + tsadLocalV1
	tsadOwnerGenV1  = uint64(0x77)

	tsadRegBytesV1  = 512
	tsadCellOwnerV1 = tsadRegBytesV1
	tsadCellRowV1   = tsadCellOwnerV1 + execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1
	tsadCellBlockV1 = tsadCellRowV1 + execkernel.TaskScopeAdmissionNativeScopeRowBytesV1
	tsadCellV1      = 1408

	tsadOwnerAddrV1 = tsadBaseV1 + execkernel.TaskScopeAdmissionNativeOwnerOffsetV1 +
		tsadOwnerV1*execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1
	tsadRowAddrV1 = tsadBaseV1 + execkernel.TaskScopeAdmissionNativeScopeOffsetV1 +
		tsadOrdinalV1*execkernel.TaskScopeAdmissionNativeScopeRowBytesV1
	tsadLowBytesV1 = 8192
	tsadRowPageV1  = tsadRowAddrV1 &^ 4095
	tsadBatchV1    = 2048

	tsadAcquireV1 = 0
	tsadReleaseV1 = 1
	tsadCloseV1   = 2

	tsadRefusedV1 = execkernel.TaskScopeAdmissionNativeRefusedV1
	tsadAppliedV1 = execkernel.TaskScopeAdmissionNativeAppliedV1
	tsadLostV1    = execkernel.TaskScopeAdmissionNativeLostV1
	tsadInvalidV1 = execkernel.TaskScopeAdmissionNativeReasonInvalidV1
	tsadStaleV1   = execkernel.TaskScopeAdmissionNativeReasonStaleV1
	tsadCorruptV1 = execkernel.TaskScopeAdmissionNativeReasonCorruptV1
	tsadClosedV1  = execkernel.TaskScopeAdmissionNativeReasonClosedV1
	tsadExhaustV1 = execkernel.TaskScopeAdmissionNativeReasonExhaustedV1

	tsadClosedBitV1 = uint64(1) << 63
)

// tsadSlotV1 is one cell range and the fixture address it is copied to.
type tsadSlotV1 struct {
	cell, size int
	addr       uint64
}

var tsadSlotsV1 = []tsadSlotV1{
	{0, tsadRegBytesV1, tsadBaseV1},
	{tsadCellOwnerV1, execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1, tsadOwnerAddrV1},
	{tsadCellRowV1, execkernel.TaskScopeAdmissionNativeScopeRowBytesV1, tsadRowAddrV1},
	{tsadCellBlockV1, execkernel.TaskScopeAdmissionNativeAuthorityBytesV1, tsadBlockV1},
}

var tsadEntryNamesV1 = []string{"acquire", "release", "close"}

// tsadCaseV1 is one native call. args are RDI, RSI, RDX, RCX, R8 and R9.
// expect, when set, is the result that the Go model cannot produce (a
// pointer, an out-of-range cause or an authority block flip): the call must
// return it and write nothing.
type tsadCaseV1 struct {
	name   string
	entry  int
	cell   []byte
	args   [6]uint64
	expect *[2]uint64
}

type tsadOutcomeV1 struct {
	result [2]uint64
	image  []byte
}

// tsadFixtureV1 is the Go model with views of the three mapped slots.
type tsadFixtureV1 struct {
	runtime         *StructuredConcurrencyRuntimeV1
	reg, owner, row []byte
	ref             ScopeRefV1
	clean           []byte
}

func tsadNewFixtureV1(t *testing.T) *tsadFixtureV1 {
	t.Helper()
	runtime := newStructuredRuntimeForTestV1(t)
	if err := runtime.BindOwnerV1(tsadOwnerV1, tsadOwnerGenV1, ActorScopeOwnerActorV1); err != nil {
		t.Fatal(err)
	}
	var ref ScopeRefV1
	for local := 0; local <= tsadLocalV1; local++ {
		opened, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
			OwnerOrdinal:    tsadOwnerV1,
			OwnerGeneration: tsadOwnerGenV1,
		})
		if err != nil {
			t.Fatal(err)
		}
		ref = opened
	}
	if ref.OwnerMajorOrdinalPlusOne != tsadOrdinalV1+1 || ref.ReservedZero != 0 {
		t.Fatalf("fixture ref = %+v, want ordinal %d", ref, tsadOrdinalV1)
	}
	if &runtime.scopeRows[tsadOwnerV1][tsadLocalV1] != &runtime.mapping.Scopes[tsadOrdinalV1] ||
		&runtime.owners[tsadOwnerV1] != &runtime.mapping.Owners[tsadOwnerV1] ||
		runtime.registry != &runtime.mapping.Registry {
		t.Fatal("the model row tables do not point into the mapping image")
	}
	f := &tsadFixtureV1{
		runtime: runtime,
		reg:     unsafe.Slice((*byte)(unsafe.Pointer(&runtime.mapping.Registry)), tsadRegBytesV1),
		owner: unsafe.Slice((*byte)(unsafe.Pointer(&runtime.mapping.Owners[tsadOwnerV1])),
			execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1),
		row: unsafe.Slice((*byte)(unsafe.Pointer(&runtime.mapping.Scopes[tsadOrdinalV1])),
			execkernel.TaskScopeAdmissionNativeScopeRowBytesV1),
		ref: ref,
	}
	f.clean = f.save(make([]byte, tsadCellV1))
	copy(f.clean[tsadCellBlockV1:], tsadAuthorityV1(f.clean))
	return f
}

func (f *tsadFixtureV1) load(cell []byte) {
	copy(f.reg, cell[:tsadRegBytesV1])
	copy(f.owner, cell[tsadCellOwnerV1:tsadCellRowV1])
	copy(f.row, cell[tsadCellRowV1:tsadCellBlockV1])
}

func (f *tsadFixtureV1) save(cell []byte) []byte {
	out := acndCloneV1(cell)
	copy(out[:tsadRegBytesV1], f.reg)
	copy(out[tsadCellOwnerV1:tsadCellRowV1], f.owner)
	copy(out[tsadCellRowV1:tsadCellBlockV1], f.row)
	return out
}

// tsadAuthorityV1 is the owner authority block the Go owner builds at bind
// time: every input of the owner contract digest plus the digest itself.
func tsadAuthorityV1(cell []byte) []byte {
	g := execkernel.TaskScopeAdmissionNativeLayoutV1()
	block := make([]byte, execkernel.TaskScopeAdmissionNativeAuthorityBytesV1)
	owner := cell[tsadCellOwnerV1:tsadCellRowV1]
	acndPutV1(block, g.AuthControl, acndGetV1(owner, g.OwnerControl))
	acndPutV1(block, g.AuthKind, uint64(binary.LittleEndian.Uint32(owner[g.OwnerKind:])))
	acndPutV1(block, g.AuthRoot, acndGetV1(cell, g.RegistryRoot))
	acndPutV1(block, g.AuthIdentity, acndGetV1(owner, g.OwnerIdentity))
	acndPutV1(block, g.AuthGeneration, acndGetV1(owner, g.OwnerGeneration))
	copy(block[g.AuthDigest:g.AuthDigest+32], owner[g.OwnerDigest:])
	copy(block[g.AuthRegistryDigests:], cell[g.RegistryDigests:g.RegistryDigests+192])
	return block
}

func tsadRowWordV1(cell []byte, offset uintptr) uint64 {
	return acndGetV1(cell, tsadCellRowV1+int(offset))
}

func tsadSetRowWordV1(cell []byte, offset uintptr, value uint64) []byte {
	out := acndCloneV1(cell)
	acndPutV1(out, tsadCellRowV1+int(offset), value)
	return out
}

func tsadRefWordV1(ref ScopeRefV1) uint64 {
	return uint64(ref.OwnerMajorOrdinalPlusOne) | uint64(ref.ReservedZero)<<32
}

func (f *tsadFixtureV1) args(cause uint64) [6]uint64 {
	return [6]uint64{
		tsadBaseV1, tsadRefWordV1(f.ref), f.ref.Generation, tsadOwnerGenV1, tsadBlockV1, cause,
	}
}

func tsadReasonV1(err error) uint64 {
	switch {
	case errors.Is(err, ErrStructuredScopeInvalidV1):
		return tsadInvalidV1
	case errors.Is(err, ErrStructuredScopeStaleV1):
		return tsadStaleV1
	case errors.Is(err, ErrStructuredScopeCorruptV1):
		return tsadCorruptV1
	case errors.Is(err, ErrStructuredScopeClosedV1):
		return tsadClosedV1
	case errors.Is(err, ErrStructuredScopeResourceExhaustedV1):
		return tsadExhaustV1
	}
	return math.MaxUint64
}

// tsadModelV1 runs one case on the Go model. RELEASE gets the receipt record
// the Go owner holds for its arguments: the receipt map is caller-asserted.
func tsadModelV1(t *testing.T, f *tsadFixtureV1, item tsadCaseV1) tsadOutcomeV1 {
	t.Helper()
	f.load(item.cell)
	runtime := f.runtime
	ref := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: uint32(item.args[1]),
		ReservedZero:             uint32(item.args[1] >> 32),
		Generation:               item.args[2],
	}
	var err error
	switch item.entry {
	case tsadAcquireV1:
		var receipt TaskScopeAdmissionReceiptV1
		receipt, err = runtime.AcquireScopeAdmissionV1(ref, item.args[3])
		delete(runtime.receipts, receipt.Token)
	case tsadReleaseV1:
		receipt := TaskScopeAdmissionReceiptV1{
			Token: runtime.nextReceipt, Scope: ref, OwnerGeneration: item.args[3],
		}
		runtime.nextReceipt++
		runtime.receipts[receipt.Token] = scopeReceiptRecordV1{receipt: receipt}
		err = runtime.ReleaseScopeAdmissionV1(receipt)
		delete(runtime.receipts, receipt.Token)
	case tsadCloseV1:
		if item.args[5] > math.MaxUint8 {
			t.Fatalf("%s: cause %#x has no model form", item.name, item.args[5])
		}
		err = runtime.BeginScopeCloseV1(ref, item.args[3], uint8(item.args[5]))
	}
	out := tsadOutcomeV1{image: f.save(item.cell)}
	if err == nil {
		out.result = [2]uint64{tsadAppliedV1, tsadRowWordV1(out.image,
			unsafe.Offsetof(TaskScopeRowV1{}.Admission))}
		return out
	}
	out.result = [2]uint64{tsadRefusedV1, tsadReasonV1(err)}
	if !bytes.Equal(out.image, item.cell) {
		t.Fatalf("%s: the Go model wrote on refusal %v", item.name, err)
	}
	return out
}

// tsadExpectV1 is the native result the model outcome implies. CLOSE_BEGIN
// on an OPEN or CANCELING row whose admission word is already closed is LOST
// with no store natively: the model mutex hides a peer close mid-way.
func tsadExpectV1(t *testing.T, f *tsadFixtureV1, item tsadCaseV1) (tsadOutcomeV1, string) {
	t.Helper()
	if item.expect != nil {
		return tsadOutcomeV1{*item.expect, item.cell}, "forced"
	}
	model := tsadModelV1(t, f, item)
	admission := tsadRowWordV1(item.cell, unsafe.Offsetof(TaskScopeRowV1{}.Admission))
	if item.entry == tsadCloseV1 && model.result[0] == tsadAppliedV1 &&
		admission&tsadClosedBitV1 != 0 {
		return tsadOutcomeV1{[2]uint64{tsadLostV1, admission}, item.cell}, "peer-close"
	}
	return model, "model"
}

func tsadCodeV1(t *testing.T) (execkernel.TaskScopeAdmissionNativeCodeV1, []uint32) {
	t.Helper()
	code, err := execkernel.BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateTaskScopeAdmissionNativeCodeV1(code); err != nil {
		t.Fatal(err)
	}
	return code, []uint32{code.AcquireOffset, code.ReleaseOffset, code.CloseBeginOffset}
}

// tsadCopyV1 emits rep movsb from src to dst.
func tsadCopyV1(a *acndAsmV1, dst, src uint64, size int) {
	a.movabs(rRSI, src)
	a.movabs(rRDI, dst)
	a.movabs(rRCX, uint64(size))
	a.emit(0xf3, 0xa4)
}

func tsadRunBatchV1(t *testing.T, cases []tsadCaseV1) []tsadOutcomeV1 {
	t.Helper()
	code, entries := tsadCodeV1(t)
	a := &acndAsmV1{}
	a.movabs(rR11, acndControlV1)
	a.store(rR11, 0, 4)
	for _, reg := range acndCalleeV1 {
		a.movabs(reg, acndMagicV1(reg))
	}
	arena := make([]byte, tsadCellV1*len(cases))
	for index, item := range cases {
		if len(item.cell) != tsadCellV1 {
			t.Fatalf("%s: cell is %d bytes", item.name, len(item.cell))
		}
		copy(arena[index*tsadCellV1:], item.cell)
		cell := acndArenaV1 + uint64(index*tsadCellV1)
		for _, slot := range tsadSlotsV1 {
			tsadCopyV1(a, slot.addr, cell+uint64(slot.cell), slot.size)
		}
		for arg, reg := range []int{rRDI, rRSI, rRDX, rRCX, rR8, rR9} {
			a.movabs(reg, item.args[arg])
		}
		a.callEntry(item.entry)
		a.movabs(rR11, acndResultsV1+uint64(index)*16)
		a.store(rR11, 0, rRAX)
		a.store(rR11, 8, rRDX)
		for _, slot := range tsadSlotsV1 {
			tsadCopyV1(a, cell+uint64(slot.cell), slot.addr, slot.size)
		}
	}
	for _, reg := range acndCalleeV1 {
		a.movabs(rR11, acndMagicV1(reg))
		a.rr(0x39, reg, rR11)
		a.jcc(ccJNE, "fail")
	}
	a.movabs(rR11, acndControlV1)
	a.cmpRM(4, rR11, 0)
	a.jcc(ccJNE, "fail")
	a.emit(0x9c, 0x58, 0x25, 0x00, 0x04, 0x00, 0x00) // pushfq; pop rax; and eax, DF
	a.jcc(ccJNE, "fail")
	results := make([]byte, 16*len(cases))
	dumps := []acndRegionV1{
		{acndArenaV1, len(arena), arena},
		{acndResultsV1, len(results), results},
		{tsadBaseV1, tsadLowBytesV1, nil},
		{tsadRowPageV1, 4096, nil},
		{tsadBlockPageV1, 4096, nil},
	}
	acndDumpV1(a, dumps, "fail")
	a.exit(0)
	a.label("fail")
	a.exit(99)
	if acndArenaV1+uint64(len(arena)) > acndResultsV1 {
		t.Fatal("fixture arena overlaps the results")
	}
	linked := a.link(t, code.Code, entries)
	if acndCodeV1+uint64(len(linked)) > acndControlV1 {
		t.Fatal("fixture code overlaps the control page")
	}
	regions := append([]acndRegionV1{{acndControlV1, 4096, nil}}, dumps...)
	out := acndExecV1(t, "task-scope-admission-diff", acndELFV1(linked, regions), 90*time.Second)
	want := len(arena) + len(results) + tsadLowBytesV1 + 2*4096
	if len(out) != want {
		t.Fatalf("native admission dump = %d bytes, want %d", len(out), want)
	}
	gotArena, gotResults := out[:len(arena)], out[len(arena):len(arena)+len(results)]
	pages := out[len(arena)+len(results):]
	// Outside the slots every mapped fixture byte stays zero.
	mapped := []struct {
		base uint64
		raw  []byte
	}{
		{tsadBaseV1, pages[:tsadLowBytesV1]},
		{tsadRowPageV1, pages[tsadLowBytesV1 : tsadLowBytesV1+4096]},
		{tsadBlockPageV1, pages[tsadLowBytesV1+4096:]},
	}
	for _, page := range mapped {
		for offset, value := range page.raw {
			addr := page.base + uint64(offset)
			inside := false
			for _, slot := range tsadSlotsV1 {
				inside = inside || addr >= slot.addr && addr < slot.addr+uint64(slot.size)
			}
			if !inside && value != 0 {
				t.Fatalf("native admission wrote %#x outside the slots at %#x", value, addr)
			}
		}
	}
	outcomes := make([]tsadOutcomeV1, len(cases))
	for index := range cases {
		outcomes[index] = tsadOutcomeV1{
			result: [2]uint64{acndGetV1(gotResults, index*16), acndGetV1(gotResults, index*16+8)},
			image:  acndCloneV1(gotArena[index*tsadCellV1:][:tsadCellV1]),
		}
	}
	return outcomes
}

type tsadCountsV1 struct {
	cases, applied, refused, lost, peerClose, forced, executables int
}

func (c tsadCountsV1) String() string {
	return fmt.Sprintf("%d cases: %d applied, %d refused, %d lost (%d peer-close), "+
		"%d native-only refusals, %d executables",
		c.cases, c.applied, c.refused, c.lost, c.peerClose, c.forced, c.executables)
}

// tsadDiffV1 runs every case natively and on the model and requires equal
// returns and byte-equal cells, and no write at all on a refusal.
func tsadDiffV1(t *testing.T, f *tsadFixtureV1, cases []tsadCaseV1) tsadCountsV1 {
	t.Helper()
	counts := tsadCountsV1{cases: len(cases)}
	for start := 0; start < len(cases); start += tsadBatchV1 {
		end := min(start+tsadBatchV1, len(cases))
		got := tsadRunBatchV1(t, cases[start:end])
		counts.executables++
		for index, item := range cases[start:end] {
			want, kind := tsadExpectV1(t, f, item)
			native := got[index]
			if native.result != want.result {
				t.Fatalf("%s %s: native %v, %s %v", item.name, tsadEntryNamesV1[item.entry],
					native.result, kind, want.result)
			}
			if !bytes.Equal(native.image, want.image) {
				for offset := range native.image {
					if native.image[offset] != want.image[offset] {
						t.Fatalf("%s %s: cell byte %d native %#x %s %#x", item.name,
							tsadEntryNamesV1[item.entry], offset, native.image[offset], kind,
							want.image[offset])
					}
				}
			}
			if native.result[0] != tsadAppliedV1 && !bytes.Equal(native.image, item.cell) {
				t.Fatalf("%s: a non-applied call wrote", item.name)
			}
			switch native.result[0] {
			case tsadAppliedV1:
				counts.applied++
			case tsadRefusedV1:
				counts.refused++
			case tsadLostV1:
				counts.lost++
			}
			switch kind {
			case "peer-close":
				counts.peerClose++
			case "forced":
				counts.forced++
			}
		}
	}
	return counts
}

func tsadForcedV1(status, word uint64) *[2]uint64 { return &[2]uint64{status, word} }

func TestTaskScopeAdmissionNativeV1ClosedConstructor(t *testing.T) {
	first, err := execkernel.BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := execkernel.BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(first.Code)
	if hex.EncodeToString(sum[:]) != execkernel.TaskScopeAdmissionNativeCodeSHA256V1 {
		t.Fatalf("Code digest %x differs from the pin", sum)
	}
	if !bytes.Equal(first.Code, second.Code) || first.AcquireOffset != second.AcquireOffset ||
		first.ReleaseOffset != second.ReleaseOffset ||
		first.CloseBeginOffset != second.CloseBeginOffset {
		t.Fatal("the closed constructor is not deterministic")
	}
	if err := execkernel.ValidateTaskScopeAdmissionNativeCodeV1(first); err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{0, len(first.Code) / 2, len(first.Code) - 1} {
		mutated := first
		mutated.Code = acndCloneV1(first.Code)
		mutated.Code[index] ^= 0x01
		if execkernel.ValidateTaskScopeAdmissionNativeCodeV1(mutated) == nil {
			t.Fatalf("a mutated byte at %d validated", index)
		}
	}
	// The native geometry is the generated Go layout.
	g := execkernel.TaskScopeAdmissionNativeLayoutV1()
	var reg ActorScopeRegistryV1
	var owner ActorScopeOwnerV1
	var row TaskScopeRowV1
	var image StructuredScopeMappingImageV1
	for _, check := range []struct {
		name   string
		want   uintptr
		native int
	}{
		{"registry control", unsafe.Offsetof(reg.Control), g.RegistryControl},
		{"registry root", unsafe.Offsetof(reg.RuntimeRootGeneration), g.RegistryRoot},
		{"registry mapping bytes", unsafe.Offsetof(reg.MappingBytes), g.RegistryMappingBytes},
		{"registry owner count", unsafe.Offsetof(reg.OwnerCount), g.RegistryOwnerCount},
		{"registry per owner", unsafe.Offsetof(reg.ScopesPerOwner), g.RegistryPerOwner},
		{"registry row count", unsafe.Offsetof(reg.ScopeRowCount), g.RegistryRowCount},
		{"registry digests", unsafe.Offsetof(reg.SourceAPIDigest), g.RegistryDigests},
		{"registry last digest", unsafe.Offsetof(reg.TransferPlanSchemaDigest),
			g.RegistryDigests + 160},
		{"owner control", unsafe.Offsetof(owner.Control), g.OwnerControl},
		{"owner identity", unsafe.Offsetof(owner.OwnerIdentity), g.OwnerIdentity},
		{"owner generation", unsafe.Offsetof(owner.OwnerGeneration), g.OwnerGeneration},
		{"owner kind", unsafe.Offsetof(owner.OwnerKind), g.OwnerKind},
		{"owner digest", unsafe.Offsetof(owner.OwnerContractDigest), g.OwnerDigest},
		{"row control", unsafe.Offsetof(row.Control), g.RowControl},
		{"row generation", unsafe.Offsetof(row.ScopeGeneration), g.RowGeneration},
		{"row admission", unsafe.Offsetof(row.Admission), g.RowAdmission},
		{"row self ref", unsafe.Offsetof(row.SelfRef), g.RowSelfRef},
		{"row credit", unsafe.Offsetof(row.TreeCreditWord), g.RowCredit},
		{"row completion epoch", unsafe.Offsetof(row.CompletionEpoch), g.RowCompletionEpoch},
		{"owner rows", unsafe.Offsetof(image.Owners),
			execkernel.TaskScopeAdmissionNativeOwnerOffsetV1},
		{"scope rows", unsafe.Offsetof(image.Scopes),
			execkernel.TaskScopeAdmissionNativeScopeOffsetV1},
		{"owner row bytes", unsafe.Sizeof(owner),
			execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1},
		{"scope row bytes", unsafe.Sizeof(row),
			execkernel.TaskScopeAdmissionNativeScopeRowBytesV1},
		{"mapping bytes", unsafe.Sizeof(image),
			execkernel.TaskScopeAdmissionNativeMappingBytesV1},
		{"owner count", TaskScopeOwnerCountV1, execkernel.TaskScopeAdmissionNativeOwnerCountV1},
		{"rows per owner", TaskScopeRowsPerOwnerV1,
			execkernel.TaskScopeAdmissionNativeRowsPerOwnerV1},
		{"scope row count", TaskScopeRowCountV1,
			execkernel.TaskScopeAdmissionNativeScopeRowCountV1},
		{"max admission", TaskScopeMaxAdmissionCountV1,
			execkernel.TaskScopeAdmissionNativeMaxCountV1},
	} {
		if check.want != uintptr(check.native) {
			t.Fatalf("%s: Go layout %d, native %d", check.name, check.want, check.native)
		}
	}
	if unsafe.Sizeof(reg.OwnerCount) != 4 || unsafe.Sizeof(owner.OwnerKind) != 4 ||
		unsafe.Sizeof(row.TreeCreditWord) != 4 || unsafe.Sizeof(reg.MappingBytes) != 8 ||
		unsafe.Sizeof(ScopeRefV1{}) != 16 {
		t.Fatal("a native field width differs from the Go layout")
	}
	if g.AuthRegistryDigests+192 != execkernel.TaskScopeAdmissionNativeAuthorityBytesV1 {
		t.Fatal("the authority block does not end at the last registry digest")
	}
}

// tsadModelCasesV1 builds the reachable and boundary images from the model
// and runs every entry over each.
func tsadModelCasesV1(t *testing.T, f *tsadFixtureV1) []tsadCaseV1 {
	t.Helper()
	rowAdmission := unsafe.Offsetof(TaskScopeRowV1{}.Admission)
	rowControl := unsafe.Offsetof(TaskScopeRowV1{}.Control)
	rowEpoch := unsafe.Offsetof(TaskScopeRowV1{}.CompletionEpoch)
	clean := f.clean
	control := tsadRowWordV1(clean, rowControl)
	if control&0xff != uint64(TaskScopeOpenV1) || control>>8 != f.ref.Generation ||
		tsadRowWordV1(clean, rowAdmission) != 0 {
		t.Fatalf("fixture row control %#x admission %#x", control,
			tsadRowWordV1(clean, rowAdmission))
	}
	// Count 1 and the closed DRAINING images come from the model operations.
	f.load(clean)
	receipt, err := f.runtime.AcquireScopeAdmissionV1(f.ref, tsadOwnerGenV1)
	if err != nil {
		t.Fatal(err)
	}
	delete(f.runtime.receipts, receipt.Token)
	countOne := f.save(clean)
	two := tsadSetRowWordV1(clean, rowAdmission, 2)
	f.load(two)
	if err := f.runtime.BeginScopeCloseV1(f.ref, tsadOwnerGenV1, 3); err != nil {
		t.Fatal(err)
	}
	drainingTwo := f.save(two)
	f.load(clean)
	if err := f.runtime.BeginScopeCloseV1(f.ref, tsadOwnerGenV1, 0); err != nil {
		t.Fatal(err)
	}
	drainingZero := f.save(clean)
	images := []struct {
		name string
		cell []byte
	}{
		{"count 0", clean},
		{"count 1", countOne},
		{"count max-1", tsadSetRowWordV1(clean, rowAdmission, TaskScopeMaxAdmissionCountV1-1)},
		{"count max", tsadSetRowWordV1(clean, rowAdmission, TaskScopeMaxAdmissionCountV1)},
		{"closed draining count 2", drainingTwo},
		{"closed draining count 0", drainingZero},
		{"open closed count 2", tsadSetRowWordV1(two, rowAdmission, 2|tsadClosedBitV1)},
		{"canceling cause 5 count 2", tsadSetRowWordV1(two, rowControl,
			control&^0xff|5<<4|uint64(TaskScopeCancelingV1))},
		{"open cause 6 count 2", tsadSetRowWordV1(two, rowControl, control|6<<4)},
		{"open epoch max", tsadSetRowWordV1(two, rowEpoch, math.MaxUint64)},
		{"open epoch max-1", tsadSetRowWordV1(two, rowEpoch, math.MaxUint64-1)},
		{"corrupt admission", tsadSetRowWordV1(two, rowAdmission, 2|1<<20)},
		{"corrupt admission bit 62", tsadSetRowWordV1(two, rowAdmission, 1<<62)},
		{"retired state", tsadSetRowWordV1(two, rowControl,
			control&^0xff|uint64(TaskScopeRetiredV1))},
		{"free state", tsadSetRowWordV1(two, rowControl, control&^0xff)},
	}
	var cases []tsadCaseV1
	for _, image := range images {
		for _, call := range []struct {
			entry int
			cause uint64
		}{
			{tsadAcquireV1, 0}, {tsadReleaseV1, 0}, {tsadCloseV1, 0}, {tsadCloseV1, 3},
			{tsadCloseV1, 15},
		} {
			cases = append(cases, tsadCaseV1{
				name:  fmt.Sprintf("%s cause %d", image.name, call.cause),
				entry: call.entry, cell: image.cell, args: f.args(call.cause),
			})
		}
	}
	// Argument refusals on the count 1 image, for every entry.
	refWord := tsadRefWordV1(f.ref)
	gen := f.ref.Generation
	for entry := tsadAcquireV1; entry <= tsadCloseV1; entry++ {
		for _, variant := range []struct {
			name   string
			edit   func(*[6]uint64)
			expect *[2]uint64
		}{
			{"plus one 0", func(a *[6]uint64) { a[1] = 0 }, nil},
			{"plus one past rows", func(a *[6]uint64) { a[1] = TaskScopeRowCountV1 + 1 }, nil},
			{"plus one max u32", func(a *[6]uint64) { a[1] = math.MaxUint32 }, nil},
			{"reserved", func(a *[6]uint64) { a[1] = refWord | 1<<32 }, nil},
			{"generation 0", func(a *[6]uint64) { a[2] = 0 }, nil},
			{"generation past max", func(a *[6]uint64) { a[2] = 1 << 56 }, nil},
			{"generation max u64", func(a *[6]uint64) { a[2] = math.MaxUint64 }, nil},
			{"stale generation", func(a *[6]uint64) { a[2] = gen + 1 }, nil},
			{"owner generation 0", func(a *[6]uint64) { a[3] = 0 }, nil},
			{"stale owner generation", func(a *[6]uint64) { a[3] = tsadOwnerGenV1 + 1 }, nil},
			{"cause 16", func(a *[6]uint64) { a[5] = 16 }, nil},
			{"cause 255", func(a *[6]uint64) { a[5] = 255 }, nil},
			{"cause 2^32", func(a *[6]uint64) { a[5] = 1 << 32 }, nil},
			{"base 0", func(a *[6]uint64) { a[0] = 0 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
			{"base misaligned", func(a *[6]uint64) { a[0] = tsadBaseV1 + 64 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
			{"base wraps", func(a *[6]uint64) { a[0] = math.MaxUint64 &^ 4095 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
			{"block 0", func(a *[6]uint64) { a[4] = 0 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
			{"block misaligned", func(a *[6]uint64) { a[4] = tsadBlockV1 + 8 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
			{"block wraps", func(a *[6]uint64) { a[4] = math.MaxUint64 &^ 63 },
				tsadForcedV1(tsadRefusedV1, tsadInvalidV1)},
		} {
			args := f.args(3)
			variant.edit(&args)
			expect := variant.expect
			if entry != tsadCloseV1 && strings.HasPrefix(variant.name, "cause") {
				continue
			}
			if entry == tsadCloseV1 && args[5] > math.MaxUint8 {
				expect = tsadForcedV1(tsadRefusedV1, tsadInvalidV1)
			}
			cases = append(cases, tsadCaseV1{
				name: variant.name, entry: entry, cell: countOne, args: args, expect: expect,
			})
		}
	}
	return cases
}

func TestTaskScopeAdmissionNativeV1MatchesGoModel(t *testing.T) {
	f := tsadNewFixtureV1(t)
	cases := tsadModelCasesV1(t, f)
	counts := tsadDiffV1(t, f, cases)
	// Pin the edges the differential must have reached.
	closed, full := uint64(tsadClosedBitV1), uint64(TaskScopeMaxAdmissionCountV1)
	want := map[string][2]uint64{
		"count 0 cause 0/acquire":                   {tsadAppliedV1, 1},
		"count 0 cause 0/release":                   {tsadRefusedV1, tsadCorruptV1},
		"count 1 cause 0/release":                   {tsadAppliedV1, 0},
		"count max-1 cause 0/acquire":               {tsadAppliedV1, full},
		"count max cause 0/acquire":                 {tsadRefusedV1, tsadExhaustV1},
		"count max cause 3/close":                   {tsadAppliedV1, full | closed},
		"closed draining count 2 cause 0/acquire":   {tsadRefusedV1, tsadStaleV1},
		"closed draining count 2 cause 0/release":   {tsadAppliedV1, 1 | closed},
		"closed draining count 2 cause 3/close":     {tsadRefusedV1, tsadStaleV1},
		"closed draining count 0 cause 0/release":   {tsadRefusedV1, tsadCorruptV1},
		"open closed count 2 cause 0/acquire":       {tsadRefusedV1, tsadClosedV1},
		"open closed count 2 cause 0/release":       {tsadAppliedV1, 1 | closed},
		"open closed count 2 cause 3/close":         {tsadLostV1, 2 | closed},
		"open epoch max cause 3/close":              {tsadRefusedV1, tsadExhaustV1},
		"open epoch max cause 0/close":              {tsadAppliedV1, 2 | closed},
		"canceling cause 5 count 2 cause 0/acquire": {tsadRefusedV1, tsadStaleV1},
		"canceling cause 5 count 2 cause 3/close":   {tsadAppliedV1, 2 | closed},
		"corrupt admission cause 0/acquire":         {tsadRefusedV1, tsadCorruptV1},
		"retired state cause 0/release":             {tsadRefusedV1, tsadStaleV1},
		"free state cause 0/acquire":                {tsadRefusedV1, tsadStaleV1},
		"plus one 0/acquire":                        {tsadRefusedV1, tsadInvalidV1},
		"generation past max/release":               {tsadRefusedV1, tsadInvalidV1},
		"stale generation/acquire":                  {tsadRefusedV1, tsadStaleV1},
		"stale owner generation/release":            {tsadRefusedV1, tsadStaleV1},
		"owner generation 0/close":                  {tsadRefusedV1, tsadStaleV1},
		"cause 16/close":                            {tsadRefusedV1, tsadInvalidV1},
		"block wraps/close":                         {tsadRefusedV1, tsadInvalidV1},
	}
	byKey := map[string]tsadCaseV1{}
	for _, item := range cases {
		byKey[item.name+"/"+tsadEntryNamesV1[item.entry]] = item
	}
	for key, result := range want {
		item, ok := byKey[key]
		if !ok {
			t.Fatalf("pinned edge %s has no case", key)
		}
		if got, _ := tsadExpectV1(t, f, item); got.result != result {
			t.Fatalf("%s: %v, want %v", key, got.result, result)
		}
	}
	// The cancel epoch advances exactly when a cause cancels an OPEN row.
	epoch := unsafe.Offsetof(TaskScopeRowV1{}.CompletionEpoch)
	for _, item := range cases {
		if item.entry != tsadCloseV1 || item.expect != nil {
			continue
		}
		got, kind := tsadExpectV1(t, f, item)
		if got.result[0] != tsadAppliedV1 || kind != "model" {
			continue
		}
		before, after := tsadRowWordV1(item.cell, epoch), tsadRowWordV1(got.image, epoch)
		state := tsadRowWordV1(item.cell, 0) & 0xf
		cause := tsadRowWordV1(item.cell, 0)>>4&0xf | item.args[5]
		advance := uint64(0)
		if cause != 0 && state == uint64(TaskScopeOpenV1) {
			advance = 1
		}
		if after != before+advance {
			t.Fatalf("%s: epoch %d -> %d", item.name, before, after)
		}
	}
	t.Logf("native admission differential: %s", counts)
}

// TestTaskScopeAdmissionNativeV1RefusalsDoNotWrite flips 0x01 and 0x80 at
// every byte of the scope row, the authority block, the owner row and the
// registry head for each entry. Every native result equals the model, a
// flipped authority block is refused STALE, and no refusal writes.
func TestTaskScopeAdmissionNativeV1RefusalsDoNotWrite(t *testing.T) {
	f := tsadNewFixtureV1(t)
	base := tsadSetRowWordV1(f.clean, unsafe.Offsetof(TaskScopeRowV1{}.Admission), 2)
	ranges := []struct {
		name        string
		start, size int
		block       bool
	}{
		{"row", tsadCellRowV1, execkernel.TaskScopeAdmissionNativeScopeRowBytesV1, false},
		{"block", tsadCellBlockV1, execkernel.TaskScopeAdmissionNativeAuthorityBytesV1, true},
		{"owner", tsadCellOwnerV1, execkernel.TaskScopeAdmissionNativeOwnerRowBytesV1, false},
		{"registry", 0, tsadRegBytesV1, false},
	}
	// The model hashes the owner kind as uint8, so it accepts a nonzero high
	// byte of the uint32 field. BindOwnerV1 never writes one; the Code
	// compares the whole field and refuses that corruption STALE.
	kind := int(unsafe.Offsetof(ActorScopeOwnerV1{}.OwnerKind))
	var cases []tsadCaseV1
	for entry := tsadAcquireV1; entry <= tsadCloseV1; entry++ {
		for _, area := range ranges {
			for offset := 0; offset < area.size; offset++ {
				for _, mask := range []byte{0x01, 0x80} {
					cell := acndCloneV1(base)
					cell[area.start+offset] ^= mask
					item := tsadCaseV1{
						name:  fmt.Sprintf("%s byte %d mask %#x", area.name, offset, mask),
						entry: entry, cell: cell, args: f.args(3),
					}
					if area.block || area.name == "owner" && offset > kind && offset < kind+4 {
						item.expect = tsadForcedV1(tsadRefusedV1, tsadStaleV1)
					}
					cases = append(cases, item)
				}
			}
		}
	}
	counts := tsadDiffV1(t, f, cases)
	refusedRow := 0
	for _, item := range cases {
		if strings.HasPrefix(item.name, "row ") && item.expect == nil {
			if got, _ := tsadExpectV1(t, f, item); got.result[0] == tsadRefusedV1 {
				refusedRow++
			}
		}
	}
	if counts.forced != 3*2*(execkernel.TaskScopeAdmissionNativeAuthorityBytesV1+3) ||
		refusedRow == 0 || counts.applied == 0 {
		t.Fatalf("flip coverage: %s, %d refused row flips", counts, refusedRow)
	}
	t.Logf("native admission flips: %s, %d refused row flips", counts, refusedRow)
}

// TestTaskScopeAdmissionNativeV1HasNoProductionCaller requires that no
// non-test Go file under compiler/ outside the execkernel owner file names
// the native admission identifiers, so the default lane cannot select them.
func TestTaskScopeAdmissionNativeV1HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	owner := filepath.Join(root, "internal", "buildruntime", "execkernel",
		"task_scope_admission_native_v1.go")
	if _, err := os.Stat(owner); err != nil {
		t.Fatalf("root %s does not hold the emitter: %v", root, err)
	}
	files := 0
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "testdata" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			path == owner {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		if !bytes.Contains(raw, []byte("TaskScopeAdmissionNative")) &&
			!bytes.Contains(raw, []byte("tsax")) {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			ident, ok := node.(*ast.Ident)
			if ok && (strings.Contains(ident.Name, "TaskScopeAdmissionNative") ||
				strings.HasPrefix(ident.Name, "tsax")) {
				t.Errorf("%s names %s", path, ident.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("scanned only %d production files", files)
	}
}
