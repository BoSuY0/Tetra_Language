package ir

// A guarded enum or closure record without an owner leaf (an Int capture or a
// plain function) has only its value words and the filled word: Stride is
// ValueBytes + 8 and no token/live pair exists. Put, take and read still check
// the filled word, so a read after a take traps. The tag word plus at least one
// value word is the smallest such record. An owning record keeps the
// predecessor's tag plus two-word owner minimum.
func collectionEnumMinValueBytesV15(layout *CollectionEnumElementV7) uint32 {
	if layout != nil && len(layout.Leaves) == 0 {
		return 16
	}
	return 24
}
