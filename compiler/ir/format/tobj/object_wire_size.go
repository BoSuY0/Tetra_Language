package tobj

// objectWireSize returns the byte size of the wire image writeObject builds for
// obj with rows contract rows. writeObject reserves that much before it writes,
// so the image of a large object is allocated once instead of being grown and
// copied on the way.
//
// The size only sets a capacity. A wrong size costs time and never changes the
// image, and TestObjectWireSizeMatchesTheWireImage keeps it exact.
func objectWireSize(obj *Object, rows int) int {
	size := len(objectMagic) + 1
	size += wireStringSize(obj.Target) + wireStringSize(obj.Module)
	size += len(obj.SrcHash) + len(obj.WorldSigHash)
	for _, field := range [...]string{
		obj.CompilerVersion,
		obj.PublicAPIHash,
		obj.MemoryPlanSchema,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringSchema,
		obj.MemoryLoweringDigest,
		obj.CodegenCacheVariant,
		obj.EmittedISARequirement,
	} {
		size += wireStringSize(field)
	}
	// The contract table starts at a multiple of eight bytes.
	size += -size & 7
	// Row count, a reserved word and the requirement set, then one kind, one
	// reserved word and one digest per row.
	size += 4 + 4 + 8 + rows*(4+4+len(ObjectRequirementRowIdentityV1{}.Digest))
	// Each section follows its length.
	size += 4 + len(obj.Code) + 4 + len(obj.RData) + 4 + len(obj.Data)
	// Read-only alignment, zero-filled size and its alignment, symbol count.
	size += 4 + 4 + 4 + 4
	for i := range obj.Symbols {
		symbol := &obj.Symbols[i]
		// Section, offset, signature flag, two slot counts and two digest flags
		// follow the name.
		size += wireStringSize(symbol.Name) + 1 + 4 + 1 + 4 + 4 + 1 + 1
		if symbol.HasContractDigest {
			size += len(symbol.ContractDigest)
		}
		if symbol.HasCallABIDigest {
			size += len(symbol.CallABIDigest)
		}
	}
	size += 4
	for i := range obj.Relocs {
		// Kind and position come before the name, the addend after it.
		size += 1 + 4 + wireStringSize(obj.Relocs[i].Name) + 4
	}
	return size
}

// wireStringSize returns the size of a string on the wire: a two-byte length
// and the bytes.
func wireStringSize(value string) int {
	return 2 + len(value)
}
