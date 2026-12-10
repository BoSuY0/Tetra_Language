package machine

import (
	"slices"

	"tetra_language/compiler/ir/model"
)

type ColumnVectorStep struct {
	Value            ir.ColumnVectorValue
	Dst, Left, Right byte
}

type ColumnVectorSchedule struct {
	Constants []ColumnVectorStep
	Steps     []ColumnVectorStep
	Registers []byte
}

// ScheduleColumnVector assigns registers to a verified column loop. The
// backend can reserve registers for targets that need extra multiply steps.
// If it runs out of registers, it can use the original scalar loop.
func ScheduleColumnVector(
	loop *ir.ColumnVectorLoop, registers int, multiplyScratch int,
) (ColumnVectorSchedule, bool) {
	uses := make([]int, len(loop.Values))
	for _, store := range loop.Stores {
		uses[store.Value]++
	}
	hasMultiply := false
	for i := len(loop.Values) - 1; i >= 0; i-- {
		value := loop.Values[i]
		if uses[i] > 0 && value.Op.Binary() {
			uses[value.Left]++
			uses[value.Right]++
			hasMultiply = hasMultiply || value.Op == ir.ColumnVectorMul
		}
	}
	if hasMultiply {
		registers -= multiplyScratch
	}
	if schedule, ok := assignColumnVectorRegisters(loop, uses, registers, true); ok {
		return schedule, true
	}
	return assignColumnVectorRegisters(loop, uses, registers, false)
}

func assignColumnVectorRegisters(
	loop *ir.ColumnVectorLoop, live []int, registers int, hoistConstants bool,
) (ColumnVectorSchedule, bool) {
	schedule := ColumnVectorSchedule{Registers: make([]byte, len(loop.Values))}
	uses := slices.Clone(live)
	used := make([]bool, registers)
	allocate := func() (byte, bool) {
		for reg, assigned := range used {
			if !assigned {
				used[reg] = true
				return byte(reg), true
			}
		}
		return 0, false
	}
	pinned := func(i int) bool {
		return hoistConstants && loop.Values[i].Op == ir.ColumnVectorConstant
	}
	reusable := func(input, other int) bool {
		return !pinned(input) && (uses[input] == 1 || input == other && uses[input] == 2)
	}
	for i, value := range loop.Values {
		if uses[i] == 0 || !pinned(i) {
			continue
		}
		reg, ok := allocate()
		if !ok {
			return ColumnVectorSchedule{}, false
		}
		schedule.Registers[i] = reg
		schedule.Constants = append(schedule.Constants, ColumnVectorStep{Value: value, Dst: reg})
	}
	for i, value := range loop.Values {
		if uses[i] == 0 || pinned(i) {
			continue
		}
		step := ColumnVectorStep{Value: value}
		binary := value.Op.Binary()
		left, right := value.Left, value.Right
		if binary {
			if value.Op != ir.ColumnVectorSub && !reusable(left, right) && reusable(right, left) {
				left, right = right, left
			}
			step.Left, step.Right = schedule.Registers[left], schedule.Registers[right]
		}
		if binary && reusable(left, right) {
			step.Dst = step.Left
		} else {
			reg, ok := allocate()
			if !ok {
				return ColumnVectorSchedule{}, false
			}
			step.Dst = reg
		}
		if binary {
			for _, input := range [2]int{left, right} {
				uses[input]--
				reg := schedule.Registers[input]
				if uses[input] == 0 && !pinned(input) && reg != step.Dst {
					used[reg] = false
				}
			}
		}
		schedule.Registers[i] = step.Dst
		schedule.Steps = append(schedule.Steps, step)
	}
	return schedule, true
}
