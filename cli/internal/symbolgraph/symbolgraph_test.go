package symbolgraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildExtractsDeterministicSymbolsAndRelations(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "dep.tetra", `module dep

func answer() -> Int:
    return 42
`)
	writeSource(t, root, "main.tetra", `module app
import dep

var total: Int = 0

func main() -> Int
uses io:
    total = dep.answer()
    return total

test "main works":
    expect main() == 42
`)
	writeSource(t, root, "types.tetra", `module app

struct Box:
    value: Int

protocol Runner:
    func run() -> Int

extension Box:
    func run() -> Int
    uses io:
        return 42

impl Box: Runner
`)
	writeSource(t, root, "actor.tetra", `module app

actor Worker:
    func start() -> Int
    uses actors:
        let peer: actor = core.spawn("Worker.start")
        let sent: Int = core.send(peer, 1)
        return sent
`)

	first, err := Build(Options{Root: root, Paths: []string{root}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	second, err := Build(Options{Root: root, Paths: []string{root}})
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("Build output is not deterministic")
	}

	for _, kind := range []string{
		"file", "module", "function", "actor", "protocol", "extension",
		"implementation", "struct", "global", "test",
	} {
		if !hasNodeKind(first.Nodes, kind) {
			t.Errorf("missing node kind %q", kind)
		}
	}
	for _, relation := range []string{
		"contains", "imports", "calls", "implements", "extends", "uses_effect",
		"reads", "writes", "spawns", "sends",
	} {
		if !hasEdgeRelation(first.Edges, relation) {
			t.Errorf("missing edge relation %q", relation)
		}
	}
	if first.Schema != SchemaV1 {
		t.Fatalf("schema = %q, want %q", first.Schema, SchemaV1)
	}
	if first.Root != "." {
		t.Fatalf("root = %q, want .", first.Root)
	}
	if len(first.Diagnostics) > 0 {
		t.Logf("diagnostics: %#v", first.Diagnostics)
	}
	for _, node := range first.Nodes {
		if filepath.IsAbs(node.SourceFile) {
			t.Errorf("absolute node path leaked: %q", node.SourceFile)
		}
	}
	for _, edge := range first.Edges {
		if filepath.IsAbs(edge.SourceFile) {
			t.Errorf("absolute edge path leaked: %q", edge.SourceFile)
		}
	}
}

func TestBuildKeepsDiagnosticsAndDoesNotInventAmbiguousCalls(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "one.tetra", "module one\nfunc duplicate() -> Int:\n    return 1\n")
	writeSource(t, root, "two.tetra", "module two\nfunc duplicate() -> Int:\n    return 2\n")
	writeSource(t, root, "caller.tetra", "func caller() -> Int:\n    return duplicate()\n")
	writeSource(t, root, "broken.tetra", "func broken( -> Int\n")

	graph, err := Build(Options{Root: root, Paths: []string{root}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(graph.Diagnostics) == 0 {
		t.Fatal("expected parse diagnostic")
	}
	for _, edge := range graph.Edges {
		if edge.Relation == "calls" && strings.Contains(edge.Source, "caller") {
			t.Fatalf("ambiguous call produced edge: %#v", edge)
		}
	}
	if !hasSourceFile(graph.Nodes, "broken.tetra") {
		t.Fatal("broken source must retain a file node")
	}
}

func TestBuildDoesNotResolveBareCallIntoUnimportedModule(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "dep.tetra", "module dep\nfunc hidden() -> Int:\n    return 1\n")
	writeSource(t, root, "caller.tetra", "module app\nfunc caller() -> Int:\n    return hidden()\n")

	graph, err := Build(Options{Root: root, Paths: []string{root}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, edge := range graph.Edges {
		if edge.Relation == "calls" && strings.Contains(edge.Source, "caller") {
			t.Fatalf("unimported short name produced a call edge: %#v", edge)
		}
	}
}

func TestMarshalIsStableAndValidJSON(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "main.t4", "func main() -> Int:\n    return 0\n")
	graph, err := Build(Options{Root: root, Paths: []string{root}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	first, err := Marshal(graph)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	second, err := Marshal(graph)
	if err != nil {
		t.Fatalf("second Marshal: %v", err)
	}
	if string(first) != string(second) {
		t.Fatal("Marshal output differs between runs")
	}
	var decoded Graph
	if err := json.Unmarshal(first, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
}

func writeSource(t *testing.T, root, name, source string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasNodeKind(nodes []Node, kind string) bool {
	for _, node := range nodes {
		if node.Kind == kind {
			return true
		}
	}
	return false
}

func hasEdgeRelation(edges []Edge, relation string) bool {
	for _, edge := range edges {
		if edge.Relation == relation {
			return true
		}
	}
	return false
}

func hasSourceFile(nodes []Node, sourceFile string) bool {
	for _, node := range nodes {
		if node.SourceFile == sourceFile {
			return true
		}
	}
	return false
}
