package model

import "tetra_language/compiler/internal/frontend"

// BorrowArgTemporaryV2 owns one argument until its scalar statement finishes.
// The map key is the original argument node; the frozen AST is unchanged.
type BorrowArgTemporaryV2 struct {
	Name      string
	TypeName  string
	Call      *frontend.CallExpr
	ArgIndex  int
	Statement frontend.Stmt
}
