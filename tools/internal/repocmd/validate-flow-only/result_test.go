package command

import (
	"bytes"
	"fmt"
	"testing"
)

func TestFlowOnlyResultChannel(t *testing.T) {
	const prefix = `{"schema":"tetra.flow-only-result.v1",`
	const location = `{"path":"examples/main.t4","line":2,"column":3}`
	finding := flowIssue{Path: "examples/main.t4", Line: 2, Column: 3, Message: "human diagnostic"}
	var stdout, stderr bytes.Buffer
	if code := runFlowOnly([]string{"--result-json", "--"}, &stdout, &stderr); code != 2 ||
		stderr.Len() != 0 || stdout.String() != prefix+
		`"finding_count":0,"locations":[],"status":"incomplete"}`+"\n" {
		t.Fatalf("usage: exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	for _, tc := range []struct {
		issues   []flowIssue
		complete bool
		want     string
	}{
		{nil, true, `"finding_count":0,"locations":[],"status":"complete-no-findings"}`},
		{[]flowIssue{finding}, true, `"finding_count":1,"locations":[` + location +
			`],"status":"complete-findings"}`},
		{[]flowIssue{finding}, false, `"finding_count":1,"locations":[` + location +
			`],"status":"incomplete"}`},
		{[]flowIssue{{Path: "/examples/main.t4", Line: 2, Column: 3}}, true,
			`"finding_count":1,"locations":[],"status":"complete-findings"}`},
	} {
		stdout.Reset()
		if err := writeFlowResult(&stdout, tc.issues, tc.complete); err != nil {
			t.Fatal(err)
		}
		if got, want := stdout.String(), prefix+tc.want+"\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	findings := make([]flowIssue, flowLocationLimit+1)
	for i := range findings {
		findings[i] = finding
		findings[i].Line = i + 1
	}
	stdout.Reset()
	if err := writeFlowResult(&stdout, findings, true); err != nil {
		t.Fatal(err)
	}
	if count := bytes.Count(stdout.Bytes(), []byte(`"path":`)); count != flowLocationLimit ||
		!bytes.Contains(stdout.Bytes(), []byte(fmt.Sprintf(`"finding_count":%d`, len(findings)))) {
		t.Fatalf("unexpected bounded summary: %s", &stdout)
	}
}
