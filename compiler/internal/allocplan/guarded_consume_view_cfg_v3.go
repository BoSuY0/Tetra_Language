package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/plir"
)

const GuardedConsumeViewCFGSchemaV3 = "tetra.guarded-consume-view-cfg.v3"

// GuardedConsumeViewCFGV3 retains a checked PLIR source/CFG obligation across
// planning. It does not replace the physical guard or lifetime validator.
type GuardedConsumeViewCFGV3 struct {
	Schema string                        `json:"schema"`
	Source plir.GuardedConsumedViewCFGV3 `json:"source"`
	Digest string                        `json:"digest"`
}

func CloneGuardedConsumeViewCFGV3(row GuardedConsumeViewCFGV3) GuardedConsumeViewCFGV3 {
	copy := row
	copy.Source.ReachableBlocks = append([]string(nil), row.Source.ReachableBlocks...)
	copy.Source.Views = append([]plir.GuardedConsumedViewOriginV3(nil), row.Source.Views...)
	copy.Source.Terminals = make([]plir.GuardedConsumedViewTerminalV3, len(row.Source.Terminals))
	for index, terminal := range row.Source.Terminals {
		copy.Source.Terminals[index] = terminal
		if terminal.ThrowCase != nil {
			caseCopy := *terminal.ThrowCase
			copy.Source.Terminals[index].ThrowCase = &caseCopy
		}
		copy.Source.Terminals[index].LiveViewSets = make([][]string, len(terminal.LiveViewSets))
		for state, names := range terminal.LiveViewSets {
			copy.Source.Terminals[index].LiveViewSets[state] = append([]string(nil), names...)
		}
		copy.Source.Terminals[index].CleanupBindings = append([]string(nil), terminal.CleanupBindings...)
	}
	return copy
}

func finalizeGuardedConsumeViewCFGV3(row GuardedConsumeViewCFGV3) (GuardedConsumeViewCFGV3, error) {
	row = CloneGuardedConsumeViewCFGV3(row)
	row.Digest = ""
	if row.Schema != GuardedConsumeViewCFGSchemaV3 || row.Source.Function == "" ||
		row.Source.RootParam == "" || row.Source.RootType == "" ||
		row.Source.IslandBindingID == "" || row.Source.OwnerLocal == "" ||
		row.Source.PatternAlias.RootParam != row.Source.RootParam ||
		row.Source.PatternAlias.RootType != row.Source.RootType ||
		row.Source.PatternAlias.IslandBindingID != row.Source.IslandBindingID ||
		row.Source.PatternAlias.OwnerLocal != row.Source.OwnerLocal ||
		len(row.Source.Views) < 2 || len(row.Source.Terminals) == 0 {
		return GuardedConsumeViewCFGV3{}, fmt.Errorf("guarded consume view CFG: incomplete checked row")
	}
	for _, terminal := range row.Source.Terminals {
		if terminal.Kind == plir.OpThrow {
			if terminal.ThrowCase == nil || terminal.ThrowCase.Type == "" ||
				terminal.ThrowCase.Case == "" || terminal.ThrowCase.Ordinal < 0 {
				return GuardedConsumeViewCFGV3{}, fmt.Errorf(
					"guarded consume view CFG: incomplete checked throw case",
				)
			}
		} else if terminal.Kind != plir.OpReturn || terminal.ThrowCase != nil {
			return GuardedConsumeViewCFGV3{}, fmt.Errorf(
				"guarded consume view CFG: unexpected terminal throw case",
			)
		}
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return GuardedConsumeViewCFGV3{}, err
	}
	sum := sha256.Sum256(raw)
	row.Digest = "guarded-consume-view-cfg:sha256:" + hex.EncodeToString(sum[:])
	return row, nil
}

func guardedConsumeViewCFGRowsV3(prog *plir.Program) ([]GuardedConsumeViewCFGV3, error) {
	sources, err := plir.CheckedGuardedConsumedViewCFGV3(prog)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, nil
	}
	rows := make([]GuardedConsumeViewCFGV3, len(sources))
	for index, source := range sources {
		row, err := finalizeGuardedConsumeViewCFGV3(GuardedConsumeViewCFGV3{
			Schema: GuardedConsumeViewCFGSchemaV3, Source: source,
		})
		if err != nil {
			return nil, err
		}
		rows[index] = row
	}
	return rows, nil
}

func verifyGuardedConsumeViewCFGRowsV3(rows []GuardedConsumeViewCFGV3) error {
	previous := ""
	for index, row := range rows {
		want, err := finalizeGuardedConsumeViewCFGV3(row)
		if err != nil || want.Digest != row.Digest {
			return fmt.Errorf("guarded consume view CFG: row %d digest or shape mismatch", index)
		}
		key := row.Source.Module + "\x00" + row.Source.Function
		if index > 0 && key <= previous {
			return fmt.Errorf("guarded consume view CFG: duplicate or unsorted function")
		}
		previous = key
	}
	return nil
}

func verifyGuardedConsumeViewCFGForPLIRV3(plan *Plan, prog *plir.Program) error {
	if plan == nil {
		return fmt.Errorf("guarded consume view CFG: missing plan")
	}
	want, err := guardedConsumeViewCFGRowsV3(prog)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan.GuardedConsumeViewCFGV3, want) {
		return fmt.Errorf("guarded consume view CFG: plan and checked PLIR differ")
	}
	return nil
}

// VerifyGuardedConsumeViewCFGForPLIRV3 replays the checked source rows without
// requiring a planned allocation state. ApplyLowering calls it before it
// publishes independent physical rows or the optimizer seal.
func VerifyGuardedConsumeViewCFGForPLIRV3(plan *Plan, prog *plir.Program) error {
	return verifyGuardedConsumeViewCFGForPLIRV3(plan, prog)
}
