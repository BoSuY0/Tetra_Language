package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

const GuardedConsumeSourceSchemaV2 = "tetra.guarded-consume-source.v2"

// GuardedConsumeSourceV2 is an independent checked-source identity. Its
// descriptor locks the guarded shape; the IR verifier must separately prove
// the physical root loads and owner-token lanes. It does not claim a local
// base slot because PLIR has no physical frame layout.
type GuardedConsumeSourceV2 struct {
	Schema               string `json:"schema"`
	CallerModule         string `json:"caller_module"`
	Caller               string `json:"caller"`
	OperationID          string `json:"operation_id"`
	CallSource           string `json:"call_source"`
	CallTarget           string `json:"call_target"`
	ParamIndex           int    `json:"param_index"`
	SourceRootName       string `json:"source_root_name"`
	SourceRootType       string `json:"source_root_type"`
	SourceValueID        string `json:"source_value_id"`
	RootDescriptor       string `json:"root_descriptor"`
	CalleeContractDigest string `json:"callee_contract_digest"`
	Digest               string `json:"digest"`

	ExplicitMemoryRuntimeV2 bool `json:"explicit_memory_runtime_v2,omitempty"`

	ParamProof           *plir.IslandConsumedParamProofV2    `json:"param_proof,omitempty"`
	NamedNestedIslandV12 *GuardedConsumeNamedNestedIslandV12 `json:"named_nested_island_v12,omitempty"`
}

// GuardedConsumeNamedNestedIslandV12 maps the callee's sole guarded leaf to
// the exact caller birth that two immutable enum constructors transported.
type GuardedConsumeNamedNestedIslandV12 struct {
	LeafPath      string `json:"leaf_path"`
	TypeName      string `json:"type_name"`
	ValueID       string `json:"value_id"`
	BirthID       string `json:"birth_id"`
	BindingID     string `json:"binding_id"`
	BindingDigest string `json:"binding_digest"`
	DescriptorID  string `json:"descriptor_id"`
}

func finalizeGuardedConsumeSourceV2(in GuardedConsumeSourceV2) (GuardedConsumeSourceV2, error) {
	out := in
	if in.ParamProof != nil {
		proof := plir.CloneIslandConsumedParamProofV2(*in.ParamProof)
		out.ParamProof = &proof
	}
	if in.NamedNestedIslandV12 != nil {
		fact := *in.NamedNestedIslandV12
		out.NamedNestedIslandV12 = &fact
	}
	out.Digest = ""
	if out.Schema != GuardedConsumeSourceSchemaV2 || out.Caller == "" ||
		out.OperationID == "" || out.CallSource == "" || out.CallTarget == "" ||
		out.ParamIndex < 0 || out.SourceRootName == "" ||
		out.SourceRootType == "" || out.SourceValueID != "local:"+out.SourceRootName ||
		out.RootDescriptor == "" || out.CalleeContractDigest == "" {
		return GuardedConsumeSourceV2{}, fmt.Errorf("guarded consume source: incomplete checked identity")
	}
	if out.ExplicitMemoryRuntimeV2 && out.ParamProof == nil ||
		!out.ExplicitMemoryRuntimeV2 && out.NamedNestedIslandV12 == nil &&
			out.ParamProof != nil ||
		out.NamedNestedIslandV12 != nil && out.ParamProof == nil ||
		out.ParamProof != nil && (out.ParamProof.ParamIndex != out.ParamIndex ||
			out.ParamProof.RootType != out.SourceRootType ||
			out.ParamProof.RootDescriptor != out.RootDescriptor) {
		return GuardedConsumeSourceV2{}, fmt.Errorf(
			"guarded consume source: explicit checked parameter mismatch",
		)
	}
	if fact := out.NamedNestedIslandV12; fact != nil {
		if len(out.ParamProof.Leaves) != 1 || fact.LeafPath == "" ||
			fact.TypeName != "island" || !strings.HasPrefix(fact.ValueID, "local:") ||
			fact.BirthID == "" || fact.BindingID == "" || fact.BindingDigest == "" ||
			fact.DescriptorID == "" || fact.LeafPath != out.ParamProof.Leaves[0].Path ||
			fact.TypeName != out.ParamProof.Leaves[0].TypeName ||
			fact.DescriptorID != out.ParamProof.Leaves[0].DescriptorID {
			return GuardedConsumeSourceV2{}, fmt.Errorf(
				"guarded consume source: named nested Island binding mismatch",
			)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return GuardedConsumeSourceV2{}, err
	}
	sum := sha256.Sum256(raw)
	out.Digest = "guarded-consume-source:sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

func guardedConsumeSourceKeyV2(row GuardedConsumeSourceV2) string {
	return row.Caller + "\x00" + row.CallSource + "\x00" +
		row.CallTarget + "\x00" + fmt.Sprint(row.ParamIndex)
}

func verifyGuardedConsumeSourcesV2(rows []GuardedConsumeSourceV2) error {
	previous := ""
	for index, row := range rows {
		want, err := finalizeGuardedConsumeSourceV2(row)
		if err != nil || want.Digest != row.Digest {
			return fmt.Errorf(
				"allocplan verifier: guarded consume source %d digest or shape mismatch",
				index,
			)
		}
		key := guardedConsumeSourceKeyV2(row)
		if index > 0 && key <= previous {
			return fmt.Errorf("allocplan verifier: guarded consume source duplicate or unsorted key %q", key)
		}
		previous = key
	}
	return nil
}

// VerifyGuardedConsumeSourceRowsV2 authenticates retained source identities
// before a final physical entry checker reads their explicit guard-chain facts.
func VerifyGuardedConsumeSourceRowsV2(rows []GuardedConsumeSourceV2) error {
	return verifyGuardedConsumeSourcesV2(rows)
}

func guardedConsumeSourceRowsV2(prog *plir.Program) ([]GuardedConsumeSourceV2, error) {
	if prog == nil {
		return nil, fmt.Errorf("guarded consume source: missing PLIR")
	}
	functions := make(map[string]plir.Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		if fn.Name == "" {
			return nil, fmt.Errorf("guarded consume source: unnamed function")
		}
		if _, duplicate := functions[fn.Name]; duplicate {
			return nil, fmt.Errorf("guarded consume source: duplicate function %q", fn.Name)
		}
		functions[fn.Name] = fn
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(prog.ReleaseDescriptorPool.Descriptors))
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	var rows []GuardedConsumeSourceV2
	for _, caller := range prog.Funcs {
		for _, op := range caller.Ops {
			if op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect {
				continue
			}
			callee, found := functions[op.CallTarget]
			if !found || callee.Summary == nil {
				continue
			}
			summary := callee.Summary
			for index, typeName := range summary.ParamTypes {
				if index >= len(summary.ParamOwnership) ||
					index >= len(summary.ParamReleaseDescriptors) ||
					summary.ParamOwnership[index] != "consume" {
					continue
				}
				ref := summary.ParamReleaseDescriptors[index]
				if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
					!(guardedConsumeIslandDescriptorV2(ref.DescriptorID, descriptors) ||
						op.GuardedCallExplicitV2 &&
							plir.GuardedConsumeIslandDescriptorV2(ref.DescriptorID, descriptors) ||
						op.NamedNestedIslandV12 &&
							plir.GuardedConsumeIslandDescriptorV2(ref.DescriptorID, descriptors)) {
					continue
				}
				if len(op.CallArgDirectLocalsV2) != len(summary.ParamTypes) ||
					op.CallArgDirectLocalsV2[index] == "" {
					return nil, fmt.Errorf(
						"guarded consume source: %s call %q lacks exact direct argument %d",
						caller.Name,
						op.ID,
						index,
					)
				}
				name := op.CallArgDirectLocalsV2[index]
				if name != strings.TrimSpace(name) || strings.ContainsAny(name, ".:/\\ \t\n\r") {
					return nil, fmt.Errorf(
						"guarded consume source: %s call %q has invalid direct local",
						caller.Name,
						op.ID,
					)
				}
				valueID := "local:" + name
				matches := 0
				for _, value := range caller.Values {
					if value.ID != valueID {
						continue
					}
					if value.Kind != plir.ValueLocal || value.Type != typeName || value.Mutable {
						return nil, fmt.Errorf(
							"guarded consume source: %s call %q local type or mutability mismatch",
							caller.Name,
							op.ID,
						)
					}
					matches++
				}
				if matches != 1 {
					return nil, fmt.Errorf(
						"guarded consume source: %s call %q lacks unique checked local",
						caller.Name,
						op.ID,
					)
				}
				rowInput := GuardedConsumeSourceV2{
					Schema:       GuardedConsumeSourceSchemaV2,
					CallerModule: caller.Module, Caller: caller.Name,
					OperationID: op.ID, CallSource: op.Source,
					CallTarget: op.CallTarget, ParamIndex: index,
					SourceRootName: name, SourceRootType: typeName,
					SourceValueID: valueID, RootDescriptor: ref.DescriptorID,
					CalleeContractDigest: summary.ContractDigest,
				}
				if op.NamedNestedIslandV12 {
					proof, binding, err := plir.CheckedNamedNestedIslandSourceV12(
						caller, callee, op, prog.ReleaseDescriptorPool,
					)
					if err != nil || proof.ParamIndex != index || len(proof.Leaves) != 1 {
						return nil, fmt.Errorf(
							"guarded consume source: %s call %q named nested Island mismatch",
							caller.Name,
							op.ID,
						)
					}
					rowInput.ParamProof = &proof
					rowInput.NamedNestedIslandV12 = &GuardedConsumeNamedNestedIslandV12{
						LeafPath: proof.Leaves[0].Path, TypeName: binding.TypeName,
						ValueID: binding.ValueID, BirthID: binding.BirthID,
						BindingID: binding.ID, BindingDigest: binding.Digest,
						DescriptorID: binding.DescriptorID,
					}
				}
				if op.GuardedCallExplicitV2 {
					proof, err := plir.CheckedIslandConsumedParamProofV2(callee, index, descriptors)
					if err != nil {
						return nil, err
					}
					if rowInput.ParamProof != nil && !reflect.DeepEqual(*rowInput.ParamProof, proof) {
						return nil, fmt.Errorf(
							"guarded consume source: %s call %q checked proofs differ",
							caller.Name,
							op.ID,
						)
					}
					rowInput.ExplicitMemoryRuntimeV2 = true
					rowInput.ParamProof = &proof
				}
				row, err := finalizeGuardedConsumeSourceV2(rowInput)
				if err != nil {
					return nil, err
				}
				rows = append(rows, row)
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return guardedConsumeSourceKeyV2(rows[i]) < guardedConsumeSourceKeyV2(rows[j])
	})
	if err := verifyGuardedConsumeSourcesV2(rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func guardedConsumeIslandDescriptorV2(
	rootID string, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	// Preserve the original auto-route source grammar. Other descriptor
	// chains require the explicit selector recorded on the checked call.
	root, found := descriptors[rootID]
	if !found || root.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Children) != 1 || root.Children[0].Path != "value" ||
		len(root.Children[0].Guards) != 1 ||
		root.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
		return false
	}
	enum, found := descriptors[root.Children[0].DescriptorID]
	if !found || enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		enum.Action.Kind != releasecontract.ReleaseActionChildren {
		return false
	}
	for _, child := range enum.Children {
		leaf, found := descriptors[child.DescriptorID]
		if found && len(child.Guards) == 1 &&
			child.Guards[0].Kind == releasecontract.ReleaseGuardEnumTagEq &&
			leaf.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
			leaf.Action.Kind == releasecontract.ReleaseActionIsland {
			return true
		}
	}
	return false
}

func verifyGuardedConsumeSourcesForPLIRV2(plan *Plan, prog *plir.Program) error {
	if plan == nil {
		return fmt.Errorf("guarded consume source: missing plan")
	}
	want, err := guardedConsumeSourceRowsV2(prog)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan.GuardedConsumeSourcesV2, want) {
		return fmt.Errorf("guarded consume source: plan and checked PLIR differ")
	}
	return nil
}
