// Package symbolgraph exports the compiler's canonical Tetra AST as a stable,
// tool-neutral graph. It deliberately depends on compiler.ParseFile instead of
// maintaining a second parser for graph tooling.
package symbolgraph

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"tetra_language/compiler"
)

const SchemaV1 = "tetra.symbol-graph.v1"

type Options struct {
	Root  string
	Paths []string
}

type Graph struct {
	Schema      string       `json:"schema"`
	Root        string       `json:"root"`
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

type Node struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Name          string   `json:"name"`
	QualifiedName string   `json:"qualified_name,omitempty"`
	Module        string   `json:"module,omitempty"`
	SourceFile    string   `json:"source_file,omitempty"`
	Line          int      `json:"line,omitempty"`
	Column        int      `json:"column,omitempty"`
	Public        bool     `json:"public,omitempty"`
	Async         bool     `json:"async,omitempty"`
	Effects       []string `json:"effects,omitempty"`
}

type Edge struct {
	Source     string  `json:"source"`
	Target     string  `json:"target"`
	Relation   string  `json:"relation"`
	SourceFile string  `json:"source_file,omitempty"`
	Line       int     `json:"line,omitempty"`
	Column     int     `json:"column,omitempty"`
	Extraction string  `json:"extraction"`
	Confidence float64 `json:"confidence"`
}

type Diagnostic struct {
	SourceFile string `json:"source_file"`
	Line       int    `json:"line,omitempty"`
	Column     int    `json:"column,omitempty"`
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

type sourceUnit struct {
	path       string
	module     string
	container  string
	imports    []importRef
	functions  []functionRef
	extensions []extensionRef
	impls      []implRef
}

type importRef struct {
	path   string
	line   int
	column int
}

type functionRef struct {
	nodeID string
	module string
	body   any
	path   string
}

type extensionRef struct {
	nodeID string
	target string
	path   string
	line   int
	column int
}

type implRef struct {
	nodeID   string
	protocol string
	path     string
	line     int
	column   int
}

type builder struct {
	root        string
	graph       Graph
	nodes       map[string]Node
	edges       map[string]Edge
	symbols     []Node
	modules     map[string]string
	units       []sourceUnit
	effectNodes map[string]string
	builtins    map[string]string
}

func Build(options Options) (Graph, error) {
	root := options.Root
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Graph{}, fmt.Errorf("resolve root: %w", err)
	}
	absRoot, err = filepath.EvalSymlinks(absRoot)
	if err != nil {
		return Graph{}, fmt.Errorf("resolve root symlinks: %w", err)
	}
	paths := options.Paths
	if len(paths) == 0 {
		paths = []string{absRoot}
	}
	files, err := discoverFiles(absRoot, paths)
	if err != nil {
		return Graph{}, err
	}
	b := &builder{
		root:  absRoot,
		graph: Graph{Schema: SchemaV1, Root: ".", Nodes: []Node{}, Edges: []Edge{}, Diagnostics: []Diagnostic{}},
		nodes: make(map[string]Node), edges: make(map[string]Edge),
		modules: make(map[string]string), effectNodes: make(map[string]string),
		builtins: make(map[string]string),
	}
	for _, path := range files {
		if err := b.addFile(path); err != nil {
			return Graph{}, err
		}
	}
	b.resolveRelations()
	b.finish()
	return b.graph, nil
}

func Marshal(graph Graph) ([]byte, error) {
	raw, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func discoverFiles(root string, inputs []string) ([]string, error) {
	seen := make(map[string]bool)
	var files []string
	for _, input := range inputs {
		path := input
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path = filepath.Clean(path)
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect symbols %s: %w", input, err)
		}
		if !info.IsDir() {
			if isTetraSource(path) && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
			continue
		}
		err = filepath.WalkDir(path, func(candidate string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() && candidate != path && ignoredDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			if entry.Type().IsRegular() && isTetraSource(candidate) && !seen[candidate] {
				seen[candidate] = true
				files = append(files, candidate)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", input, err)
		}
	}
	sort.Strings(files)
	return files, nil
}

func ignoredDirectory(name string) bool {
	switch name {
	case ".git", ".workflow", ".tetra_cache", "graphify-out", "reports", "dumps", "node_modules", "vendor":
		return true
	default:
		return false
	}
}

func isTetraSource(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".tetra" || ext == ".t4"
}

func (b *builder) addFile(path string) error {
	rel, err := filepath.Rel(b.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("source path %s is outside root %s", path, b.root)
	}
	rel = filepath.ToSlash(rel)
	fileID := "file::" + rel
	b.addNode(Node{ID: fileID, Kind: "file", Name: filepath.Base(rel), QualifiedName: rel, SourceFile: rel, Line: 1, Column: 1})
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	ast, err := compiler.ParseFile(raw, path)
	if err != nil {
		d := compiler.DiagnosticFromError(err)
		b.graph.Diagnostics = append(b.graph.Diagnostics, Diagnostic{
			SourceFile: rel, Line: d.Line, Column: d.Column,
			Severity: defaultString(d.Severity, "error"), Code: defaultString(d.Code, compiler.DiagnosticCodeParse), Message: d.Message,
		})
		return nil
	}

	unit := sourceUnit{path: rel, module: ast.Module, container: fileID}
	if ast.Module != "" {
		moduleID := "module::" + ast.Module
		b.addNode(Node{ID: moduleID, Kind: "module", Name: ast.Module, QualifiedName: ast.Module, Module: ast.Module, SourceFile: rel, Line: 1, Column: 1})
		b.modules[ast.Module] = moduleID
		b.addEdge(extractedEdge(fileID, moduleID, "contains", rel, 1, 1))
		unit.container = moduleID
	}
	for _, imp := range ast.Imports {
		unit.imports = append(unit.imports, importRef{path: imp.Path, line: imp.At.Line, column: imp.At.Col})
	}
	for _, decl := range ast.Capsules {
		b.addDeclNode(unit.container, rel, ast.Module, "capsule", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
	}
	for _, decl := range ast.Structs {
		b.addDeclNode(unit.container, rel, ast.Module, "struct", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
	}
	for _, decl := range ast.Enums {
		b.addDeclNode(unit.container, rel, ast.Module, "enum", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
	}
	for _, decl := range ast.Actors {
		actorID := b.addDeclNode(unit.container, rel, ast.Module, "actor", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
		for _, method := range decl.Methods {
			name := decl.Name + "." + method.Name
			id := b.addDeclNode(actorID, rel, ast.Module, "function", method.Name, name, method.Pos.Line, method.Pos.Col, method.Public, method.Async, method.Uses)
			unit.functions = append(unit.functions, functionRef{nodeID: id, module: ast.Module, body: method.Body, path: rel})
		}
	}
	for _, decl := range ast.Protocols {
		protocolID := b.addDeclNode(unit.container, rel, ast.Module, "protocol", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
		for _, requirement := range decl.Requirements {
			name := decl.Name + "." + requirement.Name
			b.addDeclNode(protocolID, rel, ast.Module, "function", requirement.Name, name, requirement.At.Line, requirement.At.Col, false, requirement.Async, requirement.Uses)
		}
	}
	for _, decl := range ast.Extensions {
		extName := "extension[" + decl.Target.Name + "]"
		extID := b.addDeclNode(unit.container, rel, ast.Module, "extension", decl.Target.Name, extName, decl.At.Line, decl.At.Col, decl.Public, false, nil)
		unit.extensions = append(unit.extensions, extensionRef{nodeID: extID, target: decl.Target.Name, path: rel, line: decl.At.Line, column: decl.At.Col})
		for _, method := range decl.Methods {
			name := decl.Target.Name + "." + method.Name
			id := b.addDeclNode(extID, rel, ast.Module, "function", method.Name, name, method.Pos.Line, method.Pos.Col, method.Public, method.Async, method.Uses)
			unit.functions = append(unit.functions, functionRef{nodeID: id, module: ast.Module, body: method.Body, path: rel})
		}
	}
	for _, decl := range ast.Impls {
		name := decl.Type.Name + ":" + decl.Protocol.Name
		id := b.addDeclNode(unit.container, rel, ast.Module, "implementation", name, name, decl.At.Line, decl.At.Col, false, false, nil)
		unit.impls = append(unit.impls, implRef{nodeID: id, protocol: decl.Protocol.Name, path: rel, line: decl.At.Line, column: decl.At.Col})
	}
	for _, decl := range ast.Globals {
		b.addDeclNode(unit.container, rel, ast.Module, "global", decl.Name, decl.Name, decl.At.Line, decl.At.Col, decl.Public, false, nil)
	}
	for _, decl := range ast.Funcs {
		id := b.addDeclNode(unit.container, rel, ast.Module, "function", decl.Name, decl.Name, decl.Pos.Line, decl.Pos.Col, decl.Public, decl.Async, decl.Uses)
		unit.functions = append(unit.functions, functionRef{nodeID: id, module: ast.Module, body: decl.Body, path: rel})
	}
	for _, decl := range ast.Tests {
		id := b.addDeclNode(unit.container, rel, ast.Module, "test", decl.Name, decl.Name, decl.At.Line, decl.At.Col, false, false, nil)
		unit.functions = append(unit.functions, functionRef{nodeID: id, module: ast.Module, body: decl.Body, path: rel})
	}
	b.units = append(b.units, unit)
	return nil
}

func (b *builder) addDeclNode(container, path, module, kind, name, localQualified string, line, column int, public, async bool, effects []string) string {
	qualified := qualify(module, localQualified)
	id := path + "::" + kind + "::" + qualified
	node := Node{ID: id, Kind: kind, Name: name, QualifiedName: qualified, Module: module, SourceFile: path, Line: line, Column: column, Public: public, Async: async, Effects: sortedUnique(effects)}
	b.addNode(node)
	b.symbols = append(b.symbols, node)
	b.addEdge(extractedEdge(container, id, "contains", path, line, column))
	for _, effect := range node.Effects {
		effectID := b.effectNode(effect)
		b.addEdge(extractedEdge(id, effectID, "uses_effect", path, line, column))
	}
	return id
}

func (b *builder) resolveRelations() {
	for _, unit := range b.units {
		for _, imp := range unit.imports {
			if target := b.modules[imp.path]; target != "" {
				b.addEdge(extractedEdge(unit.container, target, "imports", unit.path, imp.line, imp.column))
			}
		}
		for _, ext := range unit.extensions {
			if target := b.resolveSymbol(ext.target, unit.module, "struct", "actor", "enum"); target != "" {
				b.addEdge(extractedEdge(ext.nodeID, target, "extends", ext.path, ext.line, ext.column))
			}
		}
		for _, impl := range unit.impls {
			if target := b.resolveSymbol(impl.protocol, unit.module, "protocol"); target != "" {
				b.addEdge(extractedEdge(impl.nodeID, target, "implements", impl.path, impl.line, impl.column))
			}
		}
		for _, fn := range unit.functions {
			b.walkFunction(fn)
		}
	}
}

func (b *builder) walkFunction(fn functionRef) {
	walkValue(reflect.ValueOf(fn.body), false, func(kind, name string, at sourcePosition, extra reflect.Value, write bool) {
		switch kind {
		case "CallExpr":
			target := b.resolveSymbol(name, fn.module, "function")
			if target == "" && isBuiltin(name) {
				target = b.builtinNode(name)
			}
			if target != "" {
				b.addEdge(extractedEdge(fn.nodeID, target, "calls", fn.path, at.line, at.column))
			}
			if isSpawnBuiltin(name) {
				spawnTarget := stringFirstArg(extra)
				target = b.resolveSymbol(spawnTarget, fn.module, "function")
				if target == "" {
					target = b.builtinNode(name)
				}
				b.addEdge(extractedEdge(fn.nodeID, target, "spawns", fn.path, at.line, at.column))
			}
			if isSendBuiltin(name) {
				b.addEdge(extractedEdge(fn.nodeID, b.builtinNode(name), "sends", fn.path, at.line, at.column))
			}
		case "IdentExpr":
			if target := b.resolveSymbol(name, fn.module, "global"); target != "" {
				relation := "reads"
				if write {
					relation = "writes"
				}
				b.addEdge(extractedEdge(fn.nodeID, target, relation, fn.path, at.line, at.column))
			}
		}
	})
}

type sourcePosition struct{ line, column int }

func walkValue(value reflect.Value, write bool, visit func(string, string, sourcePosition, reflect.Value, bool)) {
	if !value.IsValid() {
		return
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			walkValue(value.Index(i), write, visit)
		}
	case reflect.Struct:
		typeName := value.Type().Name()
		if typeName == "Position" || typeName == "TypeRef" {
			return
		}
		if typeName == "AssignStmt" {
			walkNamedField(value, "Target", true, visit)
			walkNamedField(value, "Value", false, visit)
			walkNamedField(value, "CompoundValue", false, visit)
			return
		}
		if typeName == "CallExpr" || typeName == "IdentExpr" {
			name := stringField(value, "Name")
			visit(typeName, name, positionField(value), value, write)
		}
		for i := 0; i < value.NumField(); i++ {
			fieldInfo := value.Type().Field(i)
			if fieldInfo.PkgPath != "" || fieldInfo.Name == "At" || fieldInfo.Name == "Pos" || fieldInfo.Name == "Name" || fieldInfo.Name == "ResolvedType" || fieldInfo.Name == "TypeArgs" {
				continue
			}
			walkValue(value.Field(i), write, visit)
		}
	}
}

func walkNamedField(value reflect.Value, name string, write bool, visit func(string, string, sourcePosition, reflect.Value, bool)) {
	field := value.FieldByName(name)
	if field.IsValid() {
		walkValue(field, write, visit)
	}
}

func positionField(value reflect.Value) sourcePosition {
	field := value.FieldByName("At")
	for field.IsValid() && (field.Kind() == reflect.Interface || field.Kind() == reflect.Pointer) {
		if field.IsNil() {
			return sourcePosition{}
		}
		field = field.Elem()
	}
	if !field.IsValid() || field.Kind() != reflect.Struct {
		return sourcePosition{}
	}
	return sourcePosition{line: intField(field, "Line"), column: intField(field, "Col")}
}

func stringFirstArg(call reflect.Value) string {
	args := call.FieldByName("Args")
	if !args.IsValid() || args.Len() == 0 {
		return ""
	}
	arg := args.Index(0)
	for arg.IsValid() && (arg.Kind() == reflect.Interface || arg.Kind() == reflect.Pointer) {
		if arg.IsNil() {
			return ""
		}
		arg = arg.Elem()
	}
	if !arg.IsValid() || arg.Kind() != reflect.Struct || arg.Type().Name() != "StringLitExpr" {
		return ""
	}
	value := arg.FieldByName("Value")
	if !value.IsValid() || value.Kind() != reflect.Slice {
		return ""
	}
	return string(value.Bytes())
}

func stringField(value reflect.Value, name string) string {
	field := value.FieldByName(name)
	if field.IsValid() && field.Kind() == reflect.String {
		return field.String()
	}
	return ""
}

func intField(value reflect.Value, name string) int {
	field := value.FieldByName(name)
	if field.IsValid() && field.Kind() >= reflect.Int && field.Kind() <= reflect.Int64 {
		return int(field.Int())
	}
	return 0
}

func (b *builder) resolveSymbol(name, module string, kinds ...string) string {
	if name == "" {
		return ""
	}
	allowed := make(map[string]bool, len(kinds))
	for _, kind := range kinds {
		allowed[kind] = true
	}
	wanted := []string{name}
	if module != "" && !strings.Contains(name, ".") {
		// A bare name is only authoritative inside the current module.  Falling
		// back to a repository-wide unique short name would fabricate a call to
		// an unimported module merely because no second symbol shares its name.
		wanted = []string{qualify(module, name)}
	}
	for _, qualified := range wanted {
		var matches []string
		for _, node := range b.symbols {
			if allowed[node.Kind] && node.QualifiedName == qualified {
				matches = append(matches, node.ID)
			}
		}
		matches = sortedUnique(matches)
		if len(matches) == 1 {
			return matches[0]
		}
		if len(matches) > 1 {
			return ""
		}
	}
	// Standalone files have no module namespace, so a repository-wide unique
	// short name is the only canonical identity available to the frontend AST.
	if module != "" {
		return ""
	}
	var matches []string
	for _, node := range b.symbols {
		if allowed[node.Kind] && node.Name == name {
			matches = append(matches, node.ID)
		}
	}
	matches = sortedUnique(matches)
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

func (b *builder) effectNode(name string) string {
	if id := b.effectNodes[name]; id != "" {
		return id
	}
	id := "effect::" + name
	b.effectNodes[name] = id
	b.addNode(Node{ID: id, Kind: "effect", Name: name, QualifiedName: name})
	return id
}

func (b *builder) builtinNode(name string) string {
	if id := b.builtins[name]; id != "" {
		return id
	}
	id := "builtin::" + name
	b.builtins[name] = id
	b.addNode(Node{ID: id, Kind: "function", Name: name, QualifiedName: name, Module: "core"})
	return id
}

func isBuiltin(name string) bool { return strings.HasPrefix(name, "core.") }

func isSpawnBuiltin(name string) bool {
	switch name {
	case "core.spawn", "core.spawn_remote", "core.task_spawn_i32", "core.task_spawn_i32_typed", "core.task_spawn_group_i32", "core.task_spawn_group_i32_typed":
		return true
	default:
		return false
	}
}

func isSendBuiltin(name string) bool {
	switch name {
	case "core.send", "core.send_msg", "core.send_typed":
		return true
	default:
		return false
	}
}

func (b *builder) addNode(node Node) {
	if _, exists := b.nodes[node.ID]; exists {
		return
	}
	b.nodes[node.ID] = node
}

func (b *builder) addEdge(edge Edge) {
	key := edge.Source + "\x00" + edge.Relation + "\x00" + edge.Target + "\x00" + edge.SourceFile + fmt.Sprintf("\x00%d\x00%d", edge.Line, edge.Column)
	b.edges[key] = edge
}

func (b *builder) finish() {
	for _, node := range b.nodes {
		b.graph.Nodes = append(b.graph.Nodes, node)
	}
	for _, edge := range b.edges {
		b.graph.Edges = append(b.graph.Edges, edge)
	}
	sort.Slice(b.graph.Nodes, func(i, j int) bool { return b.graph.Nodes[i].ID < b.graph.Nodes[j].ID })
	sort.Slice(b.graph.Edges, func(i, j int) bool {
		a, z := b.graph.Edges[i], b.graph.Edges[j]
		if a.Source != z.Source {
			return a.Source < z.Source
		}
		if a.Relation != z.Relation {
			return a.Relation < z.Relation
		}
		if a.Target != z.Target {
			return a.Target < z.Target
		}
		if a.SourceFile != z.SourceFile {
			return a.SourceFile < z.SourceFile
		}
		if a.Line != z.Line {
			return a.Line < z.Line
		}
		return a.Column < z.Column
	})
	sort.Slice(b.graph.Diagnostics, func(i, j int) bool {
		a, z := b.graph.Diagnostics[i], b.graph.Diagnostics[j]
		if a.SourceFile != z.SourceFile {
			return a.SourceFile < z.SourceFile
		}
		if a.Line != z.Line {
			return a.Line < z.Line
		}
		if a.Column != z.Column {
			return a.Column < z.Column
		}
		return a.Message < z.Message
	})
}

func extractedEdge(source, target, relation, path string, line, column int) Edge {
	return Edge{Source: source, Target: target, Relation: relation, SourceFile: path, Line: line, Column: column, Extraction: "extracted", Confidence: 1}
}

func qualify(module, name string) string {
	if module == "" || strings.HasPrefix(name, module+".") {
		return name
	}
	return module + "." + name
}

func sortedUnique(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	copyValues := append([]string(nil), values...)
	sort.Strings(copyValues)
	out := copyValues[:0]
	for _, value := range copyValues {
		if value != "" && (len(out) == 0 || out[len(out)-1] != value) {
			out = append(out, value)
		}
	}
	return out
}

func defaultString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
