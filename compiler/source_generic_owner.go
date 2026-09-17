package compiler

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func formatGenericOwnerCallName(call *frontend.CallExpr) string {
	if call.TypeOwner == nil {
		return call.Name
	}
	member := call.Name
	if index := strings.LastIndexByte(member, '.'); index >= 0 {
		member = member[index+1:]
	}
	return formatTypeRef(*call.TypeOwner) + "." + member
}
