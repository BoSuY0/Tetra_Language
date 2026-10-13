package semantics

import "tetra_language/compiler/internal/frontend"

// This defer retains only a scalar length. It cannot export a collection
// header, move a token, call a consumer, or write through an alias. The normal
// checker and PLIR lifetime proof still order the read before owner release.
func (s *releaseDataflowBoundaryV1) deferredCollectionLengthV9(stmt *frontend.LetStmt) bool {
	if s == nil || stmt == nil || stmt.Mutable || stmt.Type.Name != "Int" &&
		stmt.Type.Name != "i32" {
		return false
	}
	field, direct := stmt.Value.(*frontend.FieldAccessExpr)
	if !direct || field == nil || field.Field != "len" {
		return false
	}
	path, named := canonicalOwnershipAccessPath(field.Base)
	name := s.pathTypeV1(path, s.localTypes)
	return named && ownedCollectionReleaseV7(name, s.types) && s.expression(stmt.Value)
}
