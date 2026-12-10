package ir

// BlobKey identifies static data. Equal immutable data can share an address.
// Named mutable data can share an address only for the same allocation.
type BlobKey struct {
	Content string
	Name    string
}

func (i *IRInstr) BlobKey() BlobKey {
	key := BlobKey{Content: string(i.Str)}
	if i.BlobStorage == IRBlobStorageMutableV1 {
		key.Name = i.Name
	}
	return key
}
