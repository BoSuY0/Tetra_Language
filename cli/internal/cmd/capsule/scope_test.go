package capsule

import "testing"

func TestScopedPermissions(t *testing.T) {
	const manifest = `manifest "tetra.capsule.v1"
capsule Scoped:
    id "tetra://examples/scoped"
    version "1.0.0"
    allow:
        net.connect("API.Example.com:443")
        env.read("PORT")
        fs.read("./data")
        ffi.deny
`
	m, err := Parse("Capsule.t4", []byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`net.connect("api.example.com:443")`, `env.read("PORT")`, `fs.read("./data/input")`,
	} {
		if !Covers(m.Permissions, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, denied := range []string{
		`fs.read("./database")`, "fs.read", `fs.write("./data")`,
		`env.read("PATH")`, `net.connect("api.example.com:80")`,
		`ffi.allow("tetra://examples/helper")`,
	} {
		if Covers(m.Permissions, denied) {
			t.Errorf("unexpected grant: %s", denied)
		}
	}
	for _, invalid := range []string{
		`fs.read("./../data")`, `fs.read("/etc")`, `fs.read("./data/../other")`,
		`net.connect("*:443")`, `net.connect("example.com:65536")`, `env.read("*")`,
		`ffi.allow("tetra://examples/helper")`, `ffi.allow("*")`,
	} {
		if _, err := Parse("Capsule.t4", []byte(manifest+"        "+invalid+"\n")); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}
