package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

const (
	AsyncNativeAdmissionSchemaV3 = "tetra.async-native-admission.v3"

	AsyncNativeRefusalTypedCarrierV3 = "requires typed optional, aggregate, generic, " +
		"or failure carrier successor v4 (P4)"
	AsyncNativeRefusalBorrowedU8V3 = "caller-borrowed []u8 crosses suspension without " +
		"a checked native lease (P5)"
	AsyncNativeRefusalCollectionV3 = "requires a wider or wrapped collection carrier " +
		"successor v4 (P6)"
	AsyncNativeRefusalStringV3 = "requires a retained String-view carrier successor v4 (P7)"
	AsyncNativeRefusalAffineV3 = "requires an affine Task, actor, or group carrier and " +
		"typed terminal outcome proof (P4+P8)"
	AsyncNativeRefusalPointerV3 = "requires checked raw-pointer and capability suspension " +
		"leases (P9)"
	AsyncNativeRefusalInoutV3 = "mutable inout suspension requires pointer-lease and " +
		"exclusive writeback proofs (P9+P10)"
)

// AsyncNativeAdmissionCertificateV3 is checked-source evidence only. It is not
// an admission decision and does not bypass ASYNCV2001 or ASYNCV1001.
type AsyncNativeAdmissionCertificateV3 struct {
	Schema                 string                   `json:"schema"`
	FunctionID             string                   `json:"function_id"`
	Module                 string                   `json:"module,omitempty"`
	SourceBodyDigest       string                   `json:"source_body_digest"`
	FunctionContractDigest string                   `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                     `json:"requires_memory_domain"`
	MemoryCallABIContract  string                   `json:"memory_call_abi_contract"`
	LogicalCallABIDigest   string                   `json:"logical_call_abi_digest"`
	AwaitSites             []AsyncNativeAwaitSiteV3 `json:"await_sites"`
	// line-length: ignore-next-line
	ConditionalLifecycleFacts []AsyncNativeSourceLifecycleFactV3    `json:"conditional_lifecycle_facts"`
	ReleaseDescriptors        []releasecontract.ReleaseDescriptorV1 `json:"release_descriptors"`
	Digest                    string                                `json:"digest"`
}

type AsyncNativeAwaitSiteV3 struct {
	NodeID                     string   `json:"node_id"`
	Source                     string   `json:"source"`
	CallSource                 string   `json:"call_source"`
	GuardIDs                   []string `json:"guard_ids,omitempty"`
	Target                     string   `json:"target"`
	TargetSourceBodyDigest     string   `json:"target_source_body_digest"`
	TargetFunctionContract     string   `json:"target_function_contract"`
	TargetRequiresMemoryDomain bool     `json:"target_requires_memory_domain"`
	TargetLogicalCallABIDigest string   `json:"target_logical_call_abi_digest"`
}

type AsyncNativeSourceLifecycleFactV3 struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	SourceNodeID string   `json:"source_node_id"`
	Source       string   `json:"source"`
	ValueID      string   `json:"value_id"`
	TypeName     string   `json:"type_name"`
	DescriptorID string   `json:"descriptor_id"`
	GuardIDs     []string `json:"guard_ids,omitempty"`
	Phase        string   `json:"phase"`
}

// AsyncNativeAdmissionRefusalV3 is a stable, exact refusal for source shapes
// that need a successor after the v3 frame proof.
type AsyncNativeAdmissionRefusalV3 struct {
	Code       string
	FunctionID string
	Source     string
	Reason     string
}

func (r *AsyncNativeAdmissionRefusalV3) Error() string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf(
		"%s: %s async native certificate for %q refused: %s",
		r.Source,
		r.Code,
		r.FunctionID,
		r.Reason,
	)
}

func BuildAsyncNativeAdmissionCertificateV3(
	checked *CheckedProgram,
	functionID string,
) (AsyncNativeAdmissionCertificateV3, error) {
	if checked == nil {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: checked program is nil",
		)
	}
	fn, ok := asyncNativeCheckedFunctionV3(checked, functionID)
	if !ok || fn.Decl == nil {
		return AsyncNativeAdmissionCertificateV3{}, asyncNativeRefusalV3(
			functionID,
			frontend.Position{},
			"ASYNCV3P1001",
			"checked named source body is unavailable",
		)
	}
	if !fn.Async {
		return AsyncNativeAdmissionCertificateV3{}, asyncNativeRefusalV3(
			functionID,
			fn.Decl.Pos,
			"ASYNCV3P1002",
			"function is not async",
		)
	}
	sig, ok := checked.FuncSigs[functionID]
	if !ok {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: function %q has no checked signature",
			functionID,
		)
	}
	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: function %q contract: %w",
			functionID,
			err,
		)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contractDigest,
			RequiresMemDomain:      requiresMemory,
		},
	)
	if err != nil {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: function %q logical CallABI: %w",
			functionID,
			err,
		)
	}

	collector := asyncNativeSourceCollectorV3{
		checked:          checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return AsyncNativeAdmissionCertificateV3{}, err
	}
	if len(collector.awaits) == 0 {
		return AsyncNativeAdmissionCertificateV3{}, asyncNativeRefusalV3(
			functionID,
			fn.Decl.Pos,
			"ASYNCV3P1003",
			"function has no suspension point",
		)
	}
	if refusal := asyncNativeShapeRefusalV3(checked, fn, sig, collector.awaitTargets); refusal != nil {
		return AsyncNativeAdmissionCertificateV3{}, refusal
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: function %q source identity: %w",
			functionID,
			err,
		)
	}
	descriptors, err := asyncNativeDescriptorClosureV3(
		checked.ReleaseDescriptors,
		collector.descriptorIDs,
	)
	if err != nil {
		return AsyncNativeAdmissionCertificateV3{}, fmt.Errorf(
			"async native admission v3: function %q release descriptors: %w",
			functionID,
			err,
		)
	}
	certificate := AsyncNativeAdmissionCertificateV3{
		Schema:                    AsyncNativeAdmissionSchemaV3,
		FunctionID:                functionID,
		Module:                    fn.Module,
		SourceBodyDigest:          bodyDigest,
		FunctionContractDigest:    contractDigest,
		RequiresMemoryDomain:      requiresMemory,
		MemoryCallABIContract:     callabi.MemoryCallABIContractDigestV3,
		LogicalCallABIDigest:      logicalDigest,
		AwaitSites:                collector.awaits,
		ConditionalLifecycleFacts: collector.lifecycle,
		ReleaseDescriptors:        descriptors,
	}
	certificate.Digest, err = asyncNativeAdmissionDigestV3(certificate)
	if err != nil {
		return AsyncNativeAdmissionCertificateV3{}, err
	}
	return certificate, nil
}

func ValidateAsyncNativeAdmissionCertificateV3(
	checked *CheckedProgram,
	certificate AsyncNativeAdmissionCertificateV3,
) error {
	if certificate.Schema != AsyncNativeAdmissionSchemaV3 {
		return fmt.Errorf(
			"async native admission v3: schema %q, want %q",
			certificate.Schema,
			AsyncNativeAdmissionSchemaV3,
		)
	}
	digest, err := asyncNativeAdmissionDigestV3(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async native admission v3: certificate digest mismatch")
	}
	rebuilt, err := BuildAsyncNativeAdmissionCertificateV3(
		checked,
		certificate.FunctionID,
	)
	if err != nil {
		return fmt.Errorf("async native admission v3: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf(
			"async native admission v3: certificate does not match checked source",
		)
	}
	return nil
}

func asyncNativeAdmissionDigestV3(
	certificate AsyncNativeAdmissionCertificateV3,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async native admission v3: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-admission:sha256:" + hex.EncodeToString(sum[:]), nil
}

func asyncNativeCheckedFunctionV3(
	checked *CheckedProgram,
	functionID string,
) (CheckedFunc, bool) {
	for _, fn := range checked.Funcs {
		if fn.Name == functionID {
			return fn, true
		}
	}
	return CheckedFunc{}, false
}

func asyncNativeRefusalV3(
	functionID string,
	position frontend.Position,
	code string,
	reason string,
) *AsyncNativeAdmissionRefusalV3 {
	return &AsyncNativeAdmissionRefusalV3{
		Code:       code,
		FunctionID: functionID,
		Source:     frontend.FormatPos(position),
		Reason:     reason,
	}
}

func asyncNativeEffectsRequireMemoryV3(effects []string) bool {
	for _, effect := range effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

type asyncNativeSourceCollectorV3 struct {
	checked          *CheckedProgram
	fn               CheckedFunc
	sig              FuncSig
	descriptorByType map[string]string
	awaits           []AsyncNativeAwaitSiteV3
	awaitTargets     []string
	lifecycle        []AsyncNativeSourceLifecycleFactV3
	descriptorIDs    map[string]bool
	nodeKinds        []string
	callOrdinal      int
}

func (c *asyncNativeSourceCollectorV3) recordEntryFacts() {
	for index, name := range c.sig.ParamNames {
		if index >= len(c.sig.ParamReleaseDescriptors) ||
			c.sig.ParamReleaseDescriptors[index] == nil ||
			c.sig.ParamReleaseDescriptors[index].Kind != releasecontract.DescriptorRefConcrete {
			continue
		}
		ownership := ""
		if index < len(c.sig.ParamOwnership) {
			ownership = c.sig.ParamOwnership[index]
		}
		if ownership == "borrow" {
			continue
		}
		typeName := ""
		if index < len(c.sig.ParamTypes) {
			typeName = c.sig.ParamTypes[index]
		}
		descriptorID := c.sig.ParamReleaseDescriptors[index].DescriptorID
		c.addLifecycle(
			"birth",
			"entry:param:"+name,
			frontend.FormatPos(c.fn.Decl.Pos),
			"param:"+name,
			typeName,
			descriptorID,
			nil,
			"function_entry",
		)
	}
}

func (c *asyncNativeSourceCollectorV3) walkStmts(
	stmts []frontend.Stmt,
	guards []string,
) error {
	for _, stmt := range stmts {
		if err := c.walkStmt(stmt, guards); err != nil {
			return err
		}
	}
	return nil
}

func (c *asyncNativeSourceCollectorV3) walkStmt(
	stmt frontend.Stmt,
	guards []string,
) error {
	if stmt == nil {
		return nil
	}
	c.nodeKinds = append(c.nodeKinds, fmt.Sprintf("%T", stmt))
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return c.walkExpr(value.Value, guards, "local:"+value.Name, "")
	case *frontend.AssignStmt:
		if err := c.walkExpr(value.Target, guards, "", ""); err != nil {
			return err
		}
		if err := c.walkExpr(
			value.Value,
			guards,
			asyncNativeExprValueIDV3(value.Target),
			"",
		); err != nil {
			return err
		}
		return c.walkExpr(value.CompoundValue, guards, "", "")
	case *frontend.ReturnStmt:
		if err := c.walkExpr(value.Value, guards, "$return", ""); err != nil {
			return err
		}
		if ref := c.sig.ReturnReleaseDescriptor; ref != nil &&
			ref.Kind == releasecontract.DescriptorRefConcrete {
			c.addLifecycle(
				"transfer",
				asyncNativeSourceNodeIDV3("return", value.At),
				frontend.FormatPos(value.At),
				asyncNativeExprValueIDV3(value.Value),
				c.sig.ReturnType,
				ref.DescriptorID,
				guards,
				"function_return",
			)
		}
		return nil
	case *frontend.ThrowStmt:
		if err := c.walkExpr(value.Value, guards, "$throw", ""); err != nil {
			return err
		}
		if ref := c.sig.ThrowReleaseDescriptor; ref != nil &&
			ref.Kind == releasecontract.DescriptorRefConcrete {
			c.addLifecycle(
				"transfer",
				asyncNativeSourceNodeIDV3("throw", value.At),
				frontend.FormatPos(value.At),
				asyncNativeExprValueIDV3(value.Value),
				c.sig.ThrowsType,
				ref.DescriptorID,
				guards,
				"function_throw",
			)
		}
		return nil
	case *frontend.PrintStmt:
		return c.walkExpr(value.Value, guards, "", "")
	case *frontend.ExprStmt:
		return c.walkExpr(value.Expr, guards, "", "")
	case *frontend.ExpectStmt:
		return c.walkExpr(value.Cond, guards, "", "")
	case *frontend.DropStmt:
		if err := c.walkExpr(value.Value, guards, "", ""); err != nil {
			return err
		}
		c.recordExplicitConsume("drop", value.At, value.OwnerPath, value.Value, guards)
		return nil
	case *frontend.FreeStmt:
		if err := c.walkExpr(value.Value, guards, "", ""); err != nil {
			return err
		}
		c.recordExplicitConsume("free", value.At, value.OwnerPath, value.Value, guards)
		return nil
	case *frontend.IfStmt:
		if err := c.walkExpr(value.Cond, guards, "", ""); err != nil {
			return err
		}
		return c.walkTwoArms(
			value.Then,
			value.Else,
			guards,
			asyncNativeGuardIDV3("if", value.At),
		)
	case *frontend.IfLetStmt:
		if err := c.walkExpr(value.Value, guards, "", ""); err != nil {
			return err
		}
		if err := c.walkExpr(value.Pattern, guards, "", ""); err != nil {
			return err
		}
		return c.walkTwoArms(
			value.Then,
			value.Else,
			guards,
			asyncNativeGuardIDV3("if-let", value.At),
		)
	case *frontend.WhileStmt:
		if err := c.walkExpr(value.Cond, guards, "", ""); err != nil {
			return err
		}
		return c.walkStmts(
			value.Body,
			appendGuardV3(guards, asyncNativeGuardIDV3("while-body", value.At)),
		)
	case *frontend.ForRangeStmt:
		for _, expr := range []frontend.Expr{value.Start, value.End, value.Iterable} {
			if err := c.walkExpr(expr, guards, "", ""); err != nil {
				return err
			}
		}
		return c.walkStmts(
			value.Body,
			appendGuardV3(guards, asyncNativeGuardIDV3("for-body", value.At)),
		)
	case *frontend.MatchStmt:
		if err := c.walkExpr(value.Value, guards, "", ""); err != nil {
			return err
		}
		for index, item := range value.Cases {
			armGuards := appendGuardV3(
				guards,
				fmt.Sprintf("%s:arm:%d", asyncNativeGuardIDV3("match", value.At), index),
			)
			if err := c.walkExpr(item.Pattern, armGuards, "", ""); err != nil {
				return err
			}
			if err := c.walkExpr(item.Guard, armGuards, "", ""); err != nil {
				return err
			}
			if err := c.walkStmts(item.Body, armGuards); err != nil {
				return err
			}
		}
		return nil
	case *frontend.DeferStmt:
		return c.walkStmts(
			value.Body,
			appendGuardV3(guards, asyncNativeGuardIDV3("defer", value.At)),
		)
	case *frontend.UnsafeStmt:
		return c.walkStmts(value.Body, guards)
	case *frontend.IslandStmt:
		if err := c.walkExpr(value.Size, guards, "", ""); err != nil {
			return err
		}
		return c.walkStmts(value.Body, guards)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return nil
	default:
		return fmt.Errorf(
			"async native admission v3: unsupported checked statement %T",
			stmt,
		)
	}
}

func (c *asyncNativeSourceCollectorV3) walkTwoArms(
	thenBody []frontend.Stmt,
	elseBody []frontend.Stmt,
	guards []string,
	guardID string,
) error {
	if err := c.walkStmts(thenBody, appendGuardV3(guards, guardID+":true")); err != nil {
		return err
	}
	return c.walkStmts(elseBody, appendGuardV3(guards, guardID+":false"))
}

func (c *asyncNativeSourceCollectorV3) walkExpr(
	expr frontend.Expr,
	guards []string,
	destination string,
	awaitID string,
) error {
	if expr == nil {
		return nil
	}
	c.nodeKinds = append(c.nodeKinds, fmt.Sprintf("%T", expr))
	switch value := expr.(type) {
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.SomePatternExpr,
		*frontend.EnumCasePatternExpr:
		return nil
	case *frontend.ClosureExpr:
		return nil
	case *frontend.AwaitExpr:
		call, ok := value.X.(*frontend.CallExpr)
		if !ok {
			return asyncNativeRefusalV3(
				c.fn.Name,
				value.At,
				"ASYNCV3P1004",
				"suspension target is not a direct named call",
			)
		}
		c.nodeKinds = append(c.nodeKinds, fmt.Sprintf("%T", call))
		if c.checked == nil {
			for _, arg := range call.Args {
				if err := c.walkExpr(arg, guards, "", ""); err != nil {
					return err
				}
			}
			return nil
		}
		siteID := fmt.Sprintf(
			"await:%04d:%s",
			len(c.awaits),
			frontend.FormatPos(value.At),
		)
		target, targetSig, err := c.resolveCall(call, true)
		if err != nil {
			return err
		}
		if !targetSig.Async {
			return asyncNativeRefusalV3(
				c.fn.Name,
				value.At,
				"ASYNCV3P1005",
				fmt.Sprintf("await target %q is not async", target),
			)
		}
		targetFn, found := asyncNativeCheckedFunctionV3(c.checked, target)
		if !found || targetFn.Decl == nil {
			return asyncNativeRefusalV3(
				c.fn.Name,
				value.At,
				"ASYNCV3P1006",
				fmt.Sprintf("await target %q has no checked source body", target),
			)
		}
		targetBody, err := asyncNativeSourceBodyDigestV3(
			targetFn.Decl.Body,
			asyncNativeNodeKindsV3(targetFn.Decl.Body),
		)
		if err != nil {
			return err
		}
		targetContract, err := FunctionContractDigest(target, targetSig)
		if err != nil {
			return err
		}
		targetRequiresMemory := asyncNativeEffectsRequireMemoryV3(targetSig.Effects)
		targetLogical, err := callabi.DeriveLogicalCallABIDigestV3(
			callabi.LogicalCallABIRequestV3{
				FunctionContractDigest: targetContract,
				RequiresMemDomain:      targetRequiresMemory,
			},
		)
		if err != nil {
			return err
		}
		c.awaits = append(c.awaits, AsyncNativeAwaitSiteV3{
			NodeID:                     siteID,
			Source:                     frontend.FormatPos(value.At),
			CallSource:                 frontend.FormatPos(call.At),
			GuardIDs:                   cloneStringsV3(guards),
			Target:                     target,
			TargetSourceBodyDigest:     targetBody,
			TargetFunctionContract:     targetContract,
			TargetRequiresMemoryDomain: targetRequiresMemory,
			TargetLogicalCallABIDigest: targetLogical,
		})
		c.awaitTargets = append(c.awaitTargets, target)
		if err := c.recordCall(call, target, targetSig, guards, destination, siteID); err != nil {
			return err
		}
		for _, arg := range call.Args {
			if err := c.walkExpr(arg, guards, "", ""); err != nil {
				return err
			}
		}
		return nil
	case *frontend.TryExpr:
		return c.walkExpr(value.X, guards, destination, awaitID)
	case *frontend.UnaryExpr:
		return c.walkExpr(value.X, guards, destination, awaitID)
	case *frontend.BinaryExpr:
		if err := c.walkExpr(value.Left, guards, "", awaitID); err != nil {
			return err
		}
		return c.walkExpr(value.Right, guards, "", awaitID)
	case *frontend.CallExpr:
		if c.checked == nil {
			for _, arg := range value.Args {
				if err := c.walkExpr(arg, guards, "", ""); err != nil {
					return err
				}
			}
			return nil
		}
		target, targetSig, err := c.resolveCall(value, false)
		if err == nil && target != "" {
			if err := c.recordCall(
				value,
				target,
				targetSig,
				guards,
				destination,
				awaitID,
			); err != nil {
				return err
			}
		}
		for _, arg := range value.Args {
			if err := c.walkExpr(arg, guards, "", ""); err != nil {
				return err
			}
		}
		return nil
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if err := c.walkExpr(field.Value, guards, "", awaitID); err != nil {
				return err
			}
		}
		return nil
	case *frontend.FieldAccessExpr:
		return c.walkExpr(value.Base, guards, destination, awaitID)
	case *frontend.IndexExpr:
		if err := c.walkExpr(value.Base, guards, "", awaitID); err != nil {
			return err
		}
		return c.walkExpr(value.Index, guards, "", awaitID)
	case *frontend.MatchExpr:
		if err := c.walkExpr(value.Value, guards, "", awaitID); err != nil {
			return err
		}
		for index, item := range value.Cases {
			armGuards := appendGuardV3(
				guards,
				fmt.Sprintf(
					"%s:arm:%d",
					asyncNativeGuardIDV3("match-expr", value.At),
					index,
				),
			)
			for _, child := range []frontend.Expr{item.Pattern, item.Guard, item.Value} {
				if err := c.walkExpr(child, armGuards, destination, awaitID); err != nil {
					return err
				}
			}
		}
		return nil
	case *frontend.CatchExpr:
		if err := c.walkExpr(value.Call, guards, destination, awaitID); err != nil {
			return err
		}
		for index, item := range value.Cases {
			armGuards := appendGuardV3(
				guards,
				fmt.Sprintf(
					"%s:arm:%d",
					asyncNativeGuardIDV3("catch", value.At),
					index,
				),
			)
			for _, child := range []frontend.Expr{item.Pattern, item.Guard, item.Value} {
				if err := c.walkExpr(child, armGuards, destination, awaitID); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return fmt.Errorf(
			"async native admission v3: unsupported checked expression %T",
			expr,
		)
	}
}

func (c *asyncNativeSourceCollectorV3) resolveCall(
	call *frontend.CallExpr,
	required bool,
) (string, FuncSig, error) {
	var none FuncSig
	name, err := resolveCheckedCallName(
		call.Name,
		c.checked.FuncSigs,
		c.fn.Module,
		c.fn.Imports,
		call.At,
	)
	if err != nil {
		if !required {
			return "", none, err
		}
		return "", none, asyncNativeRefusalV3(
			c.fn.Name,
			call.At,
			"ASYNCV3P1007",
			"suspension target does not resolve to one checked named function",
		)
	}
	sig, found := c.checked.FuncSigs[name]
	if !found {
		if !required {
			return "", none, fmt.Errorf("unknown call target")
		}
		return "", none, asyncNativeRefusalV3(
			c.fn.Name,
			call.At,
			"ASYNCV3P1007",
			fmt.Sprintf("suspension target %q has no checked signature", name),
		)
	}
	return name, sig, nil
}

func (c *asyncNativeSourceCollectorV3) recordCall(
	call *frontend.CallExpr,
	target string,
	targetSig FuncSig,
	guards []string,
	destination string,
	awaitID string,
) error {
	c.callOrdinal++
	nodeID := fmt.Sprintf(
		"call:%04d:%s:%s",
		c.callOrdinal,
		target,
		frontend.FormatPos(call.At),
	)
	for index, arg := range call.Args {
		if index >= len(targetSig.ParamReleaseDescriptors) ||
			targetSig.ParamReleaseDescriptors[index] == nil ||
			targetSig.ParamReleaseDescriptors[index].Kind !=
				releasecontract.DescriptorRefConcrete {
			continue
		}
		ownership := ""
		if index < len(targetSig.ParamOwnership) {
			ownership = targetSig.ParamOwnership[index]
		}
		if ownership != "consume" {
			continue
		}
		factGuards := cloneStringsV3(guards)
		phase := "call_commit"
		if awaitID != "" {
			factGuards = appendGuardV3(factGuards, awaitID+":commit")
			phase = "suspend_commit"
		}
		typeName := ""
		if index < len(targetSig.ParamTypes) {
			typeName = targetSig.ParamTypes[index]
		}
		c.addLifecycle(
			"consume",
			nodeID,
			frontend.FormatPos(call.At),
			asyncNativeExprValueIDV3(arg),
			typeName,
			targetSig.ParamReleaseDescriptors[index].DescriptorID,
			factGuards,
			phase,
		)
	}
	if targetSig.ReturnReleaseDescriptor == nil ||
		targetSig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete {
		return nil
	}
	if destination == "" {
		destination = nodeID + ":result"
	}
	factGuards := cloneStringsV3(guards)
	phase := "call_success"
	if awaitID != "" {
		factGuards = appendGuardV3(factGuards, awaitID+":success")
		phase = "resume_success"
	}
	c.addLifecycle(
		"birth",
		nodeID,
		frontend.FormatPos(call.At),
		destination,
		targetSig.ReturnType,
		targetSig.ReturnReleaseDescriptor.DescriptorID,
		factGuards,
		phase,
	)
	return nil
}

func (c *asyncNativeSourceCollectorV3) recordExplicitConsume(
	kind string,
	position frontend.Position,
	ownerPath string,
	expr frontend.Expr,
	guards []string,
) {
	valueID := asyncNativeExprValueIDV3(expr)
	name := ownerPath
	if name == "" {
		if ident, ok := expr.(*frontend.IdentExpr); ok {
			name = ident.Name
		}
	}
	info, found := c.fn.Locals[name]
	if !found {
		return
	}
	descriptorID := c.descriptorByType[info.TypeName]
	if descriptorID == "" {
		return
	}
	c.addLifecycle(
		"consume",
		asyncNativeSourceNodeIDV3(kind, position),
		frontend.FormatPos(position),
		valueID,
		info.TypeName,
		descriptorID,
		guards,
		"explicit_"+kind,
	)
}

func (c *asyncNativeSourceCollectorV3) addLifecycle(
	kind string,
	sourceNodeID string,
	source string,
	valueID string,
	typeName string,
	descriptorID string,
	guards []string,
	phase string,
) {
	if c.descriptorIDs == nil {
		c.descriptorIDs = map[string]bool{}
	}
	c.descriptorIDs[descriptorID] = true
	c.lifecycle = append(c.lifecycle, AsyncNativeSourceLifecycleFactV3{
		ID:           fmt.Sprintf("source-lifecycle:%04d", len(c.lifecycle)),
		Kind:         kind,
		SourceNodeID: sourceNodeID,
		Source:       source,
		ValueID:      valueID,
		TypeName:     typeName,
		DescriptorID: descriptorID,
		GuardIDs:     cloneStringsV3(guards),
		Phase:        phase,
	})
}

func asyncNativeDescriptorByTypeV3(funcs map[string]FuncSig) map[string]string {
	result := map[string]string{}
	bind := func(typeName string, ref *releasecontract.ReleaseDescriptorRefV1) {
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
			ref.DescriptorID == "" {
			return
		}
		if current := result[typeName]; current == "" || current == ref.DescriptorID {
			result[typeName] = ref.DescriptorID
		}
	}
	for _, sig := range funcs {
		for index, typeName := range sig.ParamTypes {
			if index < len(sig.ParamReleaseDescriptors) {
				bind(typeName, sig.ParamReleaseDescriptors[index])
			}
		}
		bind(sig.ReturnType, sig.ReturnReleaseDescriptor)
		bind(sig.ThrowsType, sig.ThrowReleaseDescriptor)
	}
	return result
}

func asyncNativeDescriptorClosureV3(
	pool []releasecontract.ReleaseDescriptorV1,
	roots map[string]bool,
) ([]releasecontract.ReleaseDescriptorV1, error) {
	byID := make(map[string]releasecontract.ReleaseDescriptorV1, len(pool))
	for _, descriptor := range pool {
		byID[descriptor.ID] = descriptor
	}
	selected := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if id == "" || selected[id] {
			return nil
		}
		descriptor, ok := byID[id]
		if !ok {
			return fmt.Errorf("unknown descriptor %q", id)
		}
		if err := releasecontract.ValidateReleaseDescriptorV1(descriptor); err != nil {
			return err
		}
		selected[id] = true
		for _, child := range descriptor.Children {
			if child.DescriptorID != "" {
				if err := visit(child.DescriptorID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for id := range roots {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	result := make([]releasecontract.ReleaseDescriptorV1, 0, len(selected))
	for id := range selected {
		result = append(result, releasecontract.CanonicalReleaseDescriptorV1(byID[id]))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func asyncNativeSourceBodyDigestV3(
	body []frontend.Stmt,
	nodeKinds []string,
) (string, error) {
	payload := struct {
		Schema    string          `json:"schema"`
		Body      []frontend.Stmt `json:"body"`
		NodeKinds []string        `json:"node_kinds"`
	}{
		Schema:    "tetra.checked-source-body.v3",
		Body:      body,
		NodeKinds: nodeKinds,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "source-body:sha256:" + hex.EncodeToString(sum[:]), nil
}

func asyncNativeNodeKindsV3(body []frontend.Stmt) []string {
	collector := asyncNativeSourceCollectorV3{}
	_ = collector.walkStmts(body, nil)
	return collector.nodeKinds
}

func asyncNativeSourceNodeIDV3(kind string, position frontend.Position) string {
	return "source:" + kind + ":" + frontend.FormatPos(position)
}

func asyncNativeGuardIDV3(kind string, position frontend.Position) string {
	return "guard:" + kind + ":" + frontend.FormatPos(position)
}

func asyncNativeExprValueIDV3(expr frontend.Expr) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return "source:" + value.Name
	case *frontend.FieldAccessExpr:
		return asyncNativeExprValueIDV3(value.Base) + "." + value.Field
	case *frontend.IndexExpr:
		return asyncNativeExprValueIDV3(value.Base) + "[]"
	case nil:
		return "source:none"
	default:
		return asyncNativeSourceNodeIDV3("expr", expr.Pos())
	}
}

func appendGuardV3(guards []string, guard string) []string {
	result := cloneStringsV3(guards)
	return append(result, guard)
}

func cloneStringsV3(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return append([]string(nil), values...)
}

type asyncNativeShapeFeatureV3 struct {
	priority int
	code     string
	reason   string
}

func asyncNativeShapeRefusalV3(
	checked *CheckedProgram,
	fn CheckedFunc,
	sig FuncSig,
	awaitTargets []string,
) *AsyncNativeAdmissionRefusalV3 {
	feature := asyncNativeShapeFeatureV3{}
	consider := func(candidate asyncNativeShapeFeatureV3) {
		if candidate.priority > feature.priority {
			feature = candidate
		}
	}
	if sig.Generic || sig.GenericArity != 0 {
		consider(asyncNativeTypedFeatureV3())
	}
	if sig.ThrowsType != "" {
		consider(asyncNativeTypedFeatureV3())
	}
	for index, typeName := range sig.ParamTypes {
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		consider(asyncNativeTypeFeatureV3(
			typeName,
			ownership,
			false,
			checked.Types,
			map[string]bool{},
		))
	}
	consider(asyncNativeTypeFeatureV3(
		sig.ReturnType,
		sig.ReturnOwnership,
		false,
		checked.Types,
		map[string]bool{},
	))
	for _, local := range fn.Locals {
		consider(asyncNativeTypeFeatureV3(
			local.TypeName,
			"",
			false,
			checked.Types,
			map[string]bool{},
		))
	}
	for _, target := range awaitTargets {
		targetSig, ok := checked.FuncSigs[target]
		if !ok {
			continue
		}
		if targetSig.Generic || targetSig.GenericArity != 0 || targetSig.ThrowsType != "" {
			consider(asyncNativeTypedFeatureV3())
		}
		for index, typeName := range targetSig.ParamTypes {
			ownership := ""
			if index < len(targetSig.ParamOwnership) {
				ownership = targetSig.ParamOwnership[index]
			}
			consider(asyncNativeTypeFeatureV3(
				typeName,
				ownership,
				false,
				checked.Types,
				map[string]bool{},
			))
		}
		consider(asyncNativeTypeFeatureV3(
			targetSig.ReturnType,
			targetSig.ReturnOwnership,
			false,
			checked.Types,
			map[string]bool{},
		))
	}
	if feature.priority == 0 {
		return nil
	}
	return asyncNativeRefusalV3(
		fn.Name,
		fn.Decl.Pos,
		feature.code,
		feature.reason,
	)
}

func asyncNativeTypeFeatureV3(
	typeName string,
	ownership string,
	nested bool,
	types map[string]*TypeInfo,
	seen map[string]bool,
) asyncNativeShapeFeatureV3 {
	if ownership == "inout" {
		return asyncNativeShapeFeatureV3{
			priority: 100,
			code:     "ASYNCV3P1110",
			reason:   AsyncNativeRefusalInoutV3,
		}
	}
	if typeName == "" {
		return asyncNativeShapeFeatureV3{}
	}
	if seen[typeName] {
		return asyncNativeTypedFeatureV3()
	}
	if typeName == "actor" || typeName == "task.i32" || typeName == "task.group" {
		return asyncNativeAffineFeatureV3()
	}
	seen[typeName] = true
	defer delete(seen, typeName)
	info := types[typeName]
	if info == nil {
		switch {
		case typeName == "i32" || typeName == "Int":
			return asyncNativeShapeFeatureV3{}
		case typeName == "ptr" || typeName == "cap.mem" ||
			strings.HasPrefix(typeName, "raw."):
			return asyncNativePointerFeatureV3()
		case typeName == "str" || typeName == "String":
			return asyncNativeStringFeatureV3()
		case typeName == "[]u8" && ownership == "borrow":
			return asyncNativeBorrowedU8FeatureV3()
		case typeName == "[]u8" && !nested:
			return asyncNativeShapeFeatureV3{}
		case strings.HasPrefix(typeName, "[]"):
			return asyncNativeCollectionFeatureV3()
		default:
			return asyncNativeTypedFeatureV3()
		}
	}
	if info.Affine || info.Kind == TypeActor {
		return asyncNativeAffineFeatureV3()
	}
	switch info.Kind {
	case TypeI32:
		return asyncNativeShapeFeatureV3{}
	case TypePtr, TypeCap:
		return asyncNativePointerFeatureV3()
	case TypeStr:
		return asyncNativeStringFeatureV3()
	case TypeSlice:
		if info.ElemType == "u8" && ownership == "borrow" && !nested {
			return asyncNativeBorrowedU8FeatureV3()
		}
		if info.ElemType == "u8" && !nested {
			return asyncNativeShapeFeatureV3{}
		}
		return asyncNativeCollectionFeatureV3()
	case TypeStruct:
		feature := asyncNativeShapeFeatureV3{}
		for _, field := range info.Fields {
			candidate := asyncNativeTypeFeatureV3(
				field.TypeName,
				"",
				true,
				types,
				seen,
			)
			if candidate.priority > feature.priority {
				feature = candidate
			}
		}
		if feature.priority != 0 {
			return feature
		}
		return asyncNativeTypedFeatureV3()
	case TypeEnum:
		feature := asyncNativeShapeFeatureV3{}
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				candidate := asyncNativeTypeFeatureV3(
					payload,
					"",
					true,
					types,
					seen,
				)
				if candidate.priority > feature.priority {
					feature = candidate
				}
			}
		}
		if feature.priority != 0 {
			return feature
		}
		return asyncNativeTypedFeatureV3()
	case TypeOptional:
		feature := asyncNativeTypeFeatureV3(
			info.ElemType,
			"",
			true,
			types,
			seen,
		)
		if feature.priority != 0 {
			return feature
		}
		return asyncNativeTypedFeatureV3()
	case TypeArray:
		return asyncNativeCollectionFeatureV3()
	default:
		return asyncNativeTypedFeatureV3()
	}
}

func asyncNativeTypedFeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 40,
		code:     "ASYNCV3P1104",
		reason:   AsyncNativeRefusalTypedCarrierV3,
	}
}

func asyncNativeBorrowedU8FeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 55,
		code:     "ASYNCV3P1105",
		reason:   AsyncNativeRefusalBorrowedU8V3,
	}
}

func asyncNativeCollectionFeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 60,
		code:     "ASYNCV3P1106",
		reason:   AsyncNativeRefusalCollectionV3,
	}
}

func asyncNativeStringFeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 70,
		code:     "ASYNCV3P1107",
		reason:   AsyncNativeRefusalStringV3,
	}
}

func asyncNativeAffineFeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 80,
		code:     "ASYNCV3P1108",
		reason:   AsyncNativeRefusalAffineV3,
	}
}

func asyncNativePointerFeatureV3() asyncNativeShapeFeatureV3 {
	return asyncNativeShapeFeatureV3{
		priority: 90,
		code:     "ASYNCV3P1109",
		reason:   AsyncNativeRefusalPointerV3,
	}
}
