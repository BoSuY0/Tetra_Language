package model

import "tetra_language/compiler/internal/frontend"

// SendTypedOwnedV2 records a checked process-root mailbox boundary. It does
// not change the frontend wire representation or the public actor ABI.
type SendTypedOwnedV2 struct {
	Kind         string
	TypeName     string
	PayloadOwner string
	Temporary    bool
	DescriptorID string
	Claims       []SendTypedOwnedClaimV2
}

type SendTypedOwnedClaimV2 struct {
	Path     string
	TypeName string
}

type SendTypedOwnedCallsV2 map[*frontend.CallExpr]SendTypedOwnedV2
