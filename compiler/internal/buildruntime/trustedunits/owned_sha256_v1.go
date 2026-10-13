package trustedunits

// BuildOwnedSHA256CodeV1 returns the deterministic SHA-256 implementation for
// embedding inside one authenticated owner's Code extent. It has no external
// symbol, relocation or imported call. Its internal direct calls stay inside
// the returned bytes. The caller must authenticate the complete owning slice;
// these bytes alone do not confer runtime trust.
//
// The private SysV ABI is (RDI input, RSI length, RDX output32) -> EAX zero.
// The implementation preserves every callee-saved register.
func BuildOwnedSHA256CodeV1() ([]byte, error) {
	return buildRuntimeTrustedSHA256V1()
}
