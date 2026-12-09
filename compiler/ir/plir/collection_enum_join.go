package plir

// A payload transfer closes its old backing claim just as a call consume
// does. Only the authenticated V8 enum assembly qualifies for complementary
// branch cleanup; ordinary assignments and explicit drops retain their rules.
func (b *builder) collectionEnumBranchTransferV8(op Operation, id string) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || op.CollectionEnumBirthV8 == nil {
		return false
	}
	matched := false
	for _, payload := range op.CollectionEnumBirthV8.Payloads {
		matched = matched || payload.BindingID == id
	}
	if !matched {
		return false
	}
	fn := Function{ExplicitMemoryRuntimeV2: true, Name: b.fn.Name, Ops: []Operation{op}}
	for _, binding := range b.releaseBindingByID {
		fn.ReleaseBindings = append(fn.ReleaseBindings, binding)
	}
	return verifyCollectionEnumBirthSitesV7(fn, releaseDescriptorsInPool(b.releasePool)) == nil
}
