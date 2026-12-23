package proof

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/types"
)

type reviewedLedgerGuard struct {
	function string
	digest   string
	whole    bool
}

// These are source-bound reviews, not exemptions for other Enabled guards.
var reviewedLedgerGuards = map[string][]reviewedLedgerGuard{
	"tetra_language/compiler/driver": {
		{"buildFileWithStatsOptAndSingleMemoryRouteV8",
			"359d0e825568df14da801ece2288867cbc66158e5acc9bc8001ea69d828b4639", false},
		{"NewIncrementalBuildSession",
			"48f1d1518c373baa73ae4d92262546156fcba195e37212d716559ee928513763", true},
		{"IncrementalBuildSession.BuildFileWithStatsOpt",
			"0fd1cfd3d0a09c5329d15ae728362fea2c2577823fb32bc9aef1f8a149f8bb18", false},
		// The incremental operation moved the same guard into this method.
		{"compilerOperation.buildIncremental",
			"0fd1cfd3d0a09c5329d15ae728362fea2c2577823fb32bc9aef1f8a149f8bb18", false},
	},
}

func sourceNodeDigest(pkg *typedPackage, node ast.Node) string {
	if pkg.fset == nil || node == nil {
		return ""
	}
	file := pkg.fset.File(node.Pos())
	if file == nil || pkg.fset.File(node.End()) != file {
		return ""
	}
	raw, ok := pkg.sources[file.Name()]
	start, end := file.Offset(node.Pos()), file.Offset(node.End())
	if !ok || start < 0 || end < start || end > len(raw) {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw[start:end]))
}

func reviewedLedgerRegion(pkg *typedPackage, node ast.Node) ast.Node {
	fn, ok := node.(*ast.FuncDecl)
	if !ok || pkg.info == nil {
		return nil
	}
	object, ok := pkg.info.Defs[fn.Name].(*types.Func)
	if !ok {
		return nil
	}
	for _, review := range reviewedLedgerGuards[plainImport(pkg.meta.ImportPath)] {
		if typedFunctionKey(object) != review.function {
			continue
		}
		if review.whole {
			if sourceNodeDigest(pkg, fn) == review.digest {
				return fn
			}
			return nil
		}
		var match ast.Node
		count := 0
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if guard, ok := node.(*ast.IfStmt); ok && sourceNodeDigest(pkg, guard) == review.digest {
				match = guard
				count++
			}
			return true
		})
		if count == 1 {
			return match
		}
	}
	return nil
}

func withinReviewedLedgerRegion(region, node ast.Node) bool {
	return region != nil && node != nil && region.Pos() <= node.Pos() && node.End() <= region.End()
}
