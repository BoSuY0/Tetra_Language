package main

const (
	supplyChainAuthorityPath   = "docs/architecture/security_supply_chain_v1.md"
	supplyChainAuthorityMarker = "schema=tetra.security.supply-chain.v1"
	supplyChainAuthoritySHA256 = "255bef33460148396e1790fe215d96c96c60028898e5002dded6fa7d84b0177e"
)

func init() {
	for _, exception := range canonicalBlockExceptions {
		if exception.Path == supplyChainAuthorityPath &&
			exception.Marker == supplyChainAuthorityMarker {
			panic("duplicate supply-chain canonical authority exception")
		}
	}
	canonicalBlockExceptions = append(
		canonicalBlockExceptions,
		canonicalBlockException{
			Path:   supplyChainAuthorityPath,
			Marker: supplyChainAuthorityMarker,
			SHA256: supplyChainAuthoritySHA256,
		},
	)
}
