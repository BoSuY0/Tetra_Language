package testallplan

const (
	GoRosterSchema      = "tetra.verify.approved-go-roster.v1"
	GoRosterProtocol    = "go-list-and-test-binary.v1"
	GoRosterSubset      = "known-subset"
	GoRosterActive      = "active-top-level"
	GoRosterFamily      = "canonical.go"
	GoPackageTerminal   = "go-test-package"
	GoRosterTopLevelGap = "canonical Go active packages, tests and dynamic subtests"
	GoRosterDynamicGap  = "canonical Go dynamic subtests and runtime applicability"
)

type GoRoster struct {
	Schema       string            `json:"schema"`
	Protocol     string            `json:"protocol"`
	Coverage     string            `json:"coverage"`
	ApprovedTree string            `json:"approved_tree"`
	Tree         string            `json:"tree"`
	Profile      string            `json:"profile"`
	Platform     string            `json:"platform"`
	Patterns     []string          `json:"patterns"`
	Environment  map[string]string `json:"environment"`
	Assertions   []GoRosterInput   `json:"assertions"`
	Packages     []GoRosterPackage `json:"packages"`
}

type GoRosterPackage struct {
	ImportPath string          `json:"import_path"`
	Directory  string          `json:"directory"`
	Files      []GoRosterInput `json:"files"`
	Cases      []GoRosterCase  `json:"cases"`
}

type GoRosterInput struct {
	Revision
	Mode string `json:"git_mode"`
}

type GoRosterCase struct {
	Name       string `json:"name"`
	Assertion  string `json:"assertion"`
	SkipReason string `json:"skip_reason,omitempty"`
}
