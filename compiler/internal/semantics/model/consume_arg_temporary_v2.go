package model

import "tetra_language/compiler/internal/frontend"

// ConsumeArgTemporaryV2 names statement-evaluation storage for an owned
// argument. The call takes the owner only after all arguments succeed.
type ConsumeArgTemporaryV2 struct {
	Name     string
	TypeName string
	Call     *frontend.CallExpr
	ArgIndex int
}
