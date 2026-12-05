package machine

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
)

// LogicalParamSlotsForCallABIV3 returns source-visible parameter slots while
// retaining the physical hidden Memory CallABI v3 pair in the IR function.
// Machine recognizers use the logical count only for exact source-shape gates;
// all local bounds and emitted ABI metadata continue to use physical slots.
func LogicalParamSlotsForCallABIV3(fn ir.IRFunc) (int, bool) {
	base, ok := logicalSourceLocalBaseForCallABIV3(fn)
	if !ok || base > fn.ParamSlots {
		return 0, false
	}
	return fn.ParamSlots - base, true
}

func logicalSourceLocalBaseForCallABIV3(fn ir.IRFunc) (int, bool) {
	base, err := callabi.IRFunctionSourceValueBaseV3(fn)
	if err != nil || (base > 0 && len(fn.OwnedParams) != 0) {
		return 0, false
	}
	return base, true
}

func hasLogicalParamSlotsForCallABIV3(fn ir.IRFunc, want int) bool {
	got, ok := LogicalParamSlotsForCallABIV3(fn)
	return ok && got == want
}

// ---- ir.go ----

type Program struct {
	Functions []Function `json:"functions,omitempty"`
}

type Function struct {
	Name   string  `json:"name"`
	Target string  `json:"target,omitempty"`
	Params []VReg  `json:"params,omitempty"`
	Blocks []Block `json:"blocks"`
}

type Block struct {
	Name       string   `json:"name"`
	Instrs     []Instr  `json:"instrs,omitempty"`
	Successors []string `json:"successors,omitempty"`
}

type Instr struct {
	Op       Opcode    `json:"op"`
	Defs     []VReg    `json:"defs,omitempty"`
	Uses     []VReg    `json:"uses,omitempty"`
	Imm      int64     `json:"imm,omitempty"`
	Target   string    `json:"target,omitempty"`
	Call     string    `json:"call,omitempty"`
	ABI      string    `json:"abi,omitempty"`
	Clobbers []PhysReg `json:"clobbers,omitempty"`
	Note     string    `json:"note,omitempty"`
}

type Opcode string

const (
	OpMov        Opcode = "mov"
	OpLoad       Opcode = "load"
	OpStore      Opcode = "store"
	OpAdd        Opcode = "add"
	OpSub        Opcode = "sub"
	OpMul        Opcode = "mul"
	OpDiv        Opcode = "div"
	OpMod        Opcode = "mod"
	OpCmp        Opcode = "cmp"
	OpInc        Opcode = "inc"
	OpBranch     Opcode = "branch"
	OpBranchIf   Opcode = "branch_if"
	OpCall       Opcode = "call"
	OpReturn     Opcode = "return"
	OpSpill      Opcode = "spill"
	OpReload     Opcode = "reload"
	OpPush       Opcode = "push"
	OpPop        Opcode = "pop"
	OpIndexLoad  Opcode = "index_load"
	OpIndexStore Opcode = "index_store"

	OpVectorZeroI32x4           Opcode = "vector_zero_i32x4"
	OpVectorCanLoadI32x4        Opcode = "vector_can_load_i32x4"
	OpVectorLoadI32x4Unaligned  Opcode = "vector_load_i32x4_unaligned"
	OpVectorAddI32x4            Opcode = "vector_add_i32x4"
	OpVectorHorizontalAddI32x4  Opcode = "vector_horizontal_add_i32x4"
	OpTailScalarI32Sum          Opcode = "tail_scalar_i32_sum"
	OpVectorCanCopyU8x16        Opcode = "vector_can_copy_u8x16"
	OpVectorLoadU8x16Unaligned  Opcode = "vector_load_u8x16_unaligned"
	OpVectorStoreU8x16Unaligned Opcode = "vector_store_u8x16_unaligned"
	OpTailScalarU8Copy          Opcode = "tail_scalar_u8_copy"
	OpVectorZeroU8x16           Opcode = "vector_zero_u8x16"
	OpVectorCanMemsetU8x16      Opcode = "vector_can_memset_u8x16"
	OpTailScalarU8Memset        Opcode = "tail_scalar_u8_memset"
	OpVectorSplatI32x4          Opcode = "vector_splat_i32x4"
	OpVectorCanMapI32x4         Opcode = "vector_can_map_i32x4"
	OpVectorStoreI32x4Unaligned Opcode = "vector_store_i32x4_unaligned"
	OpTailScalarI32Map          Opcode = "tail_scalar_i32_map"
)

type VReg string

type PhysReg string

type Liveness struct {
	Blocks map[string]BlockLiveness `json:"blocks"`
}

type BlockLiveness struct {
	Use     []VReg `json:"use,omitempty"`
	Def     []VReg `json:"def,omitempty"`
	LiveIn  []VReg `json:"live_in,omitempty"`
	LiveOut []VReg `json:"live_out,omitempty"`
}

type Interval struct {
	Reg   VReg `json:"reg"`
	Start int  `json:"start"`
	End   int  `json:"end"`

	// Avoid lists registers that an instruction can clobber while this
	// interval is live. Copy prefers the register of a dead input value.
	Avoid []PhysReg `json:"-"`
	Copy  VReg      `json:"-"`
}

type Allocation struct {
	Assignments map[VReg]PhysReg `json:"assignments,omitempty"`
	Spills      map[VReg]int     `json:"spills,omitempty"`
}

func VerifyFunction(fn Function) error {
	if fn.Name == "" {
		return fmt.Errorf("machine verifier: function with empty name")
	}
	if len(fn.Blocks) == 0 {
		return fmt.Errorf("machine verifier: %s has no blocks", fn.Name)
	}
	blocks := map[string]bool{}
	defined := map[VReg]bool{}
	for _, param := range fn.Params {
		if param == "" {
			return fmt.Errorf("machine verifier: %s has empty parameter vreg", fn.Name)
		}
		defined[param] = true
	}
	for _, block := range fn.Blocks {
		if block.Name == "" {
			return fmt.Errorf("machine verifier: %s has block with empty name", fn.Name)
		}
		if blocks[block.Name] {
			return fmt.Errorf(
				"machine verifier: %s duplicate block %q",
				fn.Name,
				block.Name,
			)
		}
		blocks[block.Name] = true
		for _, instr := range block.Instrs {
			for _, def := range instr.Defs {
				if def == "" {
					return fmt.Errorf(
						"machine verifier: %s.%s has empty def vreg",
						fn.Name,
						block.Name,
					)
				}
				defined[def] = true
			}
		}
	}
	for _, block := range fn.Blocks {
		if len(block.Instrs) == 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s missing terminator",
				fn.Name,
				block.Name,
			)
		}
		last := block.Instrs[len(block.Instrs)-1]
		if !isMachineTerminator(last.Op) {
			return fmt.Errorf(
				"machine verifier: %s.%s missing terminator",
				fn.Name,
				block.Name,
			)
		}
		branchTargets := map[string]bool{}
		successors := map[string]bool{}
		for _, succ := range block.Successors {
			successors[succ] = true
		}
		for _, instr := range block.Instrs {
			if instr.Op == "" {
				return fmt.Errorf(
					"machine verifier: %s.%s has instruction with empty opcode",
					fn.Name,
					block.Name,
				)
			}
			if err := verifyInstrShape(fn.Name, block.Name, instr); err != nil {
				return err
			}
			for _, use := range instr.Uses {
				if use == "" {
					return fmt.Errorf(
						"machine verifier: %s.%s has empty use vreg",
						fn.Name,
						block.Name,
					)
				}
				if !defined[use] {
					return fmt.Errorf(
						"machine verifier: %s.%s uses undefined vreg %q",
						fn.Name,
						block.Name,
						use,
					)
				}
			}
			if instr.Op == OpBranch || instr.Op == OpBranchIf {
				if !blocks[instr.Target] {
					return fmt.Errorf(
						"machine verifier: %s.%s unknown branch target %q",
						fn.Name,
						block.Name,
						instr.Target,
					)
				}
				branchTargets[instr.Target] = true
				if len(block.Successors) > 0 && !successors[instr.Target] {
					return fmt.Errorf(
						"machine verifier: %s.%s branch target %q missing from successors",
						fn.Name,
						block.Name,
						instr.Target,
					)
				}
			}
		}
		for i, instr := range block.Instrs[:len(block.Instrs)-1] {
			if instr.Op == OpBranch || instr.Op == OpReturn {
				return fmt.Errorf(
					"machine verifier: %s.%s terminator at instruction %d is not last",
					fn.Name,
					block.Name,
					i,
				)
			}
		}
		for _, succ := range block.Successors {
			if !branchTargets[succ] {
				return fmt.Errorf(
					"machine verifier: %s.%s successor %q has no branch instruction",
					fn.Name,
					block.Name,
					succ,
				)
			}
		}
	}
	for _, block := range fn.Blocks {
		for _, succ := range block.Successors {
			if !blocks[succ] {
				return fmt.Errorf(
					"machine verifier: %s.%s references unknown successor %q",
					fn.Name,
					block.Name,
					succ,
				)
			}
		}
	}
	return nil
}

func verifyInstrShape(fnName string, blockName string, instr Instr) error {
	exact := func(kind string, got int, want int) error {
		if got != want {
			return fmt.Errorf(
				"machine verifier: %s.%s %s has %d slots, want %d",
				fnName,
				blockName,
				kind,
				got,
				want,
			)
		}
		return nil
	}
	atLeast := func(kind string, got int, want int) error {
		if got < want {
			return fmt.Errorf(
				"machine verifier: %s.%s %s has %d slots, want at least %d",
				fnName,
				blockName,
				kind,
				got,
				want,
			)
		}
		return nil
	}
	switch instr.Op {
	case OpMov:
		if err := exact("mov defs", len(instr.Defs), 1); err != nil {
			return err
		}
		if len(instr.Uses) > 1 {
			return fmt.Errorf(
				"machine verifier: %s.%s mov has %d uses, want 0 or 1",
				fnName,
				blockName,
				len(instr.Uses),
			)
		}
	case OpLoad:
		if err := exact("load defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return atLeast("load uses", len(instr.Uses), 1)
	case OpStore:
		if err := exact("store defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return atLeast("store uses", len(instr.Uses), 2)
	case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpCmp:
		if err := exact(string(instr.Op)+" defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact(string(instr.Op)+" uses", len(instr.Uses), 2)
	case OpInc:
		if err := exact("inc defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("inc uses", len(instr.Uses), 1)
	case OpBranch:
		if instr.Target == "" {
			return fmt.Errorf(
				"machine verifier: %s.%s branch missing target",
				fnName,
				blockName,
			)
		}
		if len(instr.Defs) != 0 || len(instr.Uses) != 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s branch must not define or use vregs",
				fnName,
				blockName,
			)
		}
	case OpBranchIf:
		if instr.Target == "" {
			return fmt.Errorf(
				"machine verifier: %s.%s branch missing target",
				fnName,
				blockName,
			)
		}
		if err := exact("branch_if defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return atLeast("branch_if uses", len(instr.Uses), 1)
	case OpCall:
		if instr.Call == "" {
			return fmt.Errorf(
				"machine verifier: %s.%s call missing callee",
				fnName,
				blockName,
			)
		}
		if instr.ABI == "" {
			return fmt.Errorf(
				"machine verifier: %s.%s call %q missing ABI",
				fnName,
				blockName,
				instr.Call,
			)
		}
		if len(instr.Clobbers) == 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s call %q missing clobber metadata",
				fnName,
				blockName,
				instr.Call,
			)
		}
	case OpReturn:
		if len(instr.Defs) != 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s return must not define vregs",
				fnName,
				blockName,
			)
		}
	case OpSpill:
		if err := exact("spill defs", len(instr.Defs), 0); err != nil {
			return err
		}
		if err := exact("spill uses", len(instr.Uses), 1); err != nil {
			return err
		}
		if instr.Imm < 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s spill has negative slot %d",
				fnName,
				blockName,
				instr.Imm,
			)
		}
	case OpReload:
		if err := exact("reload defs", len(instr.Defs), 1); err != nil {
			return err
		}
		if err := exact("reload uses", len(instr.Uses), 0); err != nil {
			return err
		}
		if instr.Imm < 0 {
			return fmt.Errorf(
				"machine verifier: %s.%s reload has negative slot %d",
				fnName,
				blockName,
				instr.Imm,
			)
		}
	case OpPush:
		if err := exact("push defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("push uses", len(instr.Uses), 1)
	case OpPop:
		if err := exact("pop defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("pop uses", len(instr.Uses), 0)
	case OpIndexLoad:
		if err := exact("index_load defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("index_load uses", len(instr.Uses), 3)
	case OpIndexStore:
		if err := exact("index_store defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("index_store uses", len(instr.Uses), 4)
	case OpVectorZeroI32x4:
		if err := exact("vector_zero_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_zero_i32x4 uses", len(instr.Uses), 0)
	case OpVectorCanLoadI32x4:
		if err := exact("vector_can_load_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_can_load_i32x4 uses", len(instr.Uses), 2)
	case OpVectorLoadI32x4Unaligned:
		if err := exact("vector_load_i32x4_unaligned defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_load_i32x4_unaligned uses", len(instr.Uses), 3)
	case OpVectorAddI32x4:
		if err := exact("vector_add_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_add_i32x4 uses", len(instr.Uses), 2)
	case OpVectorHorizontalAddI32x4:
		if err := exact("vector_horizontal_add_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_horizontal_add_i32x4 uses", len(instr.Uses), 1)
	case OpTailScalarI32Sum:
		if err := exact("tail_scalar_i32_sum defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("tail_scalar_i32_sum uses", len(instr.Uses), 4)
	case OpVectorCanCopyU8x16:
		if err := exact("vector_can_copy_u8x16 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_can_copy_u8x16 uses", len(instr.Uses), 2)
	case OpVectorLoadU8x16Unaligned:
		if err := exact("vector_load_u8x16_unaligned defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_load_u8x16_unaligned uses", len(instr.Uses), 3)
	case OpVectorStoreU8x16Unaligned:
		if err := exact("vector_store_u8x16_unaligned defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("vector_store_u8x16_unaligned uses", len(instr.Uses), 4)
	case OpTailScalarU8Copy:
		if err := exact("tail_scalar_u8_copy defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("tail_scalar_u8_copy uses", len(instr.Uses), 4)
	case OpVectorZeroU8x16:
		if err := exact("vector_zero_u8x16 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_zero_u8x16 uses", len(instr.Uses), 0)
	case OpVectorCanMemsetU8x16:
		if err := exact("vector_can_memset_u8x16 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_can_memset_u8x16 uses", len(instr.Uses), 2)
	case OpTailScalarU8Memset:
		if err := exact("tail_scalar_u8_memset defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("tail_scalar_u8_memset uses", len(instr.Uses), 4)
	case OpVectorSplatI32x4:
		if err := exact("vector_splat_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_splat_i32x4 uses", len(instr.Uses), 0)
	case OpVectorCanMapI32x4:
		if err := exact("vector_can_map_i32x4 defs", len(instr.Defs), 1); err != nil {
			return err
		}
		return exact("vector_can_map_i32x4 uses", len(instr.Uses), 2)
	case OpVectorStoreI32x4Unaligned:
		if err := exact("vector_store_i32x4_unaligned defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("vector_store_i32x4_unaligned uses", len(instr.Uses), 4)
	case OpTailScalarI32Map:
		if err := exact("tail_scalar_i32_map defs", len(instr.Defs), 0); err != nil {
			return err
		}
		return exact("tail_scalar_i32_map uses", len(instr.Uses), 4)
	default:
		return fmt.Errorf(
			"machine verifier: %s.%s unknown opcode %q",
			fnName,
			blockName,
			instr.Op,
		)
	}
	return nil
}

func isMachineTerminator(op Opcode) bool {
	return op == OpBranch || op == OpReturn
}

func VerifyAllocation(
	fn Function,
	alloc Allocation,
	regs []PhysReg,
	spillSlots int,
) error {
	if err := VerifyFunction(fn); err != nil {
		return err
	}
	if spillSlots < 0 {
		return fmt.Errorf(
			"machine allocation verifier: negative spill slot count %d",
			spillSlots,
		)
	}
	allowedRegs := map[PhysReg]bool{}
	for _, reg := range regs {
		if reg == "" {
			return fmt.Errorf("machine allocation verifier: empty physreg")
		}
		allowedRegs[reg] = true
	}
	vregs := functionVRegs(fn)
	for reg, phys := range alloc.Assignments {
		if !vregs[reg] {
			return fmt.Errorf(
				"machine allocation verifier: assignment for unknown vreg %q",
				reg,
			)
		}
		if !allowedRegs[phys] {
			return fmt.Errorf(
				"machine allocation verifier: invalid physreg %q for %s",
				phys,
				reg,
			)
		}
		if _, spilled := alloc.Spills[reg]; spilled {
			return fmt.Errorf(
				"machine allocation verifier: %s cannot be assigned and spilled",
				reg,
			)
		}
	}
	for reg, slot := range alloc.Spills {
		if !vregs[reg] {
			return fmt.Errorf(
				"machine allocation verifier: spill for unknown vreg %q",
				reg,
			)
		}
		if slot < 0 || slot >= spillSlots {
			return fmt.Errorf(
				"machine allocation verifier: spill slot %d for %s out of bounds (slots=%d)",
				slot,
				reg,
				spillSlots,
			)
		}
	}
	intervals, err := BuildIntervals(fn)
	if err != nil {
		return err
	}
	byReg := map[VReg]Interval{}
	for _, interval := range intervals {
		byReg[interval.Reg] = interval
	}
	assigned := make([]VReg, 0, len(alloc.Assignments))
	for reg := range alloc.Assignments {
		assigned = append(assigned, reg)
	}
	sort.Slice(assigned, func(i, j int) bool { return assigned[i] < assigned[j] })
	for i, left := range assigned {
		for _, right := range assigned[i+1:] {
			if alloc.Assignments[left] != alloc.Assignments[right] {
				continue
			}
			if intervalsOverlap(byReg[left], byReg[right]) {
				return fmt.Errorf(
					"machine allocation verifier: overlapping vregs %s and %s share physreg %s",
					left,
					right,
					alloc.Assignments[left],
				)
			}
		}
	}
	return nil
}

func AnalyzeLiveness(fn Function) (Liveness, error) {
	if err := VerifyFunction(fn); err != nil {
		return Liveness{}, err
	}
	out := Liveness{Blocks: map[string]BlockLiveness{}}
	for _, block := range fn.Blocks {
		useSet := map[VReg]bool{}
		defSet := map[VReg]bool{}
		for _, instr := range block.Instrs {
			for _, use := range instr.Uses {
				if !defSet[use] {
					useSet[use] = true
				}
			}
			for _, def := range instr.Defs {
				defSet[def] = true
			}
		}
		out.Blocks[block.Name] = BlockLiveness{
			Use: setToSortedRegs(useSet),
			Def: setToSortedRegs(defSet),
		}
	}
	changed := true
	for changed {
		changed = false
		for i := len(fn.Blocks) - 1; i >= 0; i-- {
			block := fn.Blocks[i]
			info := out.Blocks[block.Name]
			liveOut := map[VReg]bool{}
			for _, succ := range block.Successors {
				for _, reg := range out.Blocks[succ].LiveIn {
					liveOut[reg] = true
				}
			}
			liveIn := regsToSet(info.Use)
			for reg := range liveOut {
				if !containsReg(info.Def, reg) {
					liveIn[reg] = true
				}
			}
			next := BlockLiveness{
				Use:     info.Use,
				Def:     info.Def,
				LiveIn:  setToSortedRegs(liveIn),
				LiveOut: setToSortedRegs(liveOut),
			}
			if !sameRegs(info.LiveIn, next.LiveIn) ||
				!sameRegs(info.LiveOut, next.LiveOut) {
				out.Blocks[block.Name] = next
				changed = true
			}
		}
	}
	return out, nil
}

func BuildIntervals(fn Function) ([]Interval, error) {
	if err := VerifyFunction(fn); err != nil {
		return nil, err
	}
	positions := map[VReg]Interval{}
	pos := 0
	touch := func(reg VReg) {
		if reg == "" {
			return
		}
		interval, ok := positions[reg]
		if !ok {
			positions[reg] = Interval{Reg: reg, Start: pos, End: pos}
			return
		}
		if pos < interval.Start {
			interval.Start = pos
		}
		if pos > interval.End {
			interval.End = pos
		}
		positions[reg] = interval
	}
	for _, param := range fn.Params {
		touch(param)
	}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			for _, use := range instr.Uses {
				touch(use)
			}
			for _, def := range instr.Defs {
				touch(def)
			}
			pos++
		}
	}
	intervals := make([]Interval, 0, len(positions))
	for _, interval := range positions {
		intervals = append(intervals, interval)
	}
	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].Start == intervals[j].Start {
			return intervals[i].Reg < intervals[j].Reg
		}
		return intervals[i].Start < intervals[j].Start
	})
	return intervals, nil
}

func LinearScan(intervals []Interval, regs []PhysReg) (Allocation, error) {
	if len(regs) == 0 {
		return Allocation{}, fmt.Errorf("machine linear scan: no physical registers")
	}
	sortedIntervals := append([]Interval(nil), intervals...)
	sort.Slice(sortedIntervals, func(i, j int) bool {
		left, right := sortedIntervals[i], sortedIntervals[j]
		if left.Start != right.Start {
			return left.Start < right.Start
		}
		if left.End != right.End {
			return left.End < right.End
		}
		return left.Reg < right.Reg
	})
	alloc := Allocation{Assignments: map[VReg]PhysReg{}, Spills: map[VReg]int{}}
	active := []Interval{}
	free := append([]PhysReg(nil), regs...)
	spilled := map[VReg]bool{}
	order := make(map[PhysReg]int, len(regs))
	for i, reg := range regs {
		if _, found := order[reg]; found || reg == "" {
			return Allocation{}, fmt.Errorf("machine linear scan: invalid physical register %q", reg)
		}
		order[reg] = i
	}
	expireOld := func(start int) {
		kept := active[:0]
		for _, interval := range active {
			if interval.End >= start {
				kept = append(kept, interval)
				continue
			}
			if reg, ok := alloc.Assignments[interval.Reg]; ok {
				free = append(free, reg)
			}
		}
		active = kept
		sort.Slice(free, func(i, j int) bool { return order[free[i]] < order[free[j]] })
	}
	for _, interval := range sortedIntervals {
		expireOld(interval.Start)
		desired := alloc.Assignments[interval.Copy]
		at := -1
		for i, candidate := range free {
			if slices.Contains(interval.Avoid, candidate) {
				continue
			}
			if at == -1 || candidate == desired {
				at = i
			}
		}
		if at >= 0 {
			reg := free[at]
			free = slices.Delete(free, at, at+1)
			alloc.Assignments[interval.Reg] = reg
			active = append(active, interval)
			continue
		}
		spillAt := -1
		for i, held := range active {
			if held.End > interval.End && (spillAt < 0 || held.End > active[spillAt].End) &&
				!slices.Contains(interval.Avoid, alloc.Assignments[held.Reg]) {
				spillAt = i
			}
		}
		if spillAt >= 0 {
			victim := active[spillAt]
			reg := alloc.Assignments[victim.Reg]
			delete(alloc.Assignments, victim.Reg)
			spilled[victim.Reg] = true
			alloc.Assignments[interval.Reg] = reg
			active[spillAt] = interval
		} else {
			spilled[interval.Reg] = true
		}
	}
	var ends []int
	for _, interval := range sortedIntervals {
		if !spilled[interval.Reg] {
			continue
		}
		slot := 0
		for slot < len(ends) && ends[slot] >= interval.Start {
			slot++
		}
		if slot == len(ends) {
			ends = append(ends, interval.End)
		} else {
			ends[slot] = interval.End
		}
		alloc.Spills[interval.Reg] = slot
	}
	return alloc, nil
}

func LinuxX64CallerSaved() []PhysReg {
	return []PhysReg{"rax", "rcx", "rdx", "rsi", "rdi", "r8", "r9", "r10", "r11"}
}

func Win64CallerSaved() []PhysReg {
	return []PhysReg{"rax", "rcx", "rdx", "r8", "r9", "r10", "r11"}
}

type CallABIInfo struct {
	Name        string
	Clobbers    []PhysReg
	MaxArgSlots int
	MaxRetSlots int
}

func SysVCallABIInfo() CallABIInfo {
	return CallABIInfo{
		Name:        "sysv",
		Clobbers:    LinuxX64CallerSaved(),
		MaxArgSlots: 6,
		MaxRetSlots: 2,
	}
}

func Win64CallABIInfo() CallABIInfo {
	return CallABIInfo{
		Name:        "win64",
		Clobbers:    Win64CallerSaved(),
		MaxArgSlots: 4,
		MaxRetSlots: 1,
	}
}

func SumToLoopFunction() Function {
	n := VReg("n")
	i := VReg("i")
	total := VReg("total")
	cmp := VReg("cmp")
	return Function{
		Name:   "sum_to",
		Target: "linux-x64",
		Params: []VReg{n},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{Op: OpMov, Defs: []VReg{i}, Imm: 0, Note: "i = 0"},
					{Op: OpMov, Defs: []VReg{total}, Imm: 0, Note: "total = 0"},
					{Op: OpBranch, Target: "loop"},
				},
				Successors: []string{"loop"},
			},
			{
				Name: "loop",
				Instrs: []Instr{
					{Op: OpCmp, Defs: []VReg{cmp}, Uses: []VReg{i, n}, Note: "i < n"},
					{Op: OpBranchIf, Uses: []VReg{cmp}, Target: "exit"},
					{
						Op:   OpAdd,
						Defs: []VReg{total},
						Uses: []VReg{total, i},
						Note: "total += i",
					},
					{Op: OpInc, Defs: []VReg{i}, Uses: []VReg{i}, Note: "i++"},
					{Op: OpBranch, Target: "loop"},
				},
				Successors: []string{"loop", "exit"},
			},
			{
				Name: "exit",
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{total}},
				},
			},
		},
	}
}

func FormatFunction(fn Function) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s target:%s", fn.Name, fn.Target)
	if len(fn.Params) > 0 {
		fmt.Fprintf(&b, " params:%s", joinRegs(fn.Params))
	}
	fmt.Fprintln(&b)
	for _, block := range fn.Blocks {
		fmt.Fprintf(&b, "%s:\n", block.Name)
		for _, instr := range block.Instrs {
			fmt.Fprintf(&b, "  %s", instr.Op)
			if instr.Call != "" {
				fmt.Fprintf(&b, " %s", instr.Call)
			}
			if len(instr.Defs) > 0 {
				fmt.Fprintf(&b, " defs:%s", joinRegs(instr.Defs))
			}
			if len(instr.Uses) > 0 {
				fmt.Fprintf(&b, " uses:%s", joinRegs(instr.Uses))
			}
			if instr.Target != "" {
				fmt.Fprintf(&b, " -> %s", instr.Target)
			}
			if instr.ABI != "" {
				fmt.Fprintf(&b, " abi:%s", instr.ABI)
			}
			if len(instr.Clobbers) > 0 {
				fmt.Fprintf(&b, " clobbers:%s", joinPhysRegs(instr.Clobbers))
			}
			if instr.Note != "" {
				fmt.Fprintf(&b, " ; %s", instr.Note)
			}
			fmt.Fprintln(&b)
		}
	}
	return b.String()
}

func FormatProgram(prog Program) string {
	var b strings.Builder
	fmt.Fprintln(&b, "program machine_ir")
	for i, fn := range prog.Functions {
		if i > 0 {
			fmt.Fprintln(&b)
		}
		b.WriteString(FormatFunction(fn))
	}
	return b.String()
}

func setToSortedRegs(set map[VReg]bool) []VReg {
	out := make([]VReg, 0, len(set))
	for reg := range set {
		out = append(out, reg)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func regsToSet(regs []VReg) map[VReg]bool {
	out := map[VReg]bool{}
	for _, reg := range regs {
		out[reg] = true
	}
	return out
}

func containsReg(regs []VReg, want VReg) bool {
	for _, reg := range regs {
		if reg == want {
			return true
		}
	}
	return false
}

func sameRegs(a, b []VReg) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func joinRegs(regs []VReg) string {
	parts := make([]string, len(regs))
	for i, reg := range regs {
		parts[i] = string(reg)
	}
	return strings.Join(parts, ",")
}

func joinPhysRegs(regs []PhysReg) string {
	parts := make([]string, len(regs))
	for i, reg := range regs {
		parts[i] = string(reg)
	}
	return strings.Join(parts, ",")
}

func functionVRegs(fn Function) map[VReg]bool {
	out := map[VReg]bool{}
	for _, param := range fn.Params {
		if param != "" {
			out[param] = true
		}
	}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			for _, reg := range instr.Defs {
				if reg != "" {
					out[reg] = true
				}
			}
			for _, reg := range instr.Uses {
				if reg != "" {
					out[reg] = true
				}
			}
		}
	}
	return out
}

func intervalsOverlap(a Interval, b Interval) bool {
	return a.Start <= b.End && b.Start <= a.End
}

// ---- scalar.go ----

func ScalarIntFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	return ScalarIntFunctionFromStackIRWithCallABI(fn, SysVCallABIInfo())
}

func ScalarIntFunctionFromStackIRWithCallABI(
	fn ir.IRFunc,
	callABI CallABIInfo,
) (Function, bool, error) {
	if fn.ReturnSlots != 1 || fn.ParamSlots < 0 || fn.LocalSlots < fn.ParamSlots {
		return Function{}, false, nil
	}
	if err := validateCallABIInfo(callABI); err != nil {
		return Function{}, true, err
	}
	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	tempID := 0
	temp := func() VReg {
		reg := VReg(fmt.Sprintf("t%d", tempID))
		tempID++
		return reg
	}
	params := make([]VReg, fn.ParamSlots)
	for i := range params {
		params[i] = local(i)
	}
	stack := []VReg{}
	instrs := []Instr{}
	pop := func(kind ir.IRInstrKind) (VReg, error) {
		if len(stack) == 0 {
			return "", fmt.Errorf(
				"machine scalar lowering: %s stack underflow at %s",
				fn.Name,
				scalarIRKindName(kind),
			)
		}
		reg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return reg, nil
	}
	push := func(reg VReg) {
		stack = append(stack, reg)
	}
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRConstI32:
			dst := temp()
			instrs = append(
				instrs,
				Instr{Op: OpMov, Defs: []VReg{dst}, Imm: int64(instr.Imm)},
			)
			push(dst)
		case ir.IRLoadLocal:
			if instr.Local < 0 || instr.Local >= fn.LocalSlots {
				return Function{}, true, fmt.Errorf(
					"machine scalar lowering: %s local %d out of bounds",
					fn.Name,
					instr.Local,
				)
			}
			push(local(instr.Local))
		case ir.IRStoreLocal:
			if instr.Local < 0 || instr.Local >= fn.LocalSlots {
				return Function{}, true, fmt.Errorf(
					"machine scalar lowering: %s local %d out of bounds",
					fn.Name,
					instr.Local,
				)
			}
			src, err := pop(instr.Kind)
			if err != nil {
				return Function{}, true, err
			}
			instrs = append(
				instrs,
				Instr{Op: OpMov, Defs: []VReg{local(instr.Local)}, Uses: []VReg{src}},
			)
		case ir.IRAddI32,
			ir.IRSubI32,
			ir.IRMulI32,
			ir.IRDivI32,
			ir.IRModI32,
			ir.IRCmpEqI32,
			ir.IRCmpLtI32,
			ir.IRCmpGtI32,
			ir.IRCmpGeI32,
			ir.IRCmpLeI32,
			ir.IRCmpNeI32:
			right, err := pop(instr.Kind)
			if err != nil {
				return Function{}, true, err
			}
			left, err := pop(instr.Kind)
			if err != nil {
				return Function{}, true, err
			}
			dst := temp()
			instrs = append(
				instrs,
				Instr{
					Op:   scalarMachineOpcode(instr.Kind),
					Defs: []VReg{dst},
					Uses: []VReg{left, right},
				},
			)
			push(dst)
		case ir.IRNegI32:
			src, err := pop(instr.Kind)
			if err != nil {
				return Function{}, true, err
			}
			dst := temp()
			instrs = append(
				instrs,
				Instr{
					Op:   OpSub,
					Defs: []VReg{dst},
					Uses: []VReg{VReg("zero"), src},
					Note: "neg",
				},
			)
			instrs = append(
				[]Instr{{Op: OpMov, Defs: []VReg{VReg("zero")}, Imm: 0}},
				instrs...)
			push(dst)
		case ir.IRCall:
			if instr.Name == "" || instr.ArgSlots < 0 || instr.RetSlots < 0 {
				return Function{}, false, nil
			}
			if instr.RetSlots > 1 {
				return Function{}, false, nil
			}
			if instr.ArgSlots > callABI.MaxArgSlots ||
				instr.RetSlots > callABI.MaxRetSlots {
				return Function{}, false, nil
			}
			args := make([]VReg, instr.ArgSlots)
			for i := instr.ArgSlots - 1; i >= 0; i-- {
				arg, err := pop(instr.Kind)
				if err != nil {
					return Function{}, true, err
				}
				args[i] = arg
			}
			call := Instr{
				Op:       OpCall,
				Uses:     args,
				Call:     instr.Name,
				ABI:      callABI.Name,
				Clobbers: append([]PhysReg(nil), callABI.Clobbers...),
			}
			if instr.RetSlots == 1 {
				dst := temp()
				call.Defs = []VReg{dst}
				push(dst)
			}
			instrs = append(instrs, call)
		case ir.IRReturn:
			ret, err := pop(instr.Kind)
			if err != nil {
				return Function{}, true, err
			}
			if len(stack) != 0 {
				return Function{}, true, fmt.Errorf(
					"machine scalar lowering: %s return leaves %d extra stack values",
					fn.Name,
					len(stack),
				)
			}
			instrs = append(instrs, Instr{Op: OpReturn, Uses: []VReg{ret}})
		default:
			return Function{}, false, nil
		}
	}
	if len(instrs) == 0 || instrs[len(instrs)-1].Op != OpReturn {
		return Function{}, false, nil
	}
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int",
		Params: params,
		Blocks: []Block{{
			Name:   "entry",
			Instrs: instrs,
		}},
	}
	if err := VerifyFunction(out); err != nil {
		return Function{}, true, err
	}
	return out, true, nil
}

func validateCallABIInfo(info CallABIInfo) error {
	if info.Name == "" {
		return fmt.Errorf("machine scalar lowering: call ABI name is empty")
	}
	if len(info.Clobbers) == 0 {
		return fmt.Errorf(
			"machine scalar lowering: call ABI %q has no caller-saved clobbers",
			info.Name,
		)
	}
	if info.MaxArgSlots < 0 || info.MaxRetSlots < 0 {
		return fmt.Errorf(
			"machine scalar lowering: call ABI %q has negative slot limits",
			info.Name,
		)
	}
	return nil
}

func scalarMachineOpcode(kind ir.IRInstrKind) Opcode {
	switch kind {
	case ir.IRAddI32:
		return OpAdd
	case ir.IRSubI32:
		return OpSub
	case ir.IRMulI32:
		return OpMul
	case ir.IRDivI32:
		return OpDiv
	case ir.IRModI32:
		return OpMod
	case ir.IRCmpEqI32,
		ir.IRCmpLtI32,
		ir.IRCmpGtI32,
		ir.IRCmpGeI32,
		ir.IRCmpLeI32,
		ir.IRCmpNeI32:
		return OpCmp
	default:
		return ""
	}
}

func scalarIRKindName(kind ir.IRInstrKind) string {
	return fmt.Sprintf("ir.%d", kind)
}

// ---- scalar_affine_loop.go ----

type ScalarIntAffineLoopPlan struct {
	Function   Function
	ParamLocal int
	IndexLocal int
	TotalLocal int
	Scale      int32
	Bias       int32
	StartLabel int
	EndLabel   int
}

func ScalarIntAffineLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntAffineLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntAffineLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntAffineLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 25 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	totalLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if !isLoad(in[9], totalLocal) || !isLoad(in[10], indexLocal) ||
		in[11].Kind != ir.IRConstI32 ||
		in[12].Kind != ir.IRMulI32 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if in[13].Kind != ir.IRConstI32 || in[14].Kind != ir.IRAddI32 ||
		in[15].Kind != ir.IRAddI32 ||
		!isStore(in[16], totalLocal) {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	scale := in[11].Imm
	bias := in[13].Imm
	if !validScalarAffineConstant(scale) || !validScalarAffineConstant(bias) {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if !isLoad(in[17], indexLocal) || in[18].Kind != ir.IRConstI32 || in[18].Imm != 1 ||
		in[19].Kind != ir.IRAddI32 ||
		!isStore(in[20], indexLocal) {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if in[21].Kind != ir.IRJmp || in[21].Label != startLabel ||
		in[22].Kind != ir.IRLabel ||
		in[22].Label != endLabel ||
		!isLoad(in[23], totalLocal) ||
		in[24].Kind != ir.IRReturn {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	scaleReg := VReg("t1")
	biasReg := VReg("t2")
	scaled := VReg("t3")
	affine := VReg("t4")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-affine-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(totalLocal)},
						Imm:  0,
						Note: "loop total = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{scaleReg},
						Imm:  int64(scale),
						Note: "affine scale",
					},
					{
						Op:   OpMov,
						Defs: []VReg{biasReg},
						Imm:  int64(bias),
						Note: "affine bias",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpMul,
						Defs: []VReg{scaled},
						Uses: []VReg{local(indexLocal), scaleReg},
						Note: "index * scale",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{affine},
						Uses: []VReg{scaled, biasReg},
						Note: "index * scale + bias",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), affine},
						Note: "total += index * scale + bias",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	return ScalarIntAffineLoopPlan{
		Function:   out,
		ParamLocal: 0,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		Scale:      scale,
		Bias:       bias,
		StartLabel: startLabel,
		EndLabel:   endLabel,
	}, true, nil
}

func validScalarAffineConstant(value int32) bool {
	return value >= 1 && value <= 127
}

// ScalarIntCallLoopFunctionFromStackIR describes the bounded example in the
// legacy optimizer report. Native code generation uses the executable SSA CFG.
func ScalarIntCallLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	callABI := SysVCallABIInfo()
	if fn.ReturnSlots != 1 {
		return Function{}, false, nil
	}
	if !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 || len(fn.Instrs) != 22 {
		return Function{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return Function{}, false, nil
	}
	indexLocal := in[1].Local
	totalLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return Function{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return Function{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return Function{}, false, nil
	}
	if !isLoad(in[9], totalLocal) || !isLoad(in[10], indexLocal) {
		return Function{}, false, nil
	}
	if in[11].Kind != ir.IRCall || in[11].Name == "" || in[11].ArgSlots != 1 ||
		in[11].RetSlots != 1 {
		return Function{}, false, nil
	}
	if callABI.MaxArgSlots < int(in[11].ArgSlots) ||
		callABI.MaxRetSlots < int(in[11].RetSlots) {
		return Function{}, false, nil
	}
	if in[12].Kind != ir.IRAddI32 || !isStore(in[13], totalLocal) {
		return Function{}, false, nil
	}
	if !isLoad(in[14], indexLocal) || in[15].Kind != ir.IRConstI32 || in[15].Imm != 1 ||
		in[16].Kind != ir.IRAddI32 ||
		!isStore(in[17], indexLocal) {
		return Function{}, false, nil
	}
	if in[18].Kind != ir.IRJmp || in[18].Label != startLabel ||
		in[19].Kind != ir.IRLabel ||
		in[19].Label != endLabel ||
		!isLoad(in[20], totalLocal) ||
		in[21].Kind != ir.IRReturn {
		return Function{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return Function{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return Function{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return Function{}, false, nil
	}
	loc := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	index, total, bound := loc(indexLocal), loc(totalLocal), loc(0)
	cmp, result := VReg("cmp"), VReg("call_result")
	loop, exit := scalarLoopLabelName(startLabel), scalarLoopLabelName(endLabel)
	out := Function{
		Name: fn.Name, Target: "scalar-int-call-loop", Params: []VReg{bound},
		Blocks: []Block{
			{Name: "entry", Successors: []string{loop}, Instrs: []Instr{
				{Op: OpMov, Defs: []VReg{index}},
				{Op: OpMov, Defs: []VReg{total}},
				{Op: OpBranch, Target: loop},
			}},
			{Name: loop, Successors: []string{exit, loop}, Instrs: []Instr{
				{Op: OpCmp, Defs: []VReg{cmp}, Uses: []VReg{index, bound}},
				{Op: OpBranchIf, Uses: []VReg{cmp}, Target: exit, Note: "if_zero"},
				{Op: OpCall, Defs: []VReg{result}, Uses: []VReg{index}, Call: in[11].Name,
					ABI: callABI.Name, Clobbers: callABI.Clobbers},
				{Op: OpAdd, Defs: []VReg{total}, Uses: []VReg{total, result}},
				{Op: OpInc, Defs: []VReg{index}, Uses: []VReg{index}},
				{Op: OpBranch, Target: loop},
			}},
			{Name: exit, Instrs: []Instr{{Op: OpReturn, Uses: []VReg{total}}}},
		},
	}
	return out, true, VerifyFunction(out)
}

// ---- scalar_countdown_loop.go ----

type ScalarIntCountdownLoopPlan struct {
	Function       Function
	CountdownLocal int
	TotalLocal     int
	StartLabel     int
	EndLabel       int
}

func ScalarIntCountdownLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntCountdownLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntCountdownLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntCountdownLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 2 {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 19 {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	totalLocal := in[1].Local
	startLabel := in[2].Label
	if in[2].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if !isLoad(in[3], 0) || in[4].Kind != ir.IRConstI32 || in[4].Imm != 0 ||
		in[5].Kind != ir.IRCmpGtI32 ||
		in[6].Kind != ir.IRJmpIfZero {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	endLabel := in[6].Label
	if endLabel < 0 {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if !isLoad(in[7], totalLocal) || !isLoad(in[8], 0) || in[9].Kind != ir.IRAddI32 ||
		!isStore(in[10], totalLocal) {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if !isLoad(in[11], 0) || in[12].Kind != ir.IRConstI32 || in[12].Imm != 1 ||
		in[13].Kind != ir.IRSubI32 ||
		!isStore(in[14], 0) {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if in[15].Kind != ir.IRJmp || in[15].Label != startLabel ||
		in[16].Kind != ir.IRLabel ||
		in[16].Label != endLabel ||
		!isLoad(in[17], totalLocal) ||
		in[18].Kind != ir.IRReturn {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntCountdownLoopPlan{}, true, err
	}
	if totalLocal == 0 {
		return ScalarIntCountdownLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	zero := VReg("t1")
	one := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-countdown-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(totalLocal)},
						Imm:  0,
						Note: "loop total = 0",
					},
					{Op: OpMov, Defs: []VReg{zero}, Imm: 0, Note: "zero"},
					{Op: OpMov, Defs: []VReg{one}, Imm: 1, Note: "one"},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(0), zero},
						Note: "n > 0",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), local(0)},
						Note: "total += n",
					},
					{
						Op:   OpSub,
						Defs: []VReg{local(0)},
						Uses: []VReg{local(0), one},
						Note: "n--",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntCountdownLoopPlan{}, true, err
	}
	return ScalarIntCountdownLoopPlan{
		Function:       out,
		CountdownLocal: 0,
		TotalLocal:     totalLocal,
		StartLabel:     startLabel,
		EndLabel:       endLabel,
	}, true, nil
}

// ---- scalar_loop.go ----

type ScalarIntLoopPlan struct {
	Function   Function
	ParamLocal int
	IndexLocal int
	TotalLocal int
	Step       int32
	StartLabel int
	EndLabel   int
}

func ScalarIntLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntLoopPlanFromStackIR(fn ir.IRFunc) (ScalarIntLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 21 {
		return ScalarIntLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return ScalarIntLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	totalLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarIntLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarIntLoopPlan{}, false, nil
	}
	if !isLoad(in[9], totalLocal) || !isLoad(in[10], indexLocal) ||
		in[11].Kind != ir.IRAddI32 ||
		!isStore(in[12], totalLocal) {
		return ScalarIntLoopPlan{}, false, nil
	}
	if !isLoad(in[13], indexLocal) || in[14].Kind != ir.IRConstI32 ||
		in[15].Kind != ir.IRAddI32 ||
		!isStore(in[16], indexLocal) {
		return ScalarIntLoopPlan{}, false, nil
	}
	step := in[14].Imm
	if !validScalarLoopStep(step) {
		return ScalarIntLoopPlan{}, false, nil
	}
	if in[17].Kind != ir.IRJmp || in[17].Label != startLabel ||
		in[18].Kind != ir.IRLabel ||
		in[18].Label != endLabel ||
		!isLoad(in[19], totalLocal) ||
		in[20].Kind != ir.IRReturn {
		return ScalarIntLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntLoopPlan{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return ScalarIntLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	stepReg := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	entryInstrs := []Instr{
		{Op: OpMov, Defs: []VReg{local(indexLocal)}, Imm: 0, Note: "loop index = 0"},
		{Op: OpMov, Defs: []VReg{local(totalLocal)}, Imm: 0, Note: "loop total = 0"},
	}
	if step != 1 {
		entryInstrs = append(
			entryInstrs,
			Instr{
				Op:   OpMov,
				Defs: []VReg{stepReg},
				Imm:  int64(step),
				Note: "loop step",
			},
		)
	}
	entryInstrs = append(entryInstrs, Instr{Op: OpBranch, Target: loopName})
	advanceInstr := Instr{
		Op:   OpInc,
		Defs: []VReg{local(indexLocal)},
		Uses: []VReg{local(indexLocal)},
		Note: "index++",
	}
	if step != 1 {
		advanceInstr = Instr{
			Op:   OpAdd,
			Defs: []VReg{local(indexLocal)},
			Uses: []VReg{local(indexLocal), stepReg},
			Note: "index += step",
		}
	}
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name:       "entry",
				Instrs:     entryInstrs,
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), local(indexLocal)},
						Note: "total += index",
					},
					advanceInstr,
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntLoopPlan{}, true, err
	}
	return ScalarIntLoopPlan{
		Function:   out,
		ParamLocal: 0,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		Step:       step,
		StartLabel: startLabel,
		EndLabel:   endLabel,
	}, true, nil
}

func validScalarLoopStep(step int32) bool {
	return step >= 1 && step <= 127
}

func scalarLoopLabelName(label int) string {
	return fmt.Sprintf("label%d", label)
}

func isConstStore(c ir.IRInstr, s ir.IRInstr, imm int32) bool {
	return c.Kind == ir.IRConstI32 && c.Imm == imm && s.Kind == ir.IRStoreLocal
}

func isLoad(instr ir.IRInstr, local int) bool {
	return instr.Kind == ir.IRLoadLocal && instr.Local == local
}

func isStore(instr ir.IRInstr, local int) bool {
	return instr.Kind == ir.IRStoreLocal && instr.Local == local
}

func validateScalarLoopLocal(fn ir.IRFunc, local int, name string) error {
	if local < 0 || local >= fn.LocalSlots {
		return fmt.Errorf(
			"machine scalar loop lowering: %s %s local %d out of bounds",
			fn.Name,
			name,
			local,
		)
	}
	return nil
}

// ---- scalar_max_loop.go ----

type ScalarIntMaxLoopPlan struct {
	Function   Function
	ParamLocal int
	MaxLocal   int
	IndexLocal int
	StartLabel int
	KeepLabel  int
	EndLabel   int
}

func ScalarIntMaxLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntMaxLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntMaxLoopPlanFromStackIR(fn ir.IRFunc) (ScalarIntMaxLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 24 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	maxLocal := in[1].Local
	indexLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if !isLoad(in[9], indexLocal) || !isLoad(in[10], maxLocal) ||
		in[11].Kind != ir.IRCmpGtI32 ||
		in[12].Kind != ir.IRJmpIfZero {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	keepLabel := in[12].Label
	if keepLabel < 0 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if !isLoad(in[13], indexLocal) || !isStore(in[14], maxLocal) {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if in[15].Kind != ir.IRLabel || in[15].Label != keepLabel {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if !isLoad(in[16], indexLocal) || in[17].Kind != ir.IRConstI32 || in[17].Imm != 1 ||
		in[18].Kind != ir.IRAddI32 ||
		!isStore(in[19], indexLocal) {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if in[20].Kind != ir.IRJmp || in[20].Label != startLabel ||
		in[21].Kind != ir.IRLabel ||
		in[21].Label != endLabel ||
		!isLoad(in[22], maxLocal) ||
		in[23].Kind != ir.IRReturn {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, maxLocal, "max"); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	if maxLocal == indexLocal || maxLocal == 0 || indexLocal == 0 ||
		startLabel == keepLabel ||
		startLabel == endLabel ||
		keepLabel == endLabel {
		return ScalarIntMaxLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	loopCmp := VReg("t0")
	maxCmp := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	keepName := scalarLoopLabelName(keepLabel)
	exitName := scalarLoopLabelName(endLabel)
	updateName := "update"
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-max-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(maxLocal)},
						Imm:  0,
						Note: "loop max = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{loopCmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{loopCmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpCmp,
						Defs: []VReg{maxCmp},
						Uses: []VReg{local(indexLocal), local(maxLocal)},
						Note: "index > max",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{maxCmp},
						Target: keepName,
						Note:   "if_zero",
					},
					{Op: OpBranch, Target: updateName},
				},
				Successors: []string{exitName, keepName, updateName},
			},
			{
				Name: updateName,
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(maxLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "max = index",
					},
					{Op: OpBranch, Target: keepName},
				},
				Successors: []string{keepName},
			},
			{
				Name: keepName,
				Instrs: []Instr{
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(maxLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	return ScalarIntMaxLoopPlan{
		Function:   out,
		ParamLocal: 0,
		MaxLocal:   maxLocal,
		IndexLocal: indexLocal,
		StartLabel: startLabel,
		KeepLabel:  keepLabel,
		EndLabel:   endLabel,
	}, true, nil
}

// ---- scalar_product_loop.go ----

type ScalarIntProductLoopPlan struct {
	Function     Function
	ParamLocal   int
	IndexLocal   int
	ProductLocal int
	StartLabel   int
	EndLabel     int
}

func ScalarIntProductLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntProductLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntProductLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntProductLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 23 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 1) {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	productLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if !isLoad(in[9], productLocal) || !isLoad(in[10], indexLocal) ||
		in[11].Kind != ir.IRConstI32 ||
		in[11].Imm != 1 ||
		in[12].Kind != ir.IRAddI32 ||
		in[13].Kind != ir.IRMulI32 ||
		!isStore(in[14], productLocal) {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if !isLoad(in[15], indexLocal) || in[16].Kind != ir.IRConstI32 || in[16].Imm != 1 ||
		in[17].Kind != ir.IRAddI32 ||
		!isStore(in[18], indexLocal) {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if in[19].Kind != ir.IRJmp || in[19].Label != startLabel ||
		in[20].Kind != ir.IRLabel ||
		in[20].Label != endLabel ||
		!isLoad(in[21], productLocal) ||
		in[22].Kind != ir.IRReturn {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, productLocal, "product"); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	if indexLocal == productLocal || indexLocal == 0 || productLocal == 0 {
		return ScalarIntProductLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	one := VReg("t1")
	factor := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-product-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(productLocal)},
						Imm:  1,
						Note: "loop product = 1",
					},
					{Op: OpMov, Defs: []VReg{one}, Imm: 1, Note: "one"},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{factor},
						Uses: []VReg{local(indexLocal), one},
						Note: "index + 1",
					},
					{
						Op:   OpMul,
						Defs: []VReg{local(productLocal)},
						Uses: []VReg{local(productLocal), factor},
						Note: "product *= index + 1",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(productLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	return ScalarIntProductLoopPlan{
		Function:     out,
		ParamLocal:   0,
		IndexLocal:   indexLocal,
		ProductLocal: productLocal,
		StartLabel:   startLabel,
		EndLabel:     endLabel,
	}, true, nil
}

// ---- scalar_slice_sum.go ----

type ScalarI32SliceSumLoopPlan struct {
	Function   Function
	BaseLocal  int
	LenLocal   int
	IndexLocal int
	TotalLocal int
	Step       int32
	StartLabel int
	EndLabel   int
	ProofID    string
}

func ScalarI32SliceSumLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarI32SliceSumLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarI32SliceSumLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarI32SliceSumLoopPlan, bool, error) {
	sourceBase, validCallABI := logicalSourceLocalBaseForCallABIV3(fn)
	if fn.ReturnSlots != 1 || !validCallABI ||
		!hasLogicalParamSlotsForCallABIV3(fn, 2) || fn.LocalSlots < sourceBase+4 {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 24 {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	totalLocal := in[1].Local
	indexLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], sourceBase+1) ||
		in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if !isLoad(in[9], totalLocal) || !isLoad(in[10], sourceBase) ||
		!isLoad(in[11], sourceBase+1) ||
		!isLoad(in[12], indexLocal) {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if in[13].Kind != ir.IRIndexLoadI32Unchecked ||
		!strings.HasPrefix(in[13].ProofID, "proof:while:") {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if in[14].Kind != ir.IRAddI32 || !isStore(in[15], totalLocal) {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if !isLoad(in[16], indexLocal) || in[17].Kind != ir.IRConstI32 ||
		in[18].Kind != ir.IRAddI32 ||
		!isStore(in[19], indexLocal) {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	step := in[17].Imm
	if !validScalarLoopStep(step) {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if in[20].Kind != ir.IRJmp || in[20].Label != startLabel ||
		in[21].Kind != ir.IRLabel ||
		in[21].Label != endLabel ||
		!isLoad(in[22], totalLocal) ||
		in[23].Kind != ir.IRReturn {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	if totalLocal == indexLocal || totalLocal < fn.ParamSlots ||
		indexLocal < fn.ParamSlots {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	elem := VReg("t1")
	stepReg := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	entryInstrs := []Instr{
		{Op: OpMov, Defs: []VReg{local(totalLocal)}, Imm: 0, Note: "total = 0"},
		{Op: OpMov, Defs: []VReg{local(indexLocal)}, Imm: 0, Note: "index = 0"},
	}
	if step != 1 {
		entryInstrs = append(
			entryInstrs,
			Instr{
				Op:   OpMov,
				Defs: []VReg{stepReg},
				Imm:  int64(step),
				Note: "loop step",
			},
		)
	}
	entryInstrs = append(entryInstrs, Instr{Op: OpBranch, Target: loopName})
	advanceInstr := Instr{
		Op:   OpInc,
		Defs: []VReg{local(indexLocal)},
		Uses: []VReg{local(indexLocal)},
		Note: "index++",
	}
	if step != 1 {
		advanceInstr = Instr{
			Op:   OpAdd,
			Defs: []VReg{local(indexLocal)},
			Uses: []VReg{local(indexLocal), stepReg},
			Note: "index += step",
		}
	}
	out := Function{
		Name:   fn.Name,
		Target: "scalar-i32-slice-sum",
		Params: []VReg{local(sourceBase), local(sourceBase + 1)},
		Blocks: []Block{
			{
				Name:       "entry",
				Instrs:     entryInstrs,
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(sourceBase + 1)},
						Note: "index < len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpIndexLoad,
						Defs: []VReg{elem},
						Uses: []VReg{
							local(sourceBase),
							local(sourceBase + 1),
							local(indexLocal),
						},
						Note: in[13].ProofID,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), elem},
						Note: "total += xs[index]",
					},
					advanceInstr,
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	return ScalarI32SliceSumLoopPlan{
		Function:   out,
		BaseLocal:  sourceBase,
		LenLocal:   sourceBase + 1,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		Step:       step,
		StartLabel: startLabel,
		EndLabel:   endLabel,
		ProofID:    in[13].ProofID,
	}, true, nil
}

// ---- scalar_sum_squares_loop.go ----

type ScalarIntSumSquaresLoopPlan struct {
	Function   Function
	ParamLocal int
	IndexLocal int
	TotalLocal int
	StartLabel int
	EndLabel   int
}

func ScalarIntSumSquaresLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntSumSquaresLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntSumSquaresLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntSumSquaresLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 23 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) || !isConstStore(in[2], in[3], 0) {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	totalLocal := in[3].Local
	startLabel := in[4].Label
	if in[4].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if !isLoad(in[5], indexLocal) || !isLoad(in[6], 0) || in[7].Kind != ir.IRCmpLtI32 ||
		in[8].Kind != ir.IRJmpIfZero {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	endLabel := in[8].Label
	if endLabel < 0 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if !isLoad(in[9], totalLocal) || !isLoad(in[10], indexLocal) ||
		!isLoad(in[11], indexLocal) ||
		in[12].Kind != ir.IRMulI32 ||
		in[13].Kind != ir.IRAddI32 ||
		!isStore(in[14], totalLocal) {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if !isLoad(in[15], indexLocal) || in[16].Kind != ir.IRConstI32 || in[16].Imm != 1 ||
		in[17].Kind != ir.IRAddI32 ||
		!isStore(in[18], indexLocal) {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if in[19].Kind != ir.IRJmp || in[19].Label != startLabel ||
		in[20].Kind != ir.IRLabel ||
		in[20].Label != endLabel ||
		!isLoad(in[21], totalLocal) ||
		in[22].Kind != ir.IRReturn {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	square := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-sum-squares-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(totalLocal)},
						Imm:  0,
						Note: "loop total = 0",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpMul,
						Defs: []VReg{square},
						Uses: []VReg{local(indexLocal), local(indexLocal)},
						Note: "index * index",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), square},
						Note: "total += index * index",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	return ScalarIntSumSquaresLoopPlan{
		Function:   out,
		ParamLocal: 0,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		StartLabel: startLabel,
		EndLabel:   endLabel,
	}, true, nil
}

// ---- vector_copy_u8.go ----

type ScalarU8CopyLoopPlan struct {
	Function     Function
	DstBaseLocal int
	SrcBaseLocal int
	LenLocal     int
	IndexLocal   int
	StartLabel   int
	EndLabel     int
	ProofID      string
}

type VectorU8x16CopyLoopPlan struct {
	Function           Function
	ScalarPlan         ScalarU8CopyLoopPlan
	LaneCount          int
	SafeUnaligned      bool
	TailHandling       string
	ScalarFallback     string
	NoAliasRequirement string
	ProofID            string
}

func ScalarU8CopyLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarU8CopyLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarU8CopyLoopPlanFromStackIR(fn ir.IRFunc) (ScalarU8CopyLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 3) || fn.LocalSlots < 4 {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 23 {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	startLabel := in[2].Label
	if in[2].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if !isLoad(in[3], indexLocal) || !isLoad(in[4], 2) || in[5].Kind != ir.IRCmpLtI32 ||
		in[6].Kind != ir.IRJmpIfZero {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	endLabel := in[6].Label
	if endLabel < 0 {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if !isLoad(in[7], 0) || !isLoad(in[8], 2) || !isLoad(in[9], indexLocal) ||
		!isLoad(in[10], 1) || !isLoad(in[11], 2) || !isLoad(in[12], indexLocal) {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if in[13].Kind != ir.IRIndexLoadU8Unchecked ||
		!strings.HasPrefix(in[13].ProofID, "proof:copy-loop:") {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if in[14].Kind != ir.IRIndexStoreU8 {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if !isLoad(in[15], indexLocal) || in[16].Kind != ir.IRConstI32 || in[16].Imm != 1 ||
		in[17].Kind != ir.IRAddI32 ||
		!isStore(in[18], indexLocal) {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if in[19].Kind != ir.IRJmp || in[19].Label != startLabel ||
		in[20].Kind != ir.IRLabel ||
		in[20].Label != endLabel ||
		in[21].Kind != ir.IRConstI32 ||
		in[21].Imm != 0 ||
		in[22].Kind != ir.IRReturn {
		return ScalarU8CopyLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarU8CopyLoopPlan{}, true, err
	}
	if indexLocal < fn.ParamSlots {
		return ScalarU8CopyLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	elem := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-u8-copy",
		Params: []VReg{local(0), local(1), local(2)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(2)},
						Note: "index < len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpIndexLoad,
						Defs: []VReg{elem},
						Uses: []VReg{local(1), local(2), local(indexLocal)},
						Note: in[13].ProofID,
					},
					{
						Op:   OpIndexStore,
						Uses: []VReg{local(0), local(2), local(indexLocal), elem},
						Note: in[13].ProofID + "; store uses same range proof",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	out.Blocks[0].Instrs = append(
		[]Instr{{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"}},
		out.Blocks[0].Instrs...)
	if err := VerifyFunction(out); err != nil {
		return ScalarU8CopyLoopPlan{}, true, err
	}
	return ScalarU8CopyLoopPlan{
		Function:     out,
		DstBaseLocal: 0,
		SrcBaseLocal: 1,
		LenLocal:     2,
		IndexLocal:   indexLocal,
		StartLabel:   startLabel,
		EndLabel:     endLabel,
		ProofID:      in[13].ProofID,
	}, true, nil
}

func VectorU8x16CopyLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := VectorU8x16CopyLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func VectorU8x16CopyLoopPlanFromStackIR(
	fn ir.IRFunc,
) (VectorU8x16CopyLoopPlan, bool, error) {
	scalar, ok, err := ScalarU8CopyLoopPlanFromStackIR(fn)
	if err != nil || !ok {
		return VectorU8x16CopyLoopPlan{}, ok, err
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	lane := VReg("vlane")
	cmp := VReg("vcmp")
	vchunk := VReg("vchunk")
	loopName := scalarLoopLabelName(scalar.StartLabel)
	tailName := "vector_tail"
	exitName := scalarLoopLabelName(scalar.EndLabel)
	proofNote := scalar.ProofID + ("; safe unaligned u8x16 copy load/store; source/dest " +
		"disjoint owned copy result")

	out := Function{
		Name:   fn.Name,
		Target: "vector-u8x16-copy-plan",
		Params: []VReg{local(0), local(1), local(2)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.IndexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpMov, Defs: []VReg{lane}, Imm: 16, Note: "u8x16 lane count"},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpVectorCanCopyU8x16,
						Defs: []VReg{cmp},
						Uses: []VReg{local(2), local(scalar.IndexLocal)},
						Note: "index + 16 <= len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: tailName,
						Note:   "if fewer than sixteen bytes remain",
					},
					{
						Op:   OpVectorLoadU8x16Unaligned,
						Defs: []VReg{vchunk},
						Uses: []VReg{local(1), local(2), local(scalar.IndexLocal)},
						Note: proofNote,
					},
					{
						Op: OpVectorStoreU8x16Unaligned,
						Uses: []VReg{
							local(0),
							local(2),
							local(scalar.IndexLocal),
							vchunk,
						},
						Note: proofNote,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(scalar.IndexLocal)},
						Uses: []VReg{local(scalar.IndexLocal), lane},
						Note: "index += 16",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, tailName},
			},
			{
				Name: tailName,
				Instrs: []Instr{
					{
						Op: OpTailScalarU8Copy,
						Uses: []VReg{
							local(0),
							local(1),
							local(2),
							local(scalar.IndexLocal),
						},
						Note: scalar.ProofID + "; scalar tail handles len % 16",
					},
					{Op: OpBranch, Target: exitName},
				},
				Successors: []string{exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	out.Blocks[0].Instrs = append(
		[]Instr{{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"}},
		out.Blocks[0].Instrs...)
	if err := VerifyFunction(out); err != nil {
		return VectorU8x16CopyLoopPlan{}, true, err
	}
	return VectorU8x16CopyLoopPlan{
		Function:           out,
		ScalarPlan:         scalar,
		LaneCount:          16,
		SafeUnaligned:      true,
		TailHandling:       "scalar_tail",
		ScalarFallback:     scalar.Function.Target,
		NoAliasRequirement: "required_source_dest_disjoint_owned_copy_result",
		ProofID:            scalar.ProofID,
	}, true, nil
}

// ---- vector_map_i32.go ----

type ScalarI32MapAddConstLoopPlan struct {
	Function   Function
	BaseLocal  int
	LenLocal   int
	IndexLocal int
	TempLocal  int
	Addend     int32
	StartLabel int
	EndLabel   int
	ProofID    string
}

type VectorI32x4MapAddConstPlan struct {
	Function           Function
	ScalarPlan         ScalarI32MapAddConstLoopPlan
	LaneCount          int
	Addend             int32
	SafeUnaligned      bool
	TailHandling       string
	ScalarFallback     string
	NoAliasRequirement string
	ProofID            string
}

func ScalarI32MapAddConstFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarI32MapAddConstPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarI32MapAddConstPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarI32MapAddConstLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 2) || fn.LocalSlots < 4 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if len(fn.Instrs) != 27 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	indexLocal := in[1].Local
	startLabel := in[2].Label
	if in[2].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if !isLoad(in[3], indexLocal) || !isLoad(in[4], 1) || in[5].Kind != ir.IRCmpLtI32 ||
		in[6].Kind != ir.IRJmpIfZero {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	endLabel := in[6].Label
	if endLabel < 0 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if !isLoad(in[7], 0) || !isLoad(in[8], 1) || !isLoad(in[9], indexLocal) {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if in[10].Kind != ir.IRIndexLoadI32Unchecked ||
		!strings.HasPrefix(in[10].ProofID, "proof:map-loop:") {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if in[11].Kind != ir.IRConstI32 || in[12].Kind != ir.IRAddI32 ||
		in[13].Kind != ir.IRStoreLocal {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	addend := in[11].Imm
	if addend != 1 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	tempLocal := in[13].Local
	if !isLoad(in[14], 0) || !isLoad(in[15], 1) || !isLoad(in[16], indexLocal) ||
		!isLoad(in[17], tempLocal) ||
		in[18].Kind != ir.IRIndexStoreI32 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if !isLoad(in[19], indexLocal) || in[20].Kind != ir.IRConstI32 || in[20].Imm != 1 ||
		in[21].Kind != ir.IRAddI32 ||
		!isStore(in[22], indexLocal) {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if in[23].Kind != ir.IRJmp || in[23].Label != startLabel ||
		in[24].Kind != ir.IRLabel ||
		in[24].Label != endLabel ||
		in[25].Kind != ir.IRConstI32 ||
		in[25].Imm != 0 ||
		in[26].Kind != ir.IRReturn {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, tempLocal, "temp"); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	if indexLocal == tempLocal || indexLocal < fn.ParamSlots ||
		tempLocal < fn.ParamSlots {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	cmp := VReg("t0")
	elem := VReg("t1")
	add := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-i32-map-add-const",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"},
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{add},
						Imm:  int64(addend),
						Note: "map addend",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(1)},
						Note: "index < len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpIndexLoad,
						Defs: []VReg{elem},
						Uses: []VReg{local(0), local(1), local(indexLocal)},
						Note: in[10].ProofID,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(tempLocal)},
						Uses: []VReg{elem, add},
						Note: "xs[index] + addend",
					},
					{
						Op: OpIndexStore,
						Uses: []VReg{
							local(0),
							local(1),
							local(indexLocal),
							local(tempLocal),
						},
						Note: in[10].ProofID + "; store uses same range proof",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	return ScalarI32MapAddConstLoopPlan{
		Function:   out,
		BaseLocal:  0,
		LenLocal:   1,
		IndexLocal: indexLocal,
		TempLocal:  tempLocal,
		Addend:     addend,
		StartLabel: startLabel,
		EndLabel:   endLabel,
		ProofID:    in[10].ProofID,
	}, true, nil
}

func VectorI32x4MapAddConstFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := VectorI32x4MapAddConstPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func VectorI32x4MapAddConstPlanFromStackIR(
	fn ir.IRFunc,
) (VectorI32x4MapAddConstPlan, bool, error) {
	scalar, ok, err := ScalarI32MapAddConstPlanFromStackIR(fn)
	if err != nil || !ok {
		return VectorI32x4MapAddConstPlan{}, ok, err
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	lane := VReg("vlane")
	cmp := VReg("vcmp")
	vadd := VReg("vadd")
	vchunk := VReg("vchunk")
	loopName := scalarLoopLabelName(scalar.StartLabel)
	tailName := "vector_tail"
	exitName := scalarLoopLabelName(scalar.EndLabel)
	proofNote := scalar.ProofID + ("; safe unaligned i32x4 map load/store; single mutable " +
		"slice in-place map")

	out := Function{
		Name:   fn.Name,
		Target: "vector-i32x4-map-add-const-plan",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"},
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.IndexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpMov, Defs: []VReg{lane}, Imm: 4, Note: "i32x4 lane count"},
					{
						Op:   OpVectorSplatI32x4,
						Defs: []VReg{vadd},
						Imm:  int64(scalar.Addend),
						Note: "broadcast map addend",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpVectorCanMapI32x4,
						Defs: []VReg{cmp},
						Uses: []VReg{local(1), local(scalar.IndexLocal)},
						Note: "index + 4 <= len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: tailName,
						Note:   "if fewer than four elements remain",
					},
					{
						Op:   OpVectorLoadI32x4Unaligned,
						Defs: []VReg{vchunk},
						Uses: []VReg{local(0), local(1), local(scalar.IndexLocal)},
						Note: proofNote,
					},
					{
						Op:   OpVectorAddI32x4,
						Defs: []VReg{vchunk},
						Uses: []VReg{vchunk, vadd},
						Note: "vector xs[index:index+4] += addend",
					},
					{
						Op: OpVectorStoreI32x4Unaligned,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							vchunk,
						},
						Note: proofNote,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(scalar.IndexLocal)},
						Uses: []VReg{local(scalar.IndexLocal), lane},
						Note: "index += 4",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, tailName},
			},
			{
				Name: tailName,
				Instrs: []Instr{
					{
						Op: OpTailScalarI32Map,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							vadd,
						},
						Note: scalar.ProofID + "; scalar tail handles len % 4",
					},
					{Op: OpBranch, Target: exitName},
				},
				Successors: []string{exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return VectorI32x4MapAddConstPlan{}, true, err
	}
	return VectorI32x4MapAddConstPlan{
		Function:           out,
		ScalarPlan:         scalar,
		LaneCount:          4,
		Addend:             scalar.Addend,
		SafeUnaligned:      true,
		TailHandling:       "scalar_tail",
		ScalarFallback:     scalar.Function.Target,
		NoAliasRequirement: "not_required_single_mutable_slice_in_place",
		ProofID:            scalar.ProofID,
	}, true, nil
}

// ---- vector_memset_u8.go ----

type ScalarU8MemsetZeroPlan struct {
	Function   Function
	BaseLocal  int
	LenLocal   int
	IndexLocal int
	FillValue  int32
	StartLabel int
	EndLabel   int
	ProofID    string
}

type VectorU8x16MemsetZeroPlan struct {
	Function           Function
	ScalarPlan         ScalarU8MemsetZeroPlan
	LaneCount          int
	FillValue          int32
	SafeUnaligned      bool
	TailHandling       string
	ScalarFallback     string
	NoAliasRequirement string
	ProofID            string
}

func ScalarU8MemsetZeroFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarU8MemsetZeroPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarU8MemsetZeroPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarU8MemsetZeroPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 2) || fn.LocalSlots < 3 {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if len(fn.Instrs) != 20 {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	in := fn.Instrs
	if !isConstStore(in[0], in[1], 0) {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	indexLocal := in[1].Local
	startLabel := in[2].Label
	if in[2].Kind != ir.IRLabel || startLabel < 0 {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if !isLoad(in[3], indexLocal) || !isLoad(in[4], 1) || in[5].Kind != ir.IRCmpLtI32 ||
		in[6].Kind != ir.IRJmpIfZero {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	endLabel := in[6].Label
	if endLabel < 0 {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if !isLoad(in[7], 0) || !isLoad(in[8], 1) || !isLoad(in[9], indexLocal) ||
		in[10].Kind != ir.IRConstI32 ||
		in[10].Imm != 0 {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if in[11].Kind != ir.IRIndexStoreU8 ||
		!strings.HasPrefix(in[11].ProofID, "proof:memset-loop:") {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if !isLoad(in[12], indexLocal) || in[13].Kind != ir.IRConstI32 || in[13].Imm != 1 ||
		in[14].Kind != ir.IRAddI32 ||
		!isStore(in[15], indexLocal) {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if in[16].Kind != ir.IRJmp || in[16].Label != startLabel ||
		in[17].Kind != ir.IRLabel ||
		in[17].Label != endLabel ||
		in[18].Kind != ir.IRConstI32 ||
		in[18].Imm != 0 ||
		in[19].Kind != ir.IRReturn {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarU8MemsetZeroPlan{}, true, err
	}
	if indexLocal < fn.ParamSlots {
		return ScalarU8MemsetZeroPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	cmp := VReg("t0")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-u8-memset-zero",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{"zero"},
						Imm:  0,
						Note: "zero fill and return code = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(1)},
						Note: "index < len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpIndexStore,
						Uses: []VReg{local(0), local(1), local(indexLocal), "zero"},
						Note: in[11].ProofID + "; single mutable slice zero-fill helper",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarU8MemsetZeroPlan{}, true, err
	}
	return ScalarU8MemsetZeroPlan{
		Function:   out,
		BaseLocal:  0,
		LenLocal:   1,
		IndexLocal: indexLocal,
		FillValue:  0,
		StartLabel: startLabel,
		EndLabel:   endLabel,
		ProofID:    in[11].ProofID,
	}, true, nil
}

func VectorU8x16MemsetZeroFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := VectorU8x16MemsetZeroPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func VectorU8x16MemsetZeroPlanFromStackIR(
	fn ir.IRFunc,
) (VectorU8x16MemsetZeroPlan, bool, error) {
	scalar, ok, err := ScalarU8MemsetZeroPlanFromStackIR(fn)
	if err != nil || !ok {
		return VectorU8x16MemsetZeroPlan{}, ok, err
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	lane := VReg("vlane")
	cmp := VReg("vcmp")
	vzero := VReg("vzero")
	loopName := scalarLoopLabelName(scalar.StartLabel)
	tailName := "vector_tail"
	exitName := scalarLoopLabelName(scalar.EndLabel)
	proofNote := scalar.ProofID + ("; safe unaligned u8x16 zero-fill store; single mutable " +
		"slice zero-fill helper")

	out := Function{
		Name:   fn.Name,
		Target: "vector-u8x16-memset-zero-plan",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{"zero"},
						Imm:  0,
						Note: "zero fill and return code = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.IndexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpMov, Defs: []VReg{lane}, Imm: 16, Note: "u8x16 lane count"},
					{
						Op:   OpVectorZeroU8x16,
						Defs: []VReg{vzero},
						Note: "zero-fill bytes",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpVectorCanMemsetU8x16,
						Defs: []VReg{cmp},
						Uses: []VReg{local(1), local(scalar.IndexLocal)},
						Note: "index + 16 <= len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: tailName,
						Note:   "if fewer than sixteen bytes remain",
					},
					{
						Op: OpVectorStoreU8x16Unaligned,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							vzero,
						},
						Note: proofNote,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(scalar.IndexLocal)},
						Uses: []VReg{local(scalar.IndexLocal), lane},
						Note: "index += 16",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, tailName},
			},
			{
				Name: tailName,
				Instrs: []Instr{
					{
						Op: OpTailScalarU8Memset,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							"zero",
						},
						Note: scalar.ProofID + "; scalar tail handles len % 16",
					},
					{Op: OpBranch, Target: exitName},
				},
				Successors: []string{exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return VectorU8x16MemsetZeroPlan{}, true, err
	}
	return VectorU8x16MemsetZeroPlan{
		Function:           out,
		ScalarPlan:         scalar,
		LaneCount:          16,
		FillValue:          0,
		SafeUnaligned:      true,
		TailHandling:       "scalar_tail",
		ScalarFallback:     scalar.Function.Target,
		NoAliasRequirement: "not_required_single_mutable_slice_in_place_zero_fill",
		ProofID:            scalar.ProofID,
	}, true, nil
}

// ---- vector_slice_sum.go ----

type VectorI32x4SliceSumLoopPlan struct {
	Function           Function
	ScalarPlan         ScalarI32SliceSumLoopPlan
	LaneCount          int
	SafeUnaligned      bool
	TailHandling       string
	ScalarFallback     string
	NoAliasRequirement string
	ProofID            string
}

func VectorI32x4SliceSumLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := VectorI32x4SliceSumLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func VectorI32x4SliceSumLoopPlanFromStackIR(
	fn ir.IRFunc,
) (VectorI32x4SliceSumLoopPlan, bool, error) {
	scalar, ok, err := ScalarI32SliceSumLoopPlanFromStackIR(fn)
	if err != nil || !ok {
		return VectorI32x4SliceSumLoopPlan{}, ok, err
	}
	if scalar.Step != 1 {
		return VectorI32x4SliceSumLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	lane := VReg("vlane")
	cmp := VReg("vcmp")
	vsum := VReg("vsum")
	vchunk := VReg("vchunk")
	loopName := scalarLoopLabelName(scalar.StartLabel)
	tailName := "vector_tail"
	exitName := scalarLoopLabelName(scalar.EndLabel)
	proofNote := scalar.ProofID + "; safe unaligned i32x4 vector load"

	out := Function{
		Name:   fn.Name,
		Target: "vector-i32x4-slice-sum-plan",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.TotalLocal)},
						Imm:  0,
						Note: "total = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.IndexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpMov, Defs: []VReg{lane}, Imm: 4, Note: "i32x4 lane count"},
					{
						Op:   OpVectorZeroI32x4,
						Defs: []VReg{vsum},
						Note: "vector accumulator = 0",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpVectorCanLoadI32x4,
						Defs: []VReg{cmp},
						Uses: []VReg{local(1), local(scalar.IndexLocal)},
						Note: "index + 4 <= len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: tailName,
						Note:   "if fewer than four elements remain",
					},
					{
						Op:   OpVectorLoadI32x4Unaligned,
						Defs: []VReg{vchunk},
						Uses: []VReg{local(0), local(1), local(scalar.IndexLocal)},
						Note: proofNote,
					},
					{
						Op:   OpVectorAddI32x4,
						Defs: []VReg{vsum},
						Uses: []VReg{vsum, vchunk},
						Note: "vector total += xs[index:index+4]",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(scalar.IndexLocal)},
						Uses: []VReg{local(scalar.IndexLocal), lane},
						Note: "index += 4",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, tailName},
			},
			{
				Name: tailName,
				Instrs: []Instr{
					{
						Op:   OpVectorHorizontalAddI32x4,
						Defs: []VReg{local(scalar.TotalLocal)},
						Uses: []VReg{vsum},
						Note: "horizontal reduce vector accumulator",
					},
					{
						Op:   OpTailScalarI32Sum,
						Defs: []VReg{local(scalar.TotalLocal)},
						Uses: []VReg{
							local(scalar.TotalLocal),
							local(0),
							local(1),
							local(scalar.IndexLocal),
						},
						Note: scalar.ProofID + "; scalar tail handles len % 4",
					},
					{Op: OpBranch, Target: exitName},
				},
				Successors: []string{exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(scalar.TotalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return VectorI32x4SliceSumLoopPlan{}, true, err
	}
	return VectorI32x4SliceSumLoopPlan{
		Function:           out,
		ScalarPlan:         scalar,
		LaneCount:          4,
		SafeUnaligned:      true,
		TailHandling:       "scalar_tail",
		ScalarFallback:     scalar.Function.Target,
		NoAliasRequirement: "not_required_read_only_reduction",
		ProofID:            scalar.ProofID,
	}, true, nil
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	n := v
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
