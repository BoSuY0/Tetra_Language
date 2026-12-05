package rangeproof

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func RangeBoundsProofID(
	kind string,
	indexName string,
	baseName string,
	pos frontend.Position,
) string {
	baseName = strings.NewReplacer(".", "_", " ", "_").Replace(baseName)
	if baseName == "" {
		baseName = "value"
	}
	return fmt.Sprintf(
		"proof:%s:%s:%s:%d:%d",
		kind,
		indexName,
		baseName,
		pos.Line,
		pos.Col,
	)
}

func CopyLoopBoundsProofID(name string, pos frontend.Position) string {
	name = strings.NewReplacer(".", "_", " ", "_").Replace(name)
	if name == "" {
		name = "copy"
	}
	return fmt.Sprintf("proof:copy-loop:%s:%d:%d", name, pos.Line, pos.Col)
}

func ForCollectionBoundsProofID(stmt *frontend.ForRangeStmt) string {
	kind := "for-collection"
	if IsViewCollectionIterable(stmt.Iterable) {
		kind = "for-collection-view"
	}
	return fmt.Sprintf("proof:%s:%s:%d:%d", kind, stmt.Name, stmt.At.Line, stmt.At.Col)
}

func IsViewCollectionIterable(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	return strings.HasPrefix(name, "core.slice_window_") ||
		strings.HasPrefix(name, "core.slice_prefix_") ||
		strings.HasPrefix(name, "core.slice_suffix_") ||
		name == "core.string_window" ||
		name == "core.string_prefix" ||
		name == "core.string_suffix"
}
