package plir

// A raw owner that exists before try needs cleanup on the exceptional edge.
// Until that edge has an explicit ownership proof, it cannot share the
// straight-line release plan obtained by merely walking the inner expression.
func (b *builder) hasRawOwnerLocalsV1() bool {
	for _, local := range b.fn.Locals {
		switch local.TypeName {
		case "raw.Allocator", "raw.Allocation", "raw.FreeResult":
			return true
		}
	}
	return false
}
