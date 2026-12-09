package command

import "tetra_language/tools/internal/verify/testallplan"

type protectedCGONamedObservations struct {
	Identity                         testallplan.Identity
	PlanSHA256, FamilyID, Revision   string
	Target, CGOEnabled, StdoutSHA256 string
	Argv                             []string
	Rows                             []protectedCGONamedRow
}

type protectedCGONamedStatus string

const (
	cgoNamedMissing      protectedCGONamedStatus = "missing"
	cgoNamedAmbiguous    protectedCGONamedStatus = "ambiguous"
	cgoNamedIncompatible protectedCGONamedStatus = "incompatible"
	cgoNamedObserved     protectedCGONamedStatus = "observed"
)

type protectedCGONamedRow struct {
	ID, Package, Test string
	Status            protectedCGONamedStatus
	Start, Terminal   *protectedCGORawEvent
}

type protectedCGORawEvent struct {
	Action, SHA256 string
	Start, End     int
	raw            []byte
}
