package proof

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/maps"
)

// TestClassification is a conservative source scan of one named test.
type TestClassification struct {
	Class           string
	ProcessBehavior bool
	Complete        bool
	Reason          string
}

func processField(name string) bool {
	switch name {
	case "CacheFilesystem", "CacheHits", "CompiledModules", "CompilerPhaseProfilePath",
		"EmitCompilerPhaseReport", "PhaseDurationsMS":
		return true
	}
	return false
}

func observerClass(dir, name string) string {
	if dir == "compiler/internal/testkit" {
		switch name {
		case "RequireNativeLightSoakV19":
			return "soak"
		case "RequireNativeExactRSSV10c", "requireNativeExactRSSV10c",
			"RequireGlobalOwnedNativePeakRSSV8", "globalNativePeakRSSV8",
			"NativeRSSCheckpointV10c", "requireNativeRSSMappingPeakV12":
			return "rss"
		}
	}
	if dir == "compiler/tests/memory" {
		switch name {
		case "runTieredSoakRSSV19", "runSoakRSSV13", "nativeSoakV13":
			return "soak"
		case "runIsolatedNativeRSSV1", "runThrowingAggregateRSSV1", "runDeferredReleaseRSSV1",
			"rssLegacyLoopFreshPeakV13", "globalRootsFreshRSSV7", "islandNativeFreshRSSV10",
			"borrowedIslandMakeFreshRSSV2":
			return "rss"
		}
	}
	return ""
}

func helperImport(importPath string) bool {
	return strings.HasPrefix(importPath, "tetra_language/") &&
		(strings.Contains("/"+importPath+"/", "/tests/") ||
			strings.Contains("/"+importPath+"/", "/testkit/"))
}

// TypedProcessClassifier uses export files from go list for one package's test
// closure. Its metadata and sources must come from the same leased image.
type TypedProcessClassifier struct {
	root           string
	packages       map[string]listedPackage
	exports        map[string]string
	checked        map[string]*typedPackage
	failed         map[string]error
	methods        map[string][]methodSource
	methodErr      error
	dispatch       map[dispatchKey]dispatchResult
	commandReturns map[*ast.FuncDecl]uint8
	processParams  map[processParameter]uint8
	ledgerChecked  bool
	ledgerValid    bool
	embedding      []listedPackage
	reflection     map[string]reflectionSummary
	nativeReviews  map[*typedPackage]*reviewedNativeSource
	externalNames  map[string]bool
	externalErr    error
	externalErrors uint8
	selfBranches   map[selfBranch]bool
}

type listedPackage struct {
	Dir, ImportPath, Name, ForTest, Export string
	Standard                               bool
	GoFiles, CgoFiles, Imports             []string
	ImportMap                              map[string]string
}

type typedPackage struct {
	meta      listedPackage
	info      *types.Info
	fset      *token.FileSet
	files     []*ast.File
	sources   map[string][]byte
	structs   []*ast.StructType
	functions map[string]*ast.FuncDecl
	globals   map[string][]ast.Expr
	decls     []*ast.FuncDecl
}

// NewTypedProcessClassifier consumes the concatenated JSON objects emitted by
// go list -deps -test -export -json for exactly one named test package.
func NewTypedProcessClassifier(root string, raw []byte) (*TypedProcessClassifier, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("image root is not absolute")
	}
	scan := &TypedProcessClassifier{root: root, packages: map[string]listedPackage{},
		exports: map[string]string{}, checked: map[string]*typedPackage{}, failed: map[string]error{},
		dispatch: map[dispatchKey]dispatchResult{}, commandReturns: map[*ast.FuncDecl]uint8{},
		processParams: map[processParameter]uint8{}, reflection: map[string]reflectionSummary{},
		selfBranches: map[selfBranch]bool{}}
	for len(raw) > 0 {
		raw = bytes.TrimLeft(raw, " \t\r\n")
		if len(raw) == 0 {
			break
		}
		if bytes.HasPrefix(raw, []byte("null")) {
			return nil, errors.New("package listing has a missing identity")
		}
		end := packageJSONEnd(raw)
		if end == 0 {
			return nil, errors.New("invalid package listing: incomplete object")
		}
		var pkg listedPackage
		if err := strictjson.DecodeExtensible(raw[:end], &pkg,
			strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("invalid package listing: %w", err)
		}
		raw = raw[end:]
		if pkg.ImportPath == "" || pkg.Dir == "" {
			return nil, errors.New("package listing has a missing identity")
		}
		scan.packages[pkg.ImportPath] = pkg
		if pkg.Export != "" {
			scan.exports[pkg.ImportPath] = pkg.Export
			if pkg.ForTest == "" {
				scan.exports[plainImport(pkg.ImportPath)] = pkg.Export
			}
		}
	}
	if len(scan.packages) == 0 {
		return nil, errors.New("package listing is empty")
	}
	return scan, nil
}

// packageJSONEnd frames the top-level objects in go list's JSON stream.
// The shared decoder validates each complete frame, including its nested values.
func packageJSONEnd(raw []byte) int {
	if len(raw) == 0 || raw[0] != '{' {
		return 0
	}
	depth := 0
	inString, escaped := false, false
	for i, ch := range raw {
		if inString {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

func plainImport(name string) string {
	name, _, _ = strings.Cut(name, " [")
	return name
}

func (s *TypedProcessClassifier) check(meta listedPackage) (*typedPackage, error) {
	if pkg := s.checked[meta.ImportPath]; pkg != nil {
		return pkg, nil
	}
	if err := s.failed[meta.ImportPath]; err != nil {
		return nil, err
	}
	if len(meta.GoFiles) == 0 || !filepath.IsAbs(meta.Dir) {
		return nil, errors.New("package source files are unavailable")
	}
	rel, err := filepath.Rel(s.root, meta.Dir)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, errors.New("test or helper package is outside the image")
	}
	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(meta.GoFiles))
	sources := map[string][]byte{}
	for _, name := range meta.GoFiles {
		if !filepath.IsLocal(name) {
			return nil, errors.New("package source path is not local")
		}
		path := filepath.Join(meta.Dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(fset, path, raw, 0)
		if err != nil {
			s.failed[meta.ImportPath] = err
			return nil, err
		}
		files = append(files, file)
		sources[path] = raw
	}
	lookup := func(name string) (io.ReadCloser, error) {
		if replacement := meta.ImportMap[name]; replacement != "" {
			name = replacement
		}
		export := s.exports[name]
		if export == "" {
			return nil, fmt.Errorf("export for %s is unavailable", name)
		}
		return os.Open(export)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	config := types.Config{Importer: importer.ForCompiler(fset, "gc", lookup)}
	if _, err := config.Check(plainImport(meta.ImportPath), fset, files, info); err != nil {
		s.failed[meta.ImportPath] = err
		return nil, err
	}
	pkg := &typedPackage{meta: meta, info: info, fset: fset, files: files, sources: sources,
		functions: map[string]*ast.FuncDecl{},
		globals:   map[string][]ast.Expr{}}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if structure, ok := node.(*ast.StructType); ok && hasEmbeddedField(structure) {
				pkg.structs = append(pkg.structs, structure)
			}
			return true
		})
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				pkg.decls = append(pkg.decls, fn)
				if object, ok := info.Defs[fn.Name].(*types.Func); ok {
					pkg.functions[typedFunctionKey(object)] = fn
				}
			}
			if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.VAR {
				for _, spec := range group.Specs {
					value := spec.(*ast.ValueSpec)
					for i, name := range value.Names {
						if len(value.Values) == len(value.Names) {
							pkg.globals[name.Name] = []ast.Expr{value.Values[i]}
						} else {
							pkg.globals[name.Name] = value.Values
						}
					}
				}
			}
		}
	}
	s.checked[meta.ImportPath] = pkg
	return pkg, nil
}

func typedFunctionKey(fn *types.Func) string {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return fn.Name()
	}
	recv := types.Unalias(sig.Recv().Type())
	if pointer, ok := recv.(*types.Pointer); ok {
		recv = types.Unalias(pointer.Elem())
	}
	if named, ok := recv.(*types.Named); ok {
		return named.Obj().Name() + "." + fn.Name()
	}
	return "?." + fn.Name()
}

// Classify follows project function values and every project interface method
// that may implement a reached dispatch. Missing dispatch remains unknown.
func (s *TypedProcessClassifier) Classify(testID string) TestClassification {
	unknown := func(reason string) TestClassification { return TestClassification{Reason: reason} }
	if !maps.CanonicalTestID(testID) {
		return unknown("invalid test identifier")
	}
	i := strings.LastIndex(testID, "/")
	dir, name := strings.TrimPrefix(testID[:i], "./"), testID[i+1:]
	imageDir := filepath.Join(s.root, dir)
	var entryPkg *typedPackage
	var entry *ast.FuncDecl
	for _, meta := range s.packages {
		if meta.Dir != imageDir || meta.ForTest == "" {
			continue
		}
		pkg, err := s.check(meta)
		if err != nil {
			return unknown("package type check: " + err.Error())
		}
		if fn := pkg.functions[name]; fn != nil {
			if entry != nil {
				return unknown("test name is ambiguous")
			}
			entryPkg, entry = pkg, fn
		}
	}
	if entry == nil {
		return unknown("test function is missing")
	}
	result := TestClassification{Class: "ordinary", Complete: true}
	if alwaysRun(testID, nil) {
		result.Class = "always"
	} else if isRSSOrSoak(testID) {
		result.Class = "rss"
		if strings.Contains(strings.ToLower(name), "soak") {
			result.Class = "soak"
		}
	}
	type target struct {
		pkg              *typedPackage
		node             ast.Node
		deepScan         bool
		recorderCallback bool
		walker           string
	}
	queue := []target{{entryPkg, entry, false, false, ""}}
	visited := map[target]bool{}
	for len(queue) != 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		body, name := current.node, "package initializer"
		if fn, ok := current.node.(*ast.FuncDecl); ok {
			if fn.Body == nil {
				return unknown("reached function has no body")
			}
			body, name = fn.Body, fn.Name.Name
			if class := observerClass(filepath.ToSlash(strings.TrimPrefix(current.pkg.meta.Dir,
				s.root+string(filepath.Separator))), name); class != "" {
				if result.Class == "ordinary" || class == "soak" && result.Class == "rss" {
					result.Class = class
				}
			}
		}
		var scanErr error
		var nativeReview *reviewedNativeSource
		if fn, ok := current.node.(*ast.FuncDecl); ok && nativeReviewFunction(current.pkg, fn) {
			nativeReview = s.reviewedNativeSource(current.pkg)
		}
		reflectCalls := map[*ast.Ident]bool{}
		inertFunctionValues := map[*ast.CallExpr]bool{}
		parents := nodeParents(current.node)
		reviewedLedger := reviewedLedgerRegion(current.pkg, current.node)
		environment := newEnvironmentFlow(current.pkg.info, body, parents)
		environment.scanner, environment.pkg = s, current.pkg
		ast.Inspect(body, func(node ast.Node) bool {
			if node == nil || scanErr != nil {
				return scanErr == nil
			}
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if selection := current.pkg.info.Selections[selector]; selection != nil {
					if selection.Kind() == types.FieldVal && processField(selector.Sel.Name) {
						if current.recorderCallback {
							scanErr = fmt.Errorf("recorder callback %s reads process field %s",
								name, selector.Sel.Name)
							return false
						}
						result.ProcessBehavior = true
					}
					if selection.Kind() != types.FieldVal {
						_, dynamic := types.Unalias(selection.Recv()).Underlying().(*types.Interface)
						if dynamic && !sealedTestingInterface(selection.Recv()) {
							methods, err := s.interfaceMethods(selection.Recv(), selector.Sel.Name)
							if err != nil {
								scanErr = fmt.Errorf("%w in %s", err, name)
								return false
							}
							for _, method := range methods {
								queue = append(queue, target{method.pkg, method.fn, true,
									current.recorderCallback, ""})
							}
						}
					}
				}
			}
			if call, ok := node.(*ast.CallExpr); ok {
				for _, arg := range call.Args {
					if isFlagSet(current.pkg.info.TypeOf(arg)) &&
						!independentFlagArgument(arg, parents, current.pkg.info) {
						scanErr = fmt.Errorf("flag set passed in %s has unknown provenance", name)
						return false
					}
				}
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
					if fn, ok := current.pkg.info.Uses[selector.Sel].(*types.Func); ok &&
						fn.Pkg() != nil && fn.Pkg().Path() == "reflect" {
						reflectCalls[selector.Sel] = true
						bound := nativeReview != nil && nativeReview.boundReflection(call)
						if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil && !bound {
							inner := reflectedFunctionPointer(current.pkg.info, call, selector, fn)
							if inner != nil {
								inertFunctionValues[inner] = true
							} else if current.walker == "" &&
								(!s.safeReflectionReceiver(current.pkg.info, selector.X, parents,
									map[types.Object]bool{}) || !reflectionReadMethod(fn.Name())) {
								scanErr = fmt.Errorf("reflection receiver %s in %s has unknown provenance", fn.Name(), name)
								return false
							}
						}
						for _, arg := range call.Args {
							if inertFunctionValues[call] || current.walker != "" || bound {
								continue
							}
							reads, known := s.reflectionType(current.pkg.info.TypeOf(arg))
							if !known && fn.Name() == "DeepEqual" &&
								decodedJSONLocal(current.pkg.info, current.node, parents, arg) {
								known = true
							}
							if !known {
								scanErr = fmt.Errorf("reflection argument to %s in %s has unknown type", fn.Name(), name)
								return false
							}
							result.ProcessBehavior = result.ProcessBehavior || reads
						}
					}
				}
				if !current.pkg.info.Types[call.Fun].IsType() &&
					!staticCall(current.pkg.info, call.Fun) &&
					!functionValue(current.pkg.info.TypeOf(call.Fun)) {
					scanErr = fmt.Errorf("dynamic call in %s (%s)", name,
						callDescription(current.pkg.info, call.Fun))
					return false
				}
			}
			ident, ok := node.(*ast.Ident)
			if !ok {
				return true
			}
			if object := current.pkg.info.Uses[ident]; object != nil && object.Pkg() != nil {
				if object.Pkg().Path() == "flag" && !safeLocalFlag(object, ident, parents, current.pkg.info) ||
					object.Pkg().Path() == "os" &&
						(object.Name() == "Args" && !environment.programPath(ident) &&
							!(current.node == entry && s.selfProcessArgument(entryPkg, entry, ident, parents)) ||
							object.Name() == "Environ" && !environment.safe(ident) &&
								!launcherEnvironmentExempt(current.pkg, current.node)) {
					if object.Pkg().Path() == "os" && object.Name() == "Args" &&
						environment.programPathIndex(ident) != nil {
						scanErr = fmt.Errorf("run-specific program path use is not proven safe in %s", name)
					} else {
						scanErr = fmt.Errorf("test can observe recorder-only %s in %s", object.Name(), name)
					}
					return false
				}
			}
			if variable, ok := current.pkg.info.Uses[ident].(*types.Var); ok {
				if variable.Pkg() != nil && variable.Parent() == variable.Pkg().Scope() &&
					strings.HasPrefix(variable.Pkg().Path(), "tetra_language/") {
					pkg, err := s.sourcePackage(current.pkg, variable.Pkg().Path())
					if err != nil {
						scanErr = err
						return false
					}
					for _, init := range pkg.globals[variable.Name()] {
						queue = append(queue, target{pkg, init, true, current.recorderCallback, ""})
					}
				}
			}
			fn, ok := current.pkg.info.Uses[ident].(*types.Func)
			if !ok || fn.Pkg() == nil {
				return true
			}
			if selector, ok := parents[ident].(*ast.SelectorExpr); ok {
				if selection := current.pkg.info.Selections[selector]; selection != nil {
					if _, dynamic := types.Unalias(selection.Recv()).Underlying().(*types.Interface); dynamic {
						return true
					}
				}
			}
			name := plainImport(fn.Pkg().Path())
			if name == entryLedgerImport && fn.Exported() &&
				!strings.HasPrefix(plainImport(entryPkg.meta.ImportPath), entryLedgerImport) &&
				plainImport(current.pkg.meta.ImportPath) != entryLedgerImport {
				if !directFunctionCall(ident, parents) ||
					!s.allowLedgerBoundary(current.pkg, current.node, parents, ident, fn) {
					scanErr = fmt.Errorf("entry ledger export %s is not proven recorder-only",
						typedFunctionKey(fn))
					return false
				}
				if typedFunctionKey(fn) == "Unrecordable" {
					return true
				}
				selector := parents[ident].(*ast.SelectorExpr)
				call := parents[selector].(*ast.CallExpr)
				methods, err := s.ledgerCallbacks(current.pkg, call, typedFunctionKey(fn))
				if err != nil {
					scanErr = err
					return false
				}
				for _, method := range methods {
					queue = append(queue, target{method.pkg, method.fn, true, true, ""})
				}
				return true
			}
			if name == "reflect" && !reflectCalls[ident] {
				scanErr = errors.New("reflection function is used as a value")
				return false
			}
			if strings.HasPrefix(name, "tetra_language/") && !directFunctionCall(ident, parents) {
				if signature, ok := fn.Type().(*types.Signature); ok {
					for i := 0; i < signature.Params().Len(); i++ {
						if isFlagSet(signature.Params().At(i).Type()) {
							scanErr = fmt.Errorf("flag set callback %s has unknown callers", fn.Name())
							return false
						}
					}
				}
			}
			functionValue := !directFunctionCall(ident, parents)
			guardedCall := withinReviewedLedgerRegion(reviewedLedger, ident) || current.walker != ""
			if name != plainImport(current.pkg.meta.ImportPath) && !helperImport(name) &&
				(!strings.HasPrefix(name, "tetra_language/") ||
					!current.deepScan && !functionValue && !guardedCall) {
				return true
			}
			pkg, err := s.sourcePackage(current.pkg, name)
			if err != nil {
				scanErr = err
				return false
			}
			callee := pkg.functions[typedFunctionKey(fn)]
			if callee == nil {
				scanErr = fmt.Errorf("reached function %s is unavailable", fn.Name())
				return false
			}
			walker := s.reviewedReflectionCall(current.pkg, current.node, parents, ident,
				pkg, callee, current.walker)
			if nativeReview != nil && nativeReview.cloneCall(current.node, ident, parents,
				pkg, callee, current.walker) {
				walker = nativeReflectionGroup
			}
			queue = append(queue, target{pkg, callee, current.deepScan || functionValue || guardedCall,
				current.recorderCallback, walker})
			return true
		})
		if scanErr != nil {
			result.Class, result.Complete, result.Reason = "", false, scanErr.Error()
			return result
		}
	}
	return result
}

func reflectedFunctionPointer(
	info *types.Info, call *ast.CallExpr, selector *ast.SelectorExpr, fn *types.Func,
) *ast.CallExpr {
	if fn.Name() != "Pointer" || len(call.Args) != 0 {
		return nil
	}
	inner, ok := selector.X.(*ast.CallExpr)
	if !ok || len(inner.Args) != 1 || !functionValue(info.TypeOf(inner.Args[0])) {
		return nil
	}
	valueOf, ok := inner.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	object, ok := info.Uses[valueOf.Sel].(*types.Func)
	if !ok || object.Pkg() == nil || object.Pkg().Path() != "reflect" || object.Name() != "ValueOf" {
		return nil
	}
	return inner
}

// The generated launcher copies the environment into execve's envp. Its exact
// source is pinned because the byte-level data flow is not otherwise proven.
func launcherEnvironmentExempt(pkg *typedPackage, node ast.Node) bool {
	fn, ok := node.(*ast.FuncDecl)
	if !ok || fn.Recv != nil || fn.Name.Name != "nativeRSSFilterLauncherWithProgramV7" ||
		plainImport(pkg.meta.ImportPath) != "tetra_language/compiler/internal/testkit" ||
		pkg.fset == nil {
		return false
	}
	file := pkg.fset.File(fn.Pos())
	if file == nil || pkg.fset.File(fn.End()) != file {
		return false
	}
	raw := pkg.sources[file.Name()]
	start, end := file.Offset(fn.Pos()), file.Offset(fn.End())
	if start < 0 || end < start || end > len(raw) {
		return false
	}
	want := [32]byte{0x4f, 0xea, 0x37, 0x03, 0xe2, 0xae, 0xcf, 0x30,
		0x15, 0xc7, 0xa5, 0x71, 0xbd, 0x34, 0x37, 0xec, 0xd9, 0xb1, 0xec, 0x8e,
		0x8a, 0x14, 0xa9, 0xbe, 0xac, 0x0b, 0x44, 0x14, 0xce, 0x8c, 0x57, 0xf1}
	return sha256.Sum256(raw[start:end]) == want
}

// A new, independent flag set does not read the process arguments. Any actual
// process-argument use in its Parse argument is still checked separately.
func safeLocalFlag(object types.Object, id *ast.Ident, parents map[ast.Node]ast.Node,
	info *types.Info) bool {
	switch object.Name() {
	case "ContinueOnError", "ErrHelp":
		return true
	case "NewFlagSet":
		return directFunctionCall(id, parents)
	case "Flag", "FlagSet":
		_, ok := object.(*types.TypeName)
		return ok
	}
	if field, ok := object.(*types.Var); ok && field.IsField() {
		selector, ok := parents[id].(*ast.SelectorExpr)
		if !ok {
			return false
		}
		value, ok := selector.X.(*ast.Ident)
		if !ok {
			return false
		}
		for node := ast.Node(selector); node != nil; node = parents[node] {
			literal, ok := node.(*ast.FuncLit)
			if !ok {
				continue
			}
			call, ok := parents[literal].(*ast.CallExpr)
			if !ok {
				return false
			}
			visit, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || visit.Sel.Name != "Visit" && visit.Sel.Name != "VisitAll" {
				return false
			}
			for _, parameter := range literal.Type.Params.List {
				for _, name := range parameter.Names {
					if info.Defs[name] == info.Uses[value] {
						return safeLocalFlag(info.Uses[visit.Sel], visit.Sel, parents, info)
					}
				}
			}
			return false
		}
		return false
	}
	fn, ok := object.(*types.Func)
	if !ok {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	selector, ok := parents[id].(*ast.SelectorExpr)
	if !ok {
		return false
	}
	receiver, ok := selector.X.(*ast.Ident)
	if !ok {
		return false
	}
	variable, ok := info.Uses[receiver].(*types.Var)
	if !ok {
		return false
	}
	return independentFlagVariable(variable, parents, info)
}

func isFlagSet(t types.Type) bool {
	if t == nil {
		return false
	}
	pointer, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(pointer.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "flag" &&
		named.Obj().Name() == "FlagSet"
}

func independentFlagArgument(arg ast.Expr, parents map[ast.Node]ast.Node, info *types.Info) bool {
	switch arg := arg.(type) {
	case *ast.ParenExpr:
		return independentFlagArgument(arg.X, parents, info)
	case *ast.Ident:
		variable, ok := info.Uses[arg].(*types.Var)
		return ok && independentFlagVariable(variable, parents, info)
	case *ast.CallExpr:
		constructor, ok := arg.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[constructor.Sel].(*types.Func)
		return ok && fn.Pkg() != nil && fn.Pkg().Path() == "flag" && fn.Name() == "NewFlagSet"
	}
	return false
}

func independentFlagVariable(
	variable *types.Var, parents map[ast.Node]ast.Node, info *types.Info,
) bool {
	var definition *ast.Ident
	for node := range parents {
		if candidate, ok := node.(*ast.Ident); ok && info.Defs[candidate] == variable {
			definition = candidate
			break
		}
	}
	if definition == nil {
		return false
	}
	switch parent := parents[definition].(type) {
	case *ast.Field:
		// The reached caller is scanned too, including the argument it passes.
	case *ast.AssignStmt:
		if len(parent.Lhs) != 1 || len(parent.Rhs) != 1 {
			return false
		}
		call, ok := parent.Rhs[0].(*ast.CallExpr)
		if !ok {
			return false
		}
		constructor, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		newFlagSet, ok := info.Uses[constructor.Sel].(*types.Func)
		if !ok || newFlagSet.Pkg() == nil || newFlagSet.Pkg().Path() != "flag" ||
			newFlagSet.Name() != "NewFlagSet" {
			return false
		}
	default:
		return false
	}
	for use, used := range info.Uses {
		if used != variable || parents[use] == nil {
			continue
		}
		switch parent := parents[use].(type) {
		case *ast.SelectorExpr:
			if parent.X != use {
				return false
			}
		case *ast.CallExpr:
			callee, ok := parent.Fun.(*ast.Ident)
			if !ok {
				return false
			}
			fn, ok := info.Uses[callee].(*types.Func)
			if !ok || fn.Pkg() == nil || variable.Pkg() == nil ||
				fn.Pkg().Path() != variable.Pkg().Path() {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func directFunctionCall(id *ast.Ident, parents map[ast.Node]ast.Node) bool {
	var node ast.Node = id
	if selector, ok := parents[node].(*ast.SelectorExpr); ok && selector.Sel == id {
		node = selector
	}
	for {
		switch parent := parents[node].(type) {
		case *ast.ParenExpr:
			node = parent
		case *ast.IndexExpr:
			if parent.X != node {
				return false
			}
			node = parent
		case *ast.IndexListExpr:
			if parent.X != node {
				return false
			}
			node = parent
		case *ast.CallExpr:
			return parent.Fun == node
		default:
			return false
		}
	}
}

func functionValue(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := types.Unalias(t).Underlying().(*types.Signature)
	return ok
}

func (s *TypedProcessClassifier) sourcePackage(
	current *typedPackage, name string,
) (*typedPackage, error) {
	if name == plainImport(current.meta.ImportPath) {
		return current, nil
	}
	meta, found := s.packages[name]
	if !found {
		return nil, fmt.Errorf("project package %s is unavailable", name)
	}
	pkg, err := s.check(meta)
	if err != nil {
		return nil, fmt.Errorf("project package %s: %w", name, err)
	}
	return pkg, nil
}

// reflectionType checks whether reflection can see a build result or options.
// An interface, function, or reflect.Value has no statically known contents.
func reflectionType(t types.Type, seen map[types.Type]bool) (bool, bool) {
	return walkReflectionType(t, seen, nil)
}

func walkReflectionType(t types.Type, seen map[types.Type]bool,
	resolve func(types.Type, map[types.Type]bool) (bool, bool),
) (bool, bool) {
	if t == nil {
		return false, false
	}
	t = types.Unalias(t)
	if seen[t] {
		return false, true
	}
	seen[t] = true
	if named, ok := t.(*types.Named); ok {
		if named.Obj().Pkg() != nil {
			pkg, name := named.Obj().Pkg().Path(), named.Obj().Name()
			if pkg == "tetra_language/compiler/internal/buildapi" &&
				(name == "BuildStats" || name == "BuildOptions") {
				return true, true
			}
			if pkg == "reflect" && name == "Value" {
				return false, false
			}
		}
		if _, ok := named.Underlying().(*types.Interface); ok && resolve != nil {
			return resolve(named, seen)
		}
		return walkReflectionType(named.Underlying(), seen, resolve)
	}
	switch value := t.(type) {
	case *types.Basic:
		return false, true
	case *types.Pointer:
		return walkReflectionType(value.Elem(), seen, resolve)
	case *types.Slice:
		return walkReflectionType(value.Elem(), seen, resolve)
	case *types.Array:
		return walkReflectionType(value.Elem(), seen, resolve)
	case *types.Chan:
		return walkReflectionType(value.Elem(), seen, resolve)
	case *types.Map:
		keyReads, keyKnown := walkReflectionType(value.Key(), seen, resolve)
		valueReads, valueKnown := walkReflectionType(value.Elem(), seen, resolve)
		return keyReads || valueReads, keyKnown && valueKnown
	case *types.Struct:
		reads, known := false, true
		for i := 0; i < value.NumFields(); i++ {
			field := value.Field(i)
			fieldReads, fieldKnown := walkReflectionType(field.Type(), seen, resolve)
			fieldReads = fieldReads || processField(field.Name())
			reads, known = reads || fieldReads, known && fieldKnown
		}
		return reads, known
	case *types.Interface:
		if resolve != nil {
			return resolve(value, seen)
		}
	}
	return false, false
}

func callDescription(info *types.Info, expr ast.Expr) string {
	switch call := expr.(type) {
	case *ast.Ident:
		return fmt.Sprintf("%s: %T", call.Name, info.Uses[call])
	case *ast.SelectorExpr:
		return fmt.Sprintf("%s: %T", call.Sel.Name, info.Uses[call.Sel])
	default:
		return fmt.Sprintf("%T", expr)
	}
}

func staticCall(info *types.Info, expr ast.Expr) bool {
	switch call := expr.(type) {
	case *ast.Ident:
		switch info.Uses[call].(type) {
		case *types.Func, *types.Builtin:
			return true
		}
	case *ast.SelectorExpr:
		if selection := info.Selections[call]; selection != nil {
			_, dynamic := types.Unalias(selection.Recv()).Underlying().(*types.Interface)
			if dynamic && !sealedTestingInterface(selection.Recv()) {
				return false
			}
		}
		switch info.Uses[call.Sel].(type) {
		case *types.Func, *types.Builtin:
			return true
		}
		return false
	case *ast.FuncLit:
		return true
	case *ast.IndexExpr:
		return staticCall(info, call.X)
	case *ast.IndexListExpr:
		return staticCall(info, call.X)
	case *ast.ParenExpr:
		return staticCall(info, call.X)
	}
	return false
}

// testing.TB has an unexported method, so code outside testing cannot implement it.
func sealedTestingInterface(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "testing" &&
		named.Obj().Name() == "TB"
}
