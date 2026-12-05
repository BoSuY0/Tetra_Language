package semantics

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

type semanticInterproceduralFunction struct {
	fn              *frontend.FuncDecl
	module          string
	interfaceModule bool
	imports         map[string]string
	globals         map[string]GlobalInfo
}

type semanticCallSnapshotV1 struct {
	name      string
	args      []frontend.Expr
	argLabels []string
}

func captureSemanticCallSnapshotsV1(
	stmts []frontend.Stmt,
) map[*frontend.CallExpr]semanticCallSnapshotV1 {
	out := make(map[*frontend.CallExpr]semanticCallSnapshotV1)
	visited := make(map[uintptr]struct{})
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		if !value.IsValid() {
			return
		}
		switch value.Kind() {
		case reflect.Interface:
			if !value.IsNil() {
				walk(value.Elem())
			}
		case reflect.Pointer:
			if value.IsNil() {
				return
			}
			pointer := value.Pointer()
			if _, ok := visited[pointer]; ok {
				return
			}
			visited[pointer] = struct{}{}
			if value.Type() == reflect.TypeOf((*frontend.CallExpr)(nil)) {
				call := value.Interface().(*frontend.CallExpr)
				out[call] = semanticCallSnapshotV1{
					name:      call.Name,
					args:      append([]frontend.Expr(nil), call.Args...),
					argLabels: append([]string(nil), call.ArgLabels...),
				}
			}
			walk(value.Elem())
		case reflect.Struct:
			for index := 0; index < value.NumField(); index++ {
				field := value.Field(index)
				if field.CanInterface() {
					walk(field)
				}
			}
		case reflect.Slice, reflect.Array:
			for index := 0; index < value.Len(); index++ {
				walk(value.Index(index))
			}
		}
	}
	walk(reflect.ValueOf(stmts))
	return out
}

func restoreSemanticCallSnapshotsV1(
	snapshots map[*frontend.CallExpr]semanticCallSnapshotV1,
) {
	for call, snapshot := range snapshots {
		call.Name = snapshot.name
		call.Args = append([]frontend.Expr(nil), snapshot.args...)
		call.ArgLabels = append([]string(nil), snapshot.argLabels...)
	}
}

func seedOwnedAllocationSliceReturnGreatestFixedPoint(
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	contexts map[string]semanticInterproceduralFunction,
	canonical bool,
) error {
	aggregateRoots := map[string]*releasecontract.ReleaseDescriptorRefV1{}
	if canonical {
		var err error
		aggregateRoots, _, err = deriveSemanticAggregateDescriptorsV1(types, true)
		if err != nil {
			return fmt.Errorf("seed aggregate return descriptors: %w", err)
		}
	}
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context := contexts[name]
		if context.interfaceModule || context.fn == nil ||
			len(context.fn.Body) == 0 {
			continue
		}
		sig, ok := funcs[name]
		if !ok || !sig.ReleaseContractLocal ||
			semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
			sig.ReturnReleaseDescriptor != nil {
			continue
		}
		descriptorType := sig.ReturnType
		if !ownedAllocationSliceType(descriptorType) {
			if canonical {
				if _, supported := OwnedReleaseSumLeavesV2(descriptorType, types); !supported ||
					aggregateRoots[descriptorType] == nil {
					continue
				}
				sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(
					aggregateRoots[descriptorType],
				)
				funcs[name] = sig
				continue
			}
			// The canonical lane gives an aggregate return its composite
			// descriptor; the single-field escape descriptor is the default
			// lane's.
			fieldType, escapes := aggregateEscapeReturnFieldTypeV1(
				context.fn,
				sig,
				funcs,
				types,
				context.module,
				context.imports,
			)
			if !escapes {
				continue
			}
			descriptorType = fieldType
		}
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
			descriptorType,
		)
		if err != nil {
			return fmt.Errorf(
				"seed owned allocation return for %s: %w",
				name,
				err,
			)
		}
		sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
		funcs[name] = sig
	}
	return nil
}

// seedAggregateConsumeSinkParamFixedPointV1 gives a `consume` aggregate
// parameter the release descriptor that makes its allocation releasable, and
// lifts the signature quarantine off the frame in the same breath.
//
// Both halves are one decision on purpose. The quarantine is seeded on the
// signature alone, before any body is read, and the descriptor is what PLIR
// reads to mint the binding the frame's exits retire. A frame cleared without
// a descriptor would reach lowering with an empty owner list and leak; a
// descriptor without the clearance would advertise a claim on a function the
// build refuses. Deciding both here, from one call to the proof, keeps them
// from ever disagreeing.
//
// The marker is cleared under both names the quarantine seeder wrote it to --
// the qualified one and the bare one -- because a caller may resolve either.
func seedAggregateConsumeSinkParamFixedPointV1(
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	contexts map[string]semanticInterproceduralFunction,
	canonical bool,
) error {
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context := contexts[name]
		if context.interfaceModule || context.fn == nil ||
			len(context.fn.Body) == 0 {
			continue
		}
		sig, ok := funcs[name]
		if canonical || !ok || !sig.ReleaseContractLocal {
			continue
		}
		index, fieldType, sinks := aggregateConsumeSinkFieldTypeV1(
			context.fn,
			sig,
			funcs,
			types,
			context.module,
			context.imports,
		)
		if !sinks || index >= len(sig.ParamTypes) ||
			semanticReleaseRefAt(sig.ParamReleaseDescriptors, index) != nil {
			continue
		}
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(fieldType)
		if err != nil {
			return fmt.Errorf(
				"seed aggregate consume sink for %s: %w",
				name,
				err,
			)
		}
		for _, alias := range []string{name, context.fn.Name} {
			aliased, found := funcs[alias]
			if !found || aliased.ReturnType != sig.ReturnType ||
				len(aliased.ParamTypes) != len(sig.ParamTypes) {
				continue
			}
			roots := cloneSemanticReleaseRefs(
				aliased.ParamReleaseDescriptors,
				len(aliased.ParamTypes),
			)
			roots[index] = cloneSemanticReleaseRef(derived.Root)
			aliased.ParamReleaseDescriptors = roots
			if aliased.ReleaseLifecycleUnsupported ==
				ReleaseLifecycleUnsupportedAggregateTransferV1 {
				aliased.ReleaseLifecycleUnsupported = ""
			}
			funcs[alias] = aliased
		}
	}
	return nil
}

// semanticReleaseRefAt reads one release root out of a parameter list that may
// be shorter than the signature it belongs to.
func semanticReleaseRefAt(
	refs []*releasecontract.ReleaseDescriptorRefV1,
	index int,
) *releasecontract.ReleaseDescriptorRefV1 {
	if index < 0 || index >= len(refs) {
		return nil
	}
	return refs[index]
}

func buildSemanticInterproceduralPlan(
	world *module.World,
	analysisFiles []*frontend.FileAST,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globalsByModule map[string]map[string]GlobalInfo,
	cachedFunctions map[string]CheckedFunc,
	contractDigests *semanticsmodel.FunctionContractDigestMemo,
) (semanticsflow.InterproceduralResult, map[string]semanticInterproceduralFunction, error) {
	contexts := make(map[string]semanticInterproceduralFunction)
	nodes := make([]semanticsflow.InterproceduralNode, 0, len(funcs))
	seen := map[string]bool{}
	closureScheduleAfter := map[string][]string{}
	analysisOrder := map[string]int{}
	for _, file := range analysisFiles {
		if file == nil {
			continue
		}
		moduleName := file.Module
		imports, err := collectImportAliases(file)
		if err != nil {
			return semanticsflow.InterproceduralResult{}, nil, err
		}
		interfaceModule := world != nil && world.InterfaceModules[moduleName]
		globals := globalsByModule[moduleName]
		for _, fn := range file.Funcs {
			fullName := checkedFuncFullName(moduleName, fn)
			if _, cached := cachedFunctions[fullName]; cached {
				continue
			}
			sig, ok := funcs[fullName]
			if !ok {
				continue
			}
			if sig.Generic || len(fn.TypeParams) > 0 {
				continue
			}
			directCalls, err := collectSemanticInterproceduralDirectCalls(
				fn.Body,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				fullName,
				closureScheduleAfter,
			)
			if err != nil {
				return semanticsflow.InterproceduralResult{}, nil, err
			}
			bodyKind := semanticsflow.InterproceduralBodySource
			if interfaceModule {
				bodyKind = semanticsflow.InterproceduralBodyInterface
			}
			contexts[fullName] = semanticInterproceduralFunction{
				fn:              fn,
				module:          moduleName,
				interfaceModule: interfaceModule,
				imports:         imports,
				globals:         globals,
			}
			analysisOrder[fullName] = len(analysisOrder)
			nodes = append(nodes, semanticsflow.InterproceduralNode{
				Name:     fullName,
				BodyKind: bodyKind,
				ExplicitContract: semanticFuncSigHasExplicitInterproceduralContract(
					sig,
				) ||
					!interfaceModule,
				Signature:   sig,
				DirectCalls: directCalls,
				ScheduleAfter: sortedUniqueSemanticStrings(
					closureScheduleAfter[fullName],
				),
				NeedsReturnRegion: sig.ReturnOwnership == "borrow" ||
					typeMayContainRegion(sig.ReturnType, types),
				NeedsReturnResource: typeContainsResourceHandle(sig.ReturnType, types),
				NeedsThrowResource:  typeContainsResourceHandle(sig.ThrowsType, types),
			})
			seen[fullName] = true
		}
	}
	names := make([]string, 0, len(funcs))
	for name := range funcs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if seen[name] {
			continue
		}
		sig := funcs[name]
		if sig.Generic {
			continue
		}
		nodes = append(nodes, semanticsflow.InterproceduralNode{
			Name:             name,
			BodyKind:         semanticsflow.InterproceduralBodyExternal,
			ExplicitContract: true,
			Signature:        sig,
		})
	}
	result, err := semanticsflow.ComputeInterproceduralFixedPoint(
		nodes,
		semanticsflow.InterproceduralOptions{
			MaxSCCIterations: semanticsflow.MaxInterproceduralSCCIterations,
			ContractDigests:  contractDigests,
		},
	)
	if err != nil {
		return semanticsflow.InterproceduralResult{}, nil, err
	}
	result.SCCs = reorderSemanticInterproceduralSCCMembers(result.SCCs, analysisOrder)
	return result, contexts, nil
}

func semanticFuncSigHasExplicitInterproceduralContract(sig FuncSig) bool {
	return sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnRegionParam != regionNone ||
		len(sig.ReturnRegionSummary) > 0 ||
		len(sig.ReturnOwnerSummary) > 0 ||
		sig.ReturnResourceParam != regionNone ||
		sig.ReturnResourcePath != "" ||
		len(sig.ReturnResourceSummary) > 0 ||
		len(sig.ThrowResourceSummary) > 0 ||
		sig.ReturnFunctionSymbol != "" ||
		sig.ReturnFunctionParamName != "" ||
		len(sig.ReturnFunctionCaptures) > 0 ||
		sig.ReturnFunctionTouchesMutableGlobals ||
		sig.ReturnFunctionEscapeKind != "" ||
		sig.ReturnFunctionHandleValue ||
		len(sig.ReturnFunctionFields) > 0 ||
		len(sig.ReturnEnumPayloadFunctions) > 0 ||
		len(sig.ReturnEnumPayloadFields) > 0 ||
		sig.TouchesMutableGlobals
}

func semanticInterproceduralDigestVector(
	names []string,
	funcs map[string]FuncSig,
	digests *semanticsmodel.FunctionContractDigestMemo,
) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, name := range names {
		sig, ok := funcs[name]
		if !ok {
			continue
		}
		digest, err := digests.Digest(
			name,
			semanticInterproceduralDigestSig(sig),
		)
		if err != nil {
			return nil, err
		}
		out = append(out, digest)
	}
	return out, nil
}

func semanticInterproceduralSideDigest(
	returnSecretTaint map[string]bool,
	paramSecretTaint map[string]map[string]bool,
) string {
	var b strings.Builder
	returnNames := make([]string, 0, len(returnSecretTaint))
	for name := range returnSecretTaint {
		returnNames = append(returnNames, name)
	}
	sort.Strings(returnNames)
	for _, name := range returnNames {
		b.WriteString("return:")
		b.WriteString(name)
		if returnSecretTaint[name] {
			b.WriteString("=1\n")
		} else {
			b.WriteString("=0\n")
		}
	}
	paramNames := make([]string, 0, len(paramSecretTaint))
	for name := range paramSecretTaint {
		paramNames = append(paramNames, name)
	}
	sort.Strings(paramNames)
	for _, name := range paramNames {
		params := paramSecretTaint[name]
		paramKeys := make([]string, 0, len(params))
		for param := range params {
			paramKeys = append(paramKeys, param)
		}
		sort.Strings(paramKeys)
		for _, param := range paramKeys {
			b.WriteString("param:")
			b.WriteString(name)
			b.WriteString(":")
			b.WriteString(param)
			if params[param] {
				b.WriteString("=1\n")
			} else {
				b.WriteString("=0\n")
			}
		}
	}
	return b.String()
}

func reorderSemanticInterproceduralSCCMembers(
	sccs [][]string,
	analysisOrder map[string]int,
) [][]string {
	out := make([][]string, len(sccs))
	for i, scc := range sccs {
		out[i] = append([]string(nil), scc...)
		sort.SliceStable(out[i], func(a, b int) bool {
			leftOrder, leftOK := analysisOrder[out[i][a]]
			rightOrder, rightOK := analysisOrder[out[i][b]]
			if leftOK && rightOK && leftOrder != rightOrder {
				return leftOrder < rightOrder
			}
			if leftOK != rightOK {
				return leftOK
			}
			return out[i][a] < out[i][b]
		})
	}
	return out
}

func semanticInterproceduralDigestSig(sig FuncSig) FuncSig {
	out := semanticsmodel.CloneFuncSig(sig)
	paramCount := len(out.ParamTypes)
	out.ParamNames = padStringContractVector(out.ParamNames, paramCount)
	out.ParamOwnership = padStringContractVector(out.ParamOwnership, paramCount)
	out.ParamFunctionTypes = padBoolContractVector(out.ParamFunctionTypes, paramCount)
	out.ParamFunctionParams = padStringSliceContractVector(
		out.ParamFunctionParams,
		paramCount,
	)
	out.ParamFunctionOwnership = padStringSliceContractVector(
		out.ParamFunctionOwnership,
		paramCount,
	)
	out.ParamFunctionReturns = padStringContractVector(
		out.ParamFunctionReturns,
		paramCount,
	)
	out.ParamFunctionReturnOwnership = padStringContractVector(
		out.ParamFunctionReturnOwnership,
		paramCount,
	)
	out.ParamFunctionThrows = padStringContractVector(
		out.ParamFunctionThrows,
		paramCount,
	)
	out.ParamFunctionEffects = padStringSliceContractVector(
		out.ParamFunctionEffects,
		paramCount,
	)
	return out
}

func padStringContractVector(in []string, n int) []string {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		return append([]string(nil), in[:n]...)
	}
	out := make([]string, n)
	copy(out, in)
	return out
}

func padBoolContractVector(in []bool, n int) []bool {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		return append([]bool(nil), in[:n]...)
	}
	out := make([]bool, n)
	copy(out, in)
	return out
}

func padStringSliceContractVector(in [][]string, n int) [][]string {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		out := make([][]string, n)
		for i := range out {
			out[i] = append([]string(nil), in[i]...)
		}
		return out
	}
	out := make([][]string, n)
	for i := range in {
		out[i] = append([]string(nil), in[i]...)
	}
	return out
}

func sortedUniqueSemanticStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	n := 0
	for _, value := range out {
		if value == "" {
			continue
		}
		if n > 0 && out[n-1] == value {
			continue
		}
		out[n] = value
		n++
	}
	return out[:n]
}

func collectSemanticInterproceduralDirectCalls(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) ([]string, error) {
	calls := map[string]struct{}{}
	for _, stmt := range stmts {
		if err := collectSemanticInterproceduralCallsFromStmt(
			stmt,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(calls))
	for name := range calls {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

func collectSemanticInterproceduralCallsFromStmt(
	stmt frontend.Stmt,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	switch s := stmt.(type) {
	case *frontend.PrintStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ReturnStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ThrowStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.DeferStmt:
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.LetStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.AssignStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Target,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			s.CompoundValue,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IfStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromStmts(
			s.Then,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Else,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IfLetStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Pattern,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromStmts(
			s.Then,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Else,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.WhileStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ForRangeStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Start,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.End,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Iterable,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.MatchStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, matchCase := range s.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromStmts(
				matchCase.Body,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.FreeStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.DropStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.UnsafeStmt:
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IslandStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Size,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ExprStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Expr,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ExpectStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	}
	return nil
}

func collectSemanticInterproceduralCallsFromStmts(
	stmts []frontend.Stmt,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	for _, stmt := range stmts {
		if err := collectSemanticInterproceduralCallsFromStmt(
			stmt,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err != nil {
			return err
		}
	}
	return nil
}

func collectSemanticInterproceduralCallsFromExpr(
	expr frontend.Expr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.BinaryExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Left,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			e.Right,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.UnaryExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.TryExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.AwaitExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.CallExpr:
		if global, ok := globals[e.Name]; ok && global.FunctionTypeValue && global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
		}
		_, _, enumConstructor, err := resolveEnumCaseConstructorCall(
			e,
			types,
			moduleName,
			imports,
		)
		if err != nil {
			return err
		}
		resolved := ""
		var callSig FuncSig
		hasCallSig := false
		if !enumConstructor {
			resolved, err = resolveKnownCallName(e.Name, funcs, moduleName, imports, e.At)
			if err != nil {
				return err
			}
			callSig, hasCallSig = funcs[resolved]
			if hasCallSig {
				calls[resolved] = struct{}{}
			}
			collectSemanticInterproceduralBuiltinTarget(
				resolved,
				e,
				calls,
				funcs,
				moduleName,
				imports,
			)
		}
		for i, arg := range e.Args {
			if hasCallSig &&
				i < len(callSig.ParamFunctionTypes) &&
				callSig.ParamFunctionTypes[i] {
				collectSemanticInterproceduralCallableTarget(
					arg,
					calls,
					funcs,
					globals,
					moduleName,
					imports,
				)
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				arg,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		target := closureFunctionValueName(e, funcs, moduleName)
		if target != "" && target != ownerName {
			if _, ok := funcs[target]; ok {
				closureScheduleAfter[target] = append(closureScheduleAfter[target], ownerName)
				closureScheduleAfter[ownerName] = append(closureScheduleAfter[ownerName], target)
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := collectSemanticInterproceduralCallsFromExpr(
				field.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.Base,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IndexExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Base,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			e.Index,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.MatchExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, matchCase := range e.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Call,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, catchCase := range e.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	}
	return nil
}

func collectSemanticInterproceduralBuiltinTarget(
	resolved string,
	call *frontend.CallExpr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	moduleName string,
	imports map[string]string,
) {
	if call == nil {
		return
	}
	targetArg := -1
	switch resolved {
	case "core.spawn", "core.task_spawn_i32", "core.task_spawn_i32_typed":
		targetArg = 0
	case "core.task_spawn_group_i32", "core.task_spawn_group_i32_typed":
		targetArg = 1
	}
	if targetArg < 0 || targetArg >= len(call.Args) {
		return
	}
	lit, ok := call.Args[targetArg].(*frontend.StringLitExpr)
	if !ok || len(lit.Value) == 0 {
		return
	}
	target, err := resolveKnownCallName(
		string(lit.Value),
		funcs,
		moduleName,
		imports,
		call.At,
	)
	if err != nil {
		return
	}
	if sig, ok := funcs[target]; ok && !sig.Generic {
		calls[target] = struct{}{}
	}
}

func collectSemanticInterproceduralCallableTarget(
	expr frontend.Expr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
) {
	switch v := expr.(type) {
	case *frontend.ClosureExpr:
		target := closureFunctionValueName(v, funcs, moduleName)
		if target != "" {
			if _, ok := funcs[target]; ok {
				calls[target] = struct{}{}
			}
		}
	case *frontend.IdentExpr:
		if global, ok := globals[v.Name]; ok && global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
			return
		}
		resolved, err := resolveCheckedCallName(v.Name, funcs, moduleName, imports, v.At)
		if err != nil {
			return
		}
		if sig, ok := funcs[resolved]; ok && !sig.Generic {
			calls[resolved] = struct{}{}
		}
	case *frontend.FieldAccessExpr:
		if global, _, ok, err := resolveFunctionTypedGlobalFieldAccess(v, globals, funcs); err == nil &&
			ok &&
			global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
			return
		}
		if target, ok := resolveImportedFunctionFieldAccess(v, funcs, moduleName, imports); ok {
			calls[target] = struct{}{}
		}
	}
}
