package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

const GuardedConsumePhysicalSchemaV2 = "tetra.guarded-consume-physical.v2"

// GuardedConsumePhysicalV2 retains the physical root selected by canonical
// lowering before optimization. It is separate from the checked source row:
// neither a source name nor a post-optimization IR witness can mint this row.
type GuardedConsumePhysicalV2 struct {
	Schema                  string                         `json:"schema"`
	SourceDigest            string                         `json:"source_digest"`
	CallerModule            string                         `json:"caller_module"`
	Caller                  string                         `json:"caller"`
	CallSource              string                         `json:"call_source"`
	CallTarget              string                         `json:"call_target"`
	ParamIndex              int                            `json:"param_index"`
	Transport               ir.IRGuardedConsumeTransportV2 `json:"transport"`
	RootScalarKinds         []ir.IRScalarKindV1            `json:"root_scalar_kinds"`
	TokenSourceScalarKinds  []ir.IRScalarKindV1            `json:"token_source_scalar_kinds"`
	SourceValueBaseLocal    int                            `json:"source_value_base_local"`
	CallABIDigest           string                         `json:"call_abi_digest"`
	LogicalCallABIDigest    string                         `json:"logical_call_abi_digest"`
	RequiresMemDomain       bool                           `json:"requires_mem_domain"`
	MemoryDomainLocal       int                            `json:"memory_domain_local"`
	AllocatorAuthorityLocal int                            `json:"allocator_authority_local"`
	HiddenScalarKinds       [2]ir.IRScalarKindV1           `json:"hidden_scalar_kinds"`
	Digest                  string                         `json:"digest"`
}

func CloneGuardedConsumePhysicalV2(row GuardedConsumePhysicalV2) GuardedConsumePhysicalV2 {
	row.Transport.Tokens = slices.Clone(row.Transport.Tokens)
	row.RootScalarKinds = slices.Clone(row.RootScalarKinds)
	row.TokenSourceScalarKinds = slices.Clone(row.TokenSourceScalarKinds)
	return row
}

func FinalizeGuardedConsumePhysicalV2(
	row GuardedConsumePhysicalV2,
) (GuardedConsumePhysicalV2, error) {
	row = CloneGuardedConsumePhysicalV2(row)
	row.Digest = ""
	if row.Schema != GuardedConsumePhysicalSchemaV2 ||
		row.SourceDigest == "" || row.Caller == "" || row.CallSource == "" ||
		row.CallTarget == "" || row.ParamIndex < 0 ||
		row.Transport.ParamIndex != row.ParamIndex ||
		row.Transport.CallIndex < 0 || row.Transport.SourceLoadIndex < 0 ||
		row.Transport.SourceRootLocal < 0 || row.Transport.RootSlots <= 0 ||
		len(row.RootScalarKinds) != row.Transport.RootSlots ||
		len(row.TokenSourceScalarKinds) != len(row.Transport.Tokens) ||
		row.SourceValueBaseLocal < 0 ||
		row.Transport.SourceRootName == "" || row.Transport.SourceRootType == "" ||
		row.Transport.RootDescriptor == "" {
		return GuardedConsumePhysicalV2{}, fmt.Errorf(
			"guarded consume physical: incomplete lowering identity",
		)
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return GuardedConsumePhysicalV2{}, err
	}
	sum := sha256.Sum256(raw)
	row.Digest = "guarded-consume-physical:sha256:" + hex.EncodeToString(sum[:])
	return row, nil
}

func VerifyGuardedConsumePhysicalRowsV2(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("guarded consume physical: missing plan")
	}
	if len(plan.GuardedConsumePhysicalV2) != len(plan.GuardedConsumeSourcesV2) {
		return fmt.Errorf("guarded consume physical: source and lowering row counts differ")
	}
	for index, source := range plan.GuardedConsumeSourcesV2 {
		row := plan.GuardedConsumePhysicalV2[index]
		want, err := FinalizeGuardedConsumePhysicalV2(row)
		if err != nil || want.Digest != row.Digest ||
			row.SourceDigest != source.Digest || row.CallerModule != source.CallerModule ||
			row.Caller != source.Caller || row.CallSource != source.CallSource ||
			row.CallTarget != source.CallTarget || row.ParamIndex != source.ParamIndex ||
			row.Transport.SourceRootName != source.SourceRootName ||
			row.Transport.SourceRootType != source.SourceRootType ||
			row.Transport.RootDescriptor != source.RootDescriptor {
			return fmt.Errorf("guarded consume physical: row %d does not match checked source", index)
		}
	}
	return nil
}

// VerifyGuardedConsumePhysicalIRV2 requires the retained pre-optimization
// layout at the unique final call. An optimizer that moves it needs a separate
// checked translation; matching scalar values alone do not suffice.
func VerifyGuardedConsumePhysicalIRV2(plan *Plan, program *ir.IRProgram) error {
	if err := VerifyGuardedConsumePhysicalRowsV2(plan); err != nil {
		return err
	}
	if program == nil {
		return fmt.Errorf("guarded consume physical: missing IR program")
	}
	if len(plan.GuardedConsumePhysicalV2) == 0 {
		return nil
	}
	functions := make(map[string]ir.IRFunc, len(program.Funcs))
	for _, fn := range program.Funcs {
		if _, duplicate := functions[fn.Name]; duplicate {
			return fmt.Errorf("guarded consume physical: duplicate IR function %q", fn.Name)
		}
		functions[fn.Name] = fn
	}
	for _, fn := range program.Funcs {
		for _, call := range fn.Instrs {
			if call.Kind != ir.IRCall || !call.HasGuardedConsumeTransportV2 {
				continue
			}
			matches := 0
			for _, row := range plan.GuardedConsumePhysicalV2 {
				if row.Caller == fn.Name && row.CallTarget == call.Name &&
					row.CallSource == frontend.FormatPos(call.Pos) &&
					row.ParamIndex == call.GuardedConsumeTransportV2.ParamIndex {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf(
					"guarded consume physical: flagged call has no unique lowering row in %q",
					fn.Name,
				)
			}
		}
	}
	for _, row := range plan.GuardedConsumePhysicalV2 {
		fn, found := functions[row.Caller]
		if !found || row.Transport.CallIndex >= len(fn.Instrs) {
			return fmt.Errorf("guarded consume physical: missing caller or call %q", row.Caller)
		}
		call := fn.Instrs[row.Transport.CallIndex]
		matchingCalls := 0
		for _, candidate := range fn.Instrs {
			if candidate.Kind == ir.IRCall && candidate.Name == row.CallTarget &&
				frontend.FormatPos(candidate.Pos) == row.CallSource {
				matchingCalls++
			}
		}
		if call.Kind != ir.IRCall || !call.HasGuardedConsumeTransportV2 ||
			matchingCalls != 1 ||
			call.Name != row.CallTarget || frontend.FormatPos(call.Pos) != row.CallSource ||
			!reflect.DeepEqual(call.GuardedConsumeTransportV2, row.Transport) ||
			call.CallABIDigest != row.CallABIDigest ||
			call.LogicalCallABIDigest != row.LogicalCallABIDigest ||
			call.RequiresMemDomain != row.RequiresMemDomain ||
			call.MemoryDomainLocal != row.MemoryDomainLocal ||
			call.AllocatorAuthorityLocal != row.AllocatorAuthorityLocal ||
			fn.SourceValueBaseLocal != row.SourceValueBaseLocal ||
			row.Transport.SourceRootLocal+row.Transport.RootSlots > len(fn.LocalScalarKinds) ||
			!slices.Equal(
				fn.LocalScalarKinds[row.Transport.SourceRootLocal:row.Transport.SourceRootLocal+
					row.Transport.RootSlots],
				row.RootScalarKinds,
			) ||
			!ir.VerifyGuardedConsumeTransportV2(fn, row.Transport.CallIndex, row.Transport) {
			return fmt.Errorf(
				"guarded consume physical: retained source layout changed at %s/%s",
				row.Caller,
				row.CallSource,
			)
		}
		if row.RequiresMemDomain {
			if row.MemoryDomainLocal < 0 ||
				row.AllocatorAuthorityLocal < 0 ||
				row.MemoryDomainLocal >= len(fn.LocalScalarKinds) ||
				row.AllocatorAuthorityLocal >= len(fn.LocalScalarKinds) ||
				row.HiddenScalarKinds != [2]ir.IRScalarKindV1{
					fn.LocalScalarKinds[row.MemoryDomainLocal],
					fn.LocalScalarKinds[row.AllocatorAuthorityLocal],
				} {
				return fmt.Errorf(
					"guarded consume physical: hidden Memory lane layout changed at %s/%s",
					row.Caller,
					row.CallSource,
				)
			}
		}
		for index, token := range row.Transport.Tokens {
			if token.Zero {
				continue
			}
			if token.SourceLocal < 0 || token.SourceLocal >= len(fn.LocalScalarKinds) ||
				row.TokenSourceScalarKinds[index] != fn.LocalScalarKinds[token.SourceLocal] {
				return fmt.Errorf(
					"guarded consume physical: token lane layout changed at %s/%s",
					row.Caller,
					row.CallSource,
				)
			}
		}
	}
	return nil
}
