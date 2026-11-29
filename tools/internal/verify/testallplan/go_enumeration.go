package testallplan

const GoRosterEnumerationSchema = "tetra.verify.go-package-enumeration.v1"

type GoRosterEnumeration struct {
	Schema       string               `json:"schema"`
	ApprovedTree string               `json:"approved_tree"`
	Tree         string               `json:"tree"`
	Profile      string               `json:"profile"`
	Platform     string               `json:"platform"`
	Environment  map[string]string    `json:"environment"`
	Unresolved   []string             `json:"unresolved"`
	Expansions   []GoPatternExpansion `json:"expansions"`
}

type GoPatternExpansion struct {
	Pattern  string                `json:"pattern"`
	Errors   []string              `json:"errors"`
	Packages []GoEnumeratedPackage `json:"packages"`
}

type GoEnumeratedPackage struct {
	Directory  string          `json:"directory"`
	ImportPath string          `json:"import_path"`
	Files      []GoRosterInput `json:"files"`
}
