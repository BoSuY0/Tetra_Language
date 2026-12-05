package proof

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

const entryLedgerImport = "tetra_language/compiler/internal/entryledger"

var entryLedgerExports = map[string]bool{
	"AcquireIncrementalSession":  true,
	"BeginBuild":                 true,
	"BeginNamedBuild":            true,
	"Build.Finish":               true,
	"Build.RecordValue":          true,
	"Build.Refuse":               true,
	"CaptureIR":                  true,
	"CompilerDigest":             true,
	"Digest":                     true,
	"EnableReplayTrace":          true,
	"Enabled":                    true,
	"EnvironmentAllowed":         true,
	"EnvironmentDigest":          true,
	"EnvironmentValueDigest":     true,
	"GlobDirectoryState":         true,
	"OverrideReplayImageRoot":    true,
	"ReadEnvironmentSnapshot":    true,
	"RecorderControl":            true,
	"RegisterIncrementalSession": true,
	"RuntimeDigest":              true,
	"Unrecordable":               true,
}

// Only recorder writes with no return value are bypassed. Other exports expose
// process, filesystem, or recorder state and remain unknown when reached.
var recorderOnlyExports = map[string]bool{
	"Build.Finish":      true,
	"Build.RecordValue": true,
	"Build.Refuse":      true,
	"CaptureIR":         true,
	"Unrecordable":      true,
}

func (s *TypedProcessClassifier) allowLedgerBoundary(
	caller *typedPackage, node ast.Node, parents map[ast.Node]ast.Node, id *ast.Ident, fn *types.Func,
) bool {
	file := caller.fset.File(node.Pos())
	if file == nil || strings.HasSuffix(file.Name(), "_test.go") ||
		!strings.HasPrefix(plainImport(caller.meta.ImportPath), "tetra_language/compiler/") &&
			plainImport(caller.meta.ImportPath) != "tetra_language/compiler" {
		return false
	}
	if !s.ledgerChecked {
		s.ledgerChecked = true
		ledger, ledgerErr := s.sourcePackage(caller, entryLedgerImport)
		capture, captureErr := s.sourcePackage(caller, entryLedgerImport+"/capture")
		s.ledgerValid = ledgerErr == nil && captureErr == nil && entryLedgerSnapshotValid(ledger, capture)
	}
	if !s.ledgerValid {
		return false
	}
	key := typedFunctionKey(fn)
	if key == "Unrecordable" {
		return true
	}
	selector, ok := parents[id].(*ast.SelectorExpr)
	if !ok {
		return false
	}
	call, ok := parents[selector].(*ast.CallExpr)
	if !ok || call.Fun != selector {
		return false
	}
	if key == "CaptureIR" {
		return len(call.Args) == 3
	}
	if recorderOnlyExports[key] {
		return ledgerRecorderCallSafe(caller.info, call, key) &&
			ledgerReceiverFromBegin(caller.info, node, parents, selector.X)
	}
	if key == "Enabled" {
		return withinReviewedLedgerRegion(reviewedLedgerRegion(caller, node), call) ||
			ledgerEnabledGuard(caller.info, node, parents, call)
	}
	if key == "AcquireIncrementalSession" || key == "RegisterIncrementalSession" {
		return withinReviewedLedgerRegion(reviewedLedgerRegion(caller, node), call)
	}
	return (fn.Name() == "BeginBuild" || fn.Name() == "BeginNamedBuild") &&
		ledgerHandleSafe(caller.info, node, parents, id)
}

// This checks handle flow only. The caller must also scan serialization and
// error callbacks before treating a recorder call as safe.
func ledgerRecorderCallSafe(info *types.Info, call *ast.CallExpr, key string) bool {
	switch key {
	case "Build.Refuse":
		return len(call.Args) == 1
	case "Build.Finish":
		return len(call.Args) == 2
	case "Build.RecordValue":
		return len(call.Args) == 2
	}
	return false
}

// Enabled may guard recorder calls, but it may not control ordinary work.
func ledgerEnabledGuard(
	info *types.Info, node ast.Node, parents map[ast.Node]ast.Node, call *ast.CallExpr,
) bool {
	if guard, ok := parents[call].(*ast.IfStmt); ok {
		return guard.Cond == call && ledgerGuardBodySafe(info, guard)
	}
	assignment, ok := parents[call].(*ast.AssignStmt)
	if !ok || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 || assignment.Rhs[0] != call {
		return false
	}
	id, ok := assignment.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	variable, ok := info.Defs[id].(*types.Var)
	if !ok {
		return false
	}
	used, safe := false, true
	ast.Inspect(node, func(n ast.Node) bool {
		use, ok := n.(*ast.Ident)
		if !ok || info.Uses[use] != variable {
			return safe
		}
		used = true
		guard, ok := parents[use].(*ast.IfStmt)
		if !ok || guard.Cond != use || !ledgerGuardBodySafe(info, guard) {
			safe = false
		}
		return safe
	})
	return used && safe
}

func ledgerGuardBodySafe(info *types.Info, guard *ast.IfStmt) bool {
	if guard.Init != nil || guard.Else != nil || len(guard.Body.List) == 0 {
		return false
	}
	for _, stmt := range guard.Body.List {
		expr, ok := stmt.(*ast.ExprStmt)
		if !ok {
			return false
		}
		guarded, ok := expr.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		selector, ok := guarded.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[selector.Sel].(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != entryLedgerImport ||
			!recorderOnlyExports[typedFunctionKey(fn)] {
			return false
		}
		for _, arg := range guarded.Args {
			switch arg.(type) {
			case *ast.Ident, *ast.BasicLit:
			default:
				return false
			}
		}
	}
	return true
}

func nilLiteral(info *types.Info, expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	_, ok = info.Uses[id].(*types.Nil)
	return ok
}

func ledgerReceiverFromBegin(
	info *types.Info, node ast.Node, parents map[ast.Node]ast.Node, receiver ast.Expr,
) bool {
	id, ok := receiver.(*ast.Ident)
	if !ok {
		return false
	}
	object := info.Uses[id]
	for candidate := range parents {
		definition, ok := candidate.(*ast.Ident)
		if !ok || info.Defs[definition] != object {
			continue
		}
		assignment, ok := parents[definition].(*ast.AssignStmt)
		if !ok || len(assignment.Rhs) != 1 {
			return false
		}
		call, ok := assignment.Rhs[0].(*ast.CallExpr)
		if !ok {
			return false
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[selector.Sel].(*types.Func)
		return ok && fn.Pkg() != nil && fn.Pkg().Path() == entryLedgerImport &&
			(fn.Name() == "BeginBuild" || fn.Name() == "BeginNamedBuild") &&
			ledgerHandleSafe(info, node, parents, selector.Sel)
	}
	return false
}

// A returned build handle may only reach recorder methods. Its nil test may
// guard a single deferred Finish; it cannot control ordinary compiler work.
func ledgerHandleSafe(
	info *types.Info, node ast.Node, parents map[ast.Node]ast.Node, id *ast.Ident,
) bool {
	selector, ok := parents[id].(*ast.SelectorExpr)
	if !ok {
		return false
	}
	call, ok := parents[selector].(*ast.CallExpr)
	if !ok || call.Fun != selector {
		return false
	}
	assign, ok := parents[call].(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || assign.Rhs[0] != call {
		return false
	}
	name, ok := assign.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	variable, ok := info.Defs[name].(*types.Var)
	if !ok {
		return false
	}
	used, safe := false, true
	ast.Inspect(node, func(n ast.Node) bool {
		use, ok := n.(*ast.Ident)
		if !ok || info.Uses[use] != variable {
			return safe
		}
		used = true
		switch parent := parents[use].(type) {
		case *ast.SelectorExpr:
			fn, ok := info.Uses[parent.Sel].(*types.Func)
			call, called := parents[parent].(*ast.CallExpr)
			if parent.X != use || !ok || fn.Pkg() == nil || fn.Pkg().Path() != entryLedgerImport ||
				!recorderOnlyExports[typedFunctionKey(fn)] || !called || call.Fun != parent ||
				!ledgerRecorderCallSafe(info, call, typedFunctionKey(fn)) {
				safe = false
			}
		case *ast.BinaryExpr:
			if !ledgerNilGuard(parent, parents, variable, info) {
				safe = false
			}
		default:
			safe = false
		}
		return safe
	})
	return used && safe
}

func ledgerNilGuard(
	binary *ast.BinaryExpr, parents map[ast.Node]ast.Node, variable *types.Var, info *types.Info,
) bool {
	if binary.Op != token.NEQ {
		return false
	}
	id, left := binary.X.(*ast.Ident)
	nilID, right := binary.Y.(*ast.Ident)
	if !left || !right || info.Uses[id] != variable || !nilLiteral(info, nilID) {
		return false
	}
	guard, ok := parents[binary].(*ast.IfStmt)
	if !ok || guard.Cond != binary || guard.Init != nil || guard.Else != nil {
		return false
	}
	if ledgerGuardBodySafe(info, guard) {
		return true
	}
	if len(guard.Body.List) != 1 {
		return false
	}
	deferred, ok := guard.Body.List[0].(*ast.DeferStmt)
	if !ok || len(deferred.Call.Args) != 0 {
		return false
	}
	literal, ok := deferred.Call.Fun.(*ast.FuncLit)
	if !ok || len(literal.Type.Params.List) != 0 || len(literal.Body.List) != 1 {
		return false
	}
	stmt, ok := literal.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := stmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	for _, arg := range call.Args {
		if _, ok := arg.(*ast.Ident); !ok {
			return false
		}
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	receiver, ok := method.X.(*ast.Ident)
	return ok && info.Uses[receiver] == variable && method.Sel.Name == "Finish"
}

func entryLedgerSnapshotValid(ledger, capture *typedPackage) bool {
	if ledger == nil || capture == nil || !entryLedgerExportsMatch(ledger.decls) {
		return false
	}
	const ledgerDigest = "7f1fc71c03ab658afe50693ad8a8c3097a2ea9a5a93ee5c61a0c5496ab08b1dc"
	if packageSourceDigest(ledger) != ledgerDigest {
		return false
	}
	// The default build still rejects every header except controlHeader.
	// The alternate tetra_compiler_gate header is outside this review.
	switch packageSourceDigest(capture) {
	case "ebc91ce98584821d092a509bd42a43252931bc5864f5d1dbe3c7aed68ac7e20c",
		"88be7e43f246c3680395c02141661caea69749c1e67a469fb31770e05012deb3":
		return true
	}
	return false
}

func entryLedgerExportsMatch(decls []*ast.FuncDecl) bool {
	seen := map[string]bool{}
	for _, fn := range decls {
		if !ast.IsExported(fn.Name.Name) {
			continue
		}
		key := fn.Name.Name
		if fn.Recv != nil {
			if len(fn.Recv.List) != 1 {
				return false
			}
			key = receiverName(fn.Recv.List[0].Type) + "." + key
		}
		if !entryLedgerExports[key] || seen[key] {
			return false
		}
		seen[key] = true
	}
	return len(seen) == len(entryLedgerExports)
}

func packageSourceDigest(pkg *typedPackage) string {
	names := append([]string(nil), pkg.meta.GoFiles...)
	sort.Strings(names)
	hash := sha256.New()
	for _, name := range names {
		raw, ok := pkg.sources[filepath.Join(pkg.meta.Dir, name)]
		if !ok {
			return ""
		}
		_, _ = io.WriteString(hash, name+"\x00")
		_, _ = hash.Write(raw)
		_, _ = hash.Write([]byte{0})
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}
