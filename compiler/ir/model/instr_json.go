package ir

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"tetra_language/compiler/frontend/syntax"
)

// AppendInstrJSONV1 appends to dst exactly the bytes json.Marshal returns for
// *instr, which are also the bytes json.Encoder.Encode writes before its
// closing newline. A digest of a function reads every instruction, and
// encoding/json reaches each of an instruction's fields by reflection; this
// names them instead.
//
// The parts written here by hand are the ones every instruction has: numbers,
// flags, strings made of plain ASCII, number lists, release plan references
// and the source position. Everything else still goes through json.Marshal:
// a string that needs an escape, a set optional pointer, a result plan list,
// and a guarded transport or an async suspend point that is not zero.
//
// The shape guards at the end of this file stop the build when a field is
// added, removed, renamed, retyped or moved in a type written by hand. A
// changed struct tag or a new MarshalJSON method does not: the tests compare
// this function with json.Marshal for every field, and fail instead.
func AppendInstrJSONV1(dst []byte, instr *IRInstr) ([]byte, error) {
	if zeroInstrPartsJSONErrV1 != nil {
		return dst, zeroInstrPartsJSONErrV1
	}
	w := instrJSONWriterV1{dst: dst}
	w.int(`{"Kind":`, int64(instr.Kind))
	if instr.CABI != nil {
		w.value(`,"CABI":`, instr.CABI)
	}
	if instr.CAddress {
		w.raw(`,"CAddress":true`)
	}
	if instr.Assembly != nil {
		w.value(`,"Assembly":`, instr.Assembly)
	}
	if instr.ColumnVector != nil {
		w.value(`,"ColumnVector":`, instr.ColumnVector)
	}
	if instr.Volatile {
		w.raw(`,"Volatile":true`)
	}
	w.int(`,"Imm":`, int64(instr.Imm))
	w.uint(`,"Imm64":`, instr.Imm64)
	w.int(`,"Local":`, int64(instr.Local))
	w.int(`,"Label":`, int64(instr.Label))
	w.str(`,"Name":`, instr.Name)
	w.int(`,"ArgSlots":`, int64(instr.ArgSlots))
	w.int(`,"RetSlots":`, int64(instr.RetSlots))
	w.str(`,"CallABIDigest":`, instr.CallABIDigest)
	w.str(`,"LogicalCallABIDigest":`, instr.LogicalCallABIDigest)
	w.bool(`,"RequiresMemDomain":`, instr.RequiresMemDomain)
	w.int(`,"MemoryDomainLocal":`, int64(instr.MemoryDomainLocal))
	w.int(`,"AllocatorAuthorityLocal":`, int64(instr.AllocatorAuthorityLocal))
	if instr.RequiresPrivacyContext {
		w.raw(`,"RequiresPrivacyContext":true`)
	}
	if instr.PrivacyContextBaseLocal != 0 {
		w.int(`,"PrivacyContextBaseLocal":`, int64(instr.PrivacyContextBaseLocal))
	}
	if instr.PrivacyContextDigest != "" {
		w.str(`,"PrivacyContextDigest":`, instr.PrivacyContextDigest)
	}
	if instr.PrivacyTemplateOrdinal != 0 {
		w.uint(`,"PrivacyTemplateOrdinal":`, uint64(instr.PrivacyTemplateOrdinal))
	}
	if instr.HasPrivacyTemplateOrdinal {
		w.raw(`,"HasPrivacyTemplateOrdinal":true`)
	}
	w.bool(`,"ReacquiresProcessRootMemoryBinding":`, instr.ReacquiresProcessRootMemoryBinding)
	w.int(`,"MemoryRawBaseLocal":`, int64(instr.MemoryRawBaseLocal))
	w.int(`,"MemoryRawUsableLocal":`, int64(instr.MemoryRawUsableLocal))
	w.bool(`,"HasMemoryRawBounds":`, instr.HasMemoryRawBounds)
	w.int(`,"OwnedReturnSlot":`, int64(instr.OwnedReturnSlot))
	w.bool(`,"OwnedReturnConditional":`, instr.OwnedReturnConditional)
	w.bool(`,"OwnsErrorSlot":`, instr.OwnsErrorSlot)
	w.int(`,"OwnedErrorSlot":`, int64(instr.OwnedErrorSlot))
	w.str(`,"ProofID":`, instr.ProofID)
	if instr.BoundsProven {
		w.raw(`,"BoundsProven":true`)
	}
	w.str(`,"LayoutID":`, instr.LayoutID)
	w.str(`,"OwnershipDomain":`, string(instr.OwnershipDomain))
	w.str(`,"ReleaseKind":`, string(instr.ReleaseKind))
	w.releasePlanRef(`,"ReleasePlan":`, &instr.ReleasePlan)
	w.str(`,"ReleaseLeafPath":`, instr.ReleaseLeafPath)
	w.str(`,"ReleaseLeafDescriptor":`, instr.ReleaseLeafDescriptor)
	w.releasePlanRef(`,"ReleaseConsumePlan":`, &instr.ReleaseConsumePlan)
	w.releasePlanRef(`,"ReleaseProducePlan":`, &instr.ReleaseProducePlan)
	w.releasePlanRef(`,"ReleaseTransferPlan":`, &instr.ReleaseTransferPlan)
	w.bool(`,"HasGuardedConsumeTransportV2":`, instr.HasGuardedConsumeTransportV2)
	if guardedConsumeTransportIsZeroV2(&instr.GuardedConsumeTransportV2) {
		w.raw(`,"GuardedConsumeTransportV2":`)
		w.dst = append(w.dst, zeroGuardedConsumeTransportJSONV2...)
	} else {
		w.value(`,"GuardedConsumeTransportV2":`, &instr.GuardedConsumeTransportV2)
	}
	if len(instr.IslandResultPlansV2) != 0 {
		w.value(`,"IslandResultPlansV2":`, instr.IslandResultPlansV2)
	}
	w.int(`,"OwnerTokenLocal":`, int64(instr.OwnerTokenLocal))
	w.bool(`,"HasOwnerToken":`, instr.HasOwnerToken)
	w.int(`,"ConsumeOwnerTokenLocal":`, int64(instr.ConsumeOwnerTokenLocal))
	w.bool(`,"HasConsumeOwnerToken":`, instr.HasConsumeOwnerToken)
	w.uint(`,"CollectionStride":`, uint64(instr.CollectionStride))
	w.uint32s(`,"CollectionSlotOffsets":`, instr.CollectionSlotOffsets)
	w.uint32s(`,"CollectionValueOffsets":`, instr.CollectionValueOffsets)
	w.uint32s(`,"CollectionTokenOffsets":`, instr.CollectionTokenOffsets)
	w.uint32s(`,"CollectionLiveOffsets":`, instr.CollectionLiveOffsets)
	if len(instr.CollectionIslandLeavesV12) != 0 {
		w.bools(`,"CollectionIslandLeavesV12":`, instr.CollectionIslandLeavesV12)
	}
	w.ints(`,"CollectionValueLocals":`, instr.CollectionValueLocals)
	w.ints(`,"CollectionTokenLocals":`, instr.CollectionTokenLocals)
	w.int(`,"CollectionLengthLocal":`, int64(instr.CollectionLengthLocal))
	w.int(`,"CollectionBaseLocal":`, int64(instr.CollectionBaseLocal))
	w.int(`,"CollectionIndexLocal":`, int64(instr.CollectionIndexLocal))
	w.int(`,"CollectionAddressLocal":`, int64(instr.CollectionAddressLocal))
	w.bool(`,"CollectionPutEmptyOnly":`, instr.CollectionPutEmptyOnly)
	if instr.CollectionOptionalV4 != nil {
		w.value(`,"CollectionOptionalV4":`, instr.CollectionOptionalV4)
	}
	if instr.CollectionNestedV7 != nil {
		w.value(`,"CollectionNestedV7":`, instr.CollectionNestedV7)
	}
	if instr.CollectionEnumV7 != nil {
		w.value(`,"CollectionEnumV7":`, instr.CollectionEnumV7)
	}
	w.bytes(`,"Str":`, instr.Str)
	w.uint(`,"BlobStorage":`, uint64(instr.BlobStorage))
	w.str(`,"Pos":{"File":`, instr.Pos.File)
	w.int(`,"Line":`, int64(instr.Pos.Line))
	w.int(`,"Col":`, int64(instr.Pos.Col))
	w.uint(`},"RequirementUses":`, uint64(instr.RequirementUses))
	if instr.SurfaceTextIntrinsicV1 != nil {
		w.value(`,"SurfaceTextIntrinsicV1":`, instr.SurfaceTextIntrinsicV1)
	}
	w.bool(`,"HasAsyncSuspendPoint":`, instr.HasAsyncSuspendPoint)
	if asyncSuspendPointIsZeroV1(&instr.AsyncSuspendPoint) {
		w.raw(`,"AsyncSuspendPoint":`)
		w.dst = append(w.dst, zeroAsyncSuspendPointJSONV1...)
	} else {
		w.value(`,"AsyncSuspendPoint":`, &instr.AsyncSuspendPoint)
	}
	w.raw(`}`)
	return w.dst, w.err
}

// The text of a zero guarded transport and of a zero async suspend point, as
// json.Marshal writes them. Nearly every instruction carries both.
var (
	zeroGuardedConsumeTransportJSONV2, zeroAsyncSuspendPointJSONV1 []byte
	zeroInstrPartsJSONErrV1                                        = func() error {
		var err error
		zeroGuardedConsumeTransportJSONV2, err = json.Marshal(IRGuardedConsumeTransportV2{})
		if err != nil {
			return err
		}
		zeroAsyncSuspendPointJSONV1, err = json.Marshal(IRAsyncSuspendPointV1{})
		return err
	}()
)

// guardedConsumeTransportIsZeroV2 reports whether every field has its zero
// value. An empty token list that is not nil is written as [] and not as
// null, so it does not count as zero.
func guardedConsumeTransportIsZeroV2(transport *IRGuardedConsumeTransportV2) bool {
	return transport.CallIndex == 0 && transport.ParamIndex == 0 &&
		transport.SourceRootName == "" && transport.SourceRootType == "" &&
		transport.SourceRootLocal == 0 && transport.SourceLoadIndex == 0 &&
		transport.RootSlots == 0 && transport.ArgRootSlot == 0 &&
		transport.RootDescriptor == "" && transport.Tokens == nil
}

// asyncSuspendPointIsZeroV1 reports whether every field has its zero value.
// An empty binding list that is not nil does not count as zero.
func asyncSuspendPointIsZeroV1(point *IRAsyncSuspendPointV1) bool {
	return point.Schema == "" && point.ResumeOwnerSource == "" &&
		!point.FrameStoresMemoryBinding && !point.ResumeReacquiresMemoryBinding &&
		point.MemoryProviderDigest == [32]byte{} &&
		point.CallerLogicalCallABIDigest == "" && point.CallerPhysicalCallABIDigest == "" &&
		point.LogicalFrameLayoutDigest == "" && point.PhysicalFrameLayoutDigest == "" &&
		point.CleanupDigest == "" && point.ResumeEdgeID == "" &&
		point.CancelEdgeID == "" && point.DestroyEdgeID == "" &&
		point.TerminalPolicy == "" && point.ReleaseBindings == nil
}

// instrJSONWriterV1 appends object members. Every key carries the punctuation
// in front of it, so a member is one call. The first error is kept and
// returned at the end; a member after it may be missing from dst.
type instrJSONWriterV1 struct {
	dst []byte
	err error
}

func (w *instrJSONWriterV1) raw(text string) {
	w.dst = append(w.dst, text...)
}

func (w *instrJSONWriterV1) int(key string, value int64) {
	w.dst = strconv.AppendInt(append(w.dst, key...), value, 10)
}

func (w *instrJSONWriterV1) uint(key string, value uint64) {
	w.dst = strconv.AppendUint(append(w.dst, key...), value, 10)
}

func (w *instrJSONWriterV1) bool(key string, value bool) {
	w.dst = strconv.AppendBool(append(w.dst, key...), value)
}

// str writes a string of plain ASCII between quotes as it is. Any other
// string needs an escape, or a look at its UTF-8, and is left to json.Marshal.
func (w *instrJSONWriterV1) str(key string, value string) {
	for index := 0; index < len(value); index++ {
		char := value[index]
		if char < 0x20 || char >= utf8.RuneSelf || char == '"' || char == '\\' ||
			char == '<' || char == '>' || char == '&' {
			w.value(key, value)
			return
		}
	}
	w.dst = append(w.dst, key...)
	w.dst = append(w.dst, '"')
	w.dst = append(w.dst, value...)
	w.dst = append(w.dst, '"')
}

func (w *instrJSONWriterV1) bytes(key string, value []byte) {
	w.dst = append(w.dst, key...)
	if value == nil {
		w.dst = append(w.dst, "null"...)
		return
	}
	w.dst = append(w.dst, '"')
	w.dst = base64.StdEncoding.AppendEncode(w.dst, value)
	w.dst = append(w.dst, '"')
}

func (w *instrJSONWriterV1) uint32s(key string, values []uint32) {
	w.dst = append(w.dst, key...)
	if values == nil {
		w.dst = append(w.dst, "null"...)
		return
	}
	w.dst = append(w.dst, '[')
	for index, value := range values {
		if index != 0 {
			w.dst = append(w.dst, ',')
		}
		w.dst = strconv.AppendUint(w.dst, uint64(value), 10)
	}
	w.dst = append(w.dst, ']')
}

func (w *instrJSONWriterV1) ints(key string, values []int) {
	w.dst = append(w.dst, key...)
	if values == nil {
		w.dst = append(w.dst, "null"...)
		return
	}
	w.dst = append(w.dst, '[')
	for index, value := range values {
		if index != 0 {
			w.dst = append(w.dst, ',')
		}
		w.dst = strconv.AppendInt(w.dst, int64(value), 10)
	}
	w.dst = append(w.dst, ']')
}

func (w *instrJSONWriterV1) bools(key string, values []bool) {
	w.dst = append(w.dst, key...)
	if values == nil {
		w.dst = append(w.dst, "null"...)
		return
	}
	w.dst = append(w.dst, '[')
	for index, value := range values {
		if index != 0 {
			w.dst = append(w.dst, ',')
		}
		w.dst = strconv.AppendBool(w.dst, value)
	}
	w.dst = append(w.dst, ']')
}

func (w *instrJSONWriterV1) releasePlanRef(key string, ref *IRReleasePlanRefV1) {
	w.dst = append(w.dst, key...)
	w.str(`{"PlanID":`, ref.PlanID)
	w.str(`,"PlanDigest":`, ref.PlanDigest)
	w.str(`,"ActionID":`, ref.ActionID)
	w.str(`,"ActionSource":`, ref.ActionSource)
	w.str(`,"Role":`, ref.Role)
	w.str(`,"BindingID":`, ref.BindingID)
	w.str(`,"BindingDigest":`, ref.BindingDigest)
	w.str(`,"DescriptorID":`, ref.DescriptorID)
	w.str(`,"DescriptorAction":`, ref.DescriptorAction)
	w.bool(`,"EarlyReleaseSafe":`, ref.EarlyReleaseSafe)
	w.dst = append(w.dst, '}')
}

// value writes a member through json.Marshal.
func (w *instrJSONWriterV1) value(key string, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		if w.err == nil {
			w.err = err
		}
		return
	}
	w.dst = append(w.dst, key...)
	w.dst = append(w.dst, raw...)
}

// The shape guards. A struct converts to another struct type only while both
// have the same fields, with the same names and types, in the same order.
// After a change to one of these types, change the writer above, then the
// guard, and run the tests of this file.
type (
	instrShapeV1 struct {
		Kind                               IRInstrKind
		CABI                               *CCallABI
		CAddress                           bool
		Assembly                           *InlineAssembly
		ColumnVector                       *ColumnVectorLoop
		Volatile                           bool
		Imm                                int32
		Imm64                              uint64
		Local                              int
		Label                              int
		Name                               string
		ArgSlots                           int
		RetSlots                           int
		CallABIDigest                      string
		LogicalCallABIDigest               string
		RequiresMemDomain                  bool
		MemoryDomainLocal                  int
		AllocatorAuthorityLocal            int
		RequiresPrivacyContext             bool
		PrivacyContextBaseLocal            int
		PrivacyContextDigest               string
		PrivacyTemplateOrdinal             uint32
		HasPrivacyTemplateOrdinal          bool
		ReacquiresProcessRootMemoryBinding bool
		MemoryRawBaseLocal                 int
		MemoryRawUsableLocal               int
		HasMemoryRawBounds                 bool
		OwnedReturnSlot                    int
		OwnedReturnConditional             bool
		OwnsErrorSlot                      bool
		OwnedErrorSlot                     int
		ProofID                            string
		BoundsProven                       bool
		LayoutID                           string
		OwnershipDomain                    IROwnershipDomain
		ReleaseKind                        IRReleaseKind
		ReleasePlan                        IRReleasePlanRefV1
		ReleaseLeafPath                    string
		ReleaseLeafDescriptor              string
		ReleaseConsumePlan                 IRReleasePlanRefV1
		ReleaseProducePlan                 IRReleasePlanRefV1
		ReleaseTransferPlan                IRReleasePlanRefV1
		HasGuardedConsumeTransportV2       bool
		GuardedConsumeTransportV2          IRGuardedConsumeTransportV2
		IslandResultPlansV2                []IRIslandResultPlanV2
		OwnerTokenLocal                    int
		HasOwnerToken                      bool
		ConsumeOwnerTokenLocal             int
		HasConsumeOwnerToken               bool
		CollectionStride                   uint32
		CollectionSlotOffsets              []uint32
		CollectionValueOffsets             []uint32
		CollectionTokenOffsets             []uint32
		CollectionLiveOffsets              []uint32
		CollectionIslandLeavesV12          []bool
		CollectionValueLocals              []int
		CollectionTokenLocals              []int
		CollectionLengthLocal              int
		CollectionBaseLocal                int
		CollectionIndexLocal               int
		CollectionAddressLocal             int
		CollectionPutEmptyOnly             bool
		CollectionOptionalV4               *CollectionOptionalElementV4
		CollectionNestedV7                 *CollectionNestedElementV7
		CollectionEnumV7                   *CollectionEnumElementV7
		Str                                []byte
		BlobStorage                        IRBlobStorageV1
		Pos                                frontend.Position
		RequirementUses                    IRRequirementUseV1
		SurfaceTextIntrinsicV1             *IRSurfaceTextIntrinsicV1
		HasAsyncSuspendPoint               bool
		AsyncSuspendPoint                  IRAsyncSuspendPointV1
	}
	releasePlanRefShapeV1 struct {
		PlanID           string
		PlanDigest       string
		ActionID         string
		ActionSource     string
		Role             string
		BindingID        string
		BindingDigest    string
		DescriptorID     string
		DescriptorAction string
		EarlyReleaseSafe bool
	}
	guardedConsumeTransportShapeV2 struct {
		CallIndex       int
		ParamIndex      int
		SourceRootName  string
		SourceRootType  string
		SourceRootLocal int
		SourceLoadIndex int
		RootSlots       int
		ArgRootSlot     int
		RootDescriptor  string
		Tokens          []IRGuardedConsumeTokenV2
	}
	asyncSuspendPointShapeV1 struct {
		Schema                        string
		ResumeOwnerSource             string
		FrameStoresMemoryBinding      bool
		ResumeReacquiresMemoryBinding bool
		MemoryProviderDigest          [32]byte
		CallerLogicalCallABIDigest    string
		CallerPhysicalCallABIDigest   string
		LogicalFrameLayoutDigest      string
		PhysicalFrameLayoutDigest     string
		CleanupDigest                 string
		ResumeEdgeID                  string
		CancelEdgeID                  string
		DestroyEdgeID                 string
		TerminalPolicy                string
		ReleaseBindings               []IRAsyncFrameReleaseBindingV1
	}
	positionShapeV1 struct {
		File string
		Line int
		Col  int
	}
)

func _() {
	_ = instrShapeV1(IRInstr{})
	_ = releasePlanRefShapeV1(IRReleasePlanRefV1{})
	_ = guardedConsumeTransportShapeV2(IRGuardedConsumeTransportV2{})
	_ = asyncSuspendPointShapeV1(IRAsyncSuspendPointV1{})
	_ = positionShapeV1(frontend.Position{})
}
