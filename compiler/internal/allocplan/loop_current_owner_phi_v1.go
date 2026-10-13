package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/plir"
)

const LoopCurrentOwnerPhiPlanSchemaV1 = "tetra.allocplan.loop-current-owner-phi.v1"

// LoopCurrentOwnerPhiPlanV1 retains one exact checked PLIR row. It is source
// evidence only; it does not authorize lowering or execution.
type LoopCurrentOwnerPhiPlanV1 struct {
	Schema string                     `json:"schema"`
	Source plir.LoopCurrentOwnerPhiV1 `json:"source"`
	Digest string                     `json:"digest"`
}

func CloneLoopCurrentOwnerPhiPlanV1(in LoopCurrentOwnerPhiPlanV1) LoopCurrentOwnerPhiPlanV1 {
	out := in
	out.Source = plir.CloneLoopCurrentOwnerPhiV1(in.Source)
	return out
}

func finalizeLoopCurrentOwnerPhiPlanV1(
	in LoopCurrentOwnerPhiPlanV1,
) (LoopCurrentOwnerPhiPlanV1, error) {
	out := CloneLoopCurrentOwnerPhiPlanV1(in)
	if out.Schema != LoopCurrentOwnerPhiPlanSchemaV1 ||
		out.Source.Schema != plir.LoopCurrentOwnerPhiSchemaV1 ||
		out.Source.FunctionID == "" ||
		out.Source.WhileSource == "" || out.Source.CurrentBindingID == "" {
		return LoopCurrentOwnerPhiPlanV1{}, fmt.Errorf("allocplan loop current: incomplete source row")
	}
	if out.Source.LiteralV2 != nil {
		if err := verifyLiteralIslandLoopPlanSourceV2(out.Source); err != nil {
			return LoopCurrentOwnerPhiPlanV1{}, err
		}
	}
	out.Digest = ""
	raw, err := json.Marshal(out)
	if err != nil {
		return LoopCurrentOwnerPhiPlanV1{}, err
	}
	sum := sha256.Sum256(raw)
	out.Digest = "loop-current-owner-phi:sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

func loopCurrentOwnerPhiPlanRowsV1(prog *plir.Program) ([]LoopCurrentOwnerPhiPlanV1, error) {
	sources, err := plir.CheckedLoopCurrentOwnerPhisV1(prog)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, nil
	}
	if err := requireUnambiguousLoopCurrentFunctionsV1(prog); err != nil {
		return nil, err
	}
	rows := make([]LoopCurrentOwnerPhiPlanV1, len(sources))
	for index, source := range sources {
		row, err := finalizeLoopCurrentOwnerPhiPlanV1(LoopCurrentOwnerPhiPlanV1{
			Schema: LoopCurrentOwnerPhiPlanSchemaV1,
			Source: source,
		})
		if err != nil {
			return nil, err
		}
		rows[index] = row
	}
	return rows, nil
}

func verifyLoopCurrentOwnerPhiPlanRowsV1(rows []LoopCurrentOwnerPhiPlanV1) error {
	previous := ""
	for index, row := range rows {
		want, err := finalizeLoopCurrentOwnerPhiPlanV1(row)
		if err != nil || !reflect.DeepEqual(row, want) {
			return fmt.Errorf("allocplan loop current: row %d digest or shape mismatch", index)
		}
		key := row.Source.Module + "\x00" + row.Source.FunctionID + "\x00" + row.Source.WhileSource
		if index > 0 && key <= previous {
			return fmt.Errorf("allocplan loop current: duplicate or unsorted source row")
		}
		previous = key
	}
	return nil
}

// VerifyLoopCurrentOwnerPhiForPLIRV1 binds every plan row to the complete
// checked PLIR row set. An empty set must also match exactly.
func VerifyLoopCurrentOwnerPhiForPLIRV1(plan *Plan, prog *plir.Program) error {
	if plan == nil || prog == nil {
		return fmt.Errorf("allocplan loop current: missing plan or PLIR")
	}
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(plan.LoopCurrentOwnerPhisV1); err != nil {
		return err
	}
	if len(plan.LoopCurrentOwnerPhisV1) != 0 || programHasLoopCurrentOwnerPhiV1(prog) {
		if err := requireUnambiguousLoopCurrentFunctionsV1(prog); err != nil {
			return err
		}
	}
	want, err := loopCurrentOwnerPhiPlanRowsV1(prog)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan.LoopCurrentOwnerPhisV1, want) {
		return fmt.Errorf("allocplan loop current: plan and checked PLIR rows differ")
	}
	if len(want) != 0 {
		planned := make(map[string]FunctionPlan, len(plan.Functions))
		for _, fn := range plan.Functions {
			if _, duplicate := planned[fn.Name]; duplicate {
				return fmt.Errorf("allocplan loop current: duplicate function plan %q", fn.Name)
			}
			planned[fn.Name] = fn
		}
		for _, row := range want {
			fn, ok := planned[row.Source.FunctionID]
			if !ok {
				return fmt.Errorf("allocplan loop current: missing function plan %q", row.Source.FunctionID)
			}
			found := false
			for _, binding := range fn.ReleaseBindings {
				if binding.ID == row.Source.CurrentBindingID &&
					binding.Digest == row.Source.CurrentBindingDigest {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf(
					"allocplan loop current: missing current binding plan %q",
					row.Source.CurrentBindingID,
				)
			}
		}
	}
	return nil
}

func programHasLoopCurrentOwnerPhiV1(prog *plir.Program) bool {
	if prog == nil {
		return false
	}
	for _, fn := range prog.Funcs {
		if len(fn.LoopCurrentOwnerPhisV1) != 0 {
			return true
		}
	}
	return false
}

// Existing no-row plans retain their historical name-only function map.
// A phi-bearing plan must not resolve a duplicate name to an arbitrary module.
func requireUnambiguousLoopCurrentFunctionsV1(prog *plir.Program) error {
	seen := make(map[string]string, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		if module, duplicate := seen[fn.Name]; duplicate {
			return fmt.Errorf(
				"allocplan loop current: ambiguous function %q in modules %q and %q",
				fn.Name,
				module,
				fn.Module,
			)
		}
		seen[fn.Name] = fn.Module
	}
	return nil
}
