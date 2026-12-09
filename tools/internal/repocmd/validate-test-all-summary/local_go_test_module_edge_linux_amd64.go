package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
	"tetra_language/internal/strictjson"
)

const (
	moduleEdgeRole      = "test-only-in-package-module"
	moduleEdgeOwner     = "tetra_language/tools/scriptstest/workflows"
	moduleEdgeImport    = "golang.org/x/mod/semver"
	moduleEdgeVersion   = "v0.37.0"
	moduleEdgeArchiveH1 = "h1:vF1DjpVEshcIqoEaauuHebaLk1O1forxjxBaVn884JQ="
	moduleEdgeModH1     = "h1:m8S8VeM9r4dzDwjrKO0a1sZP3YjeMamRRlD+fmR2Q/0="
	moduleEdgeFields    = "ImportPath,Name,Dir,Standard,ForTest,DepOnly,GoFiles,CgoFiles,TestGo" +
		"Files,XTestGoFiles,Imports,TestImports,XTestImports,Module,Error,Inc" +
		"omplete,DepsErrors"
)

var moduleEdgePins = []struct {
	name  string
	bytes int64
	sha   string
}{
	{"actual.argv", 317, "0ce8af2f01ba6b1336492e471f0baef933e76837ef76999b12dc31300815f739"},
	{"actual.cwd", 109, "9155b0e96bbc8bb442f83312a6ace6c7f967a26a85414c2a5a4077eeb2f6b9d1"},
	{"actual.env.json", 1452, "2d6965ca8c4cb15d01fe5b41b90bd37422014e90fb047807a556f072a4582338"},
	{"actual.wait.json", 30, "dcb3429d2db4308cf2875ce27f7e5e5b0cbc3365ab88dba14a004cc115a30bb2"},
	{"actual.stderr", 41, "2eb88d183adf9602e722c9a41bc0721b73053887270fc250e52a34e0afcf431b"},
	{"actual.stdout", 97104, "4f4a9be675b717dc121cc9c4357ed6bd833bd63087c20d17800fa019cbeeeedb"},
}

type moduleEdgeModule struct {
	Path      string
	Dir       string
	GoMod     string
	GoVersion string
	Main      bool   `json:",omitempty"`
	Version   string `json:",omitempty"`
	Time      string `json:",omitempty"`
	Sum       string `json:",omitempty"`
	GoModSum  string `json:",omitempty"`
}

type moduleEdgeRow struct {
	ImportPath   string
	Name         string
	Dir          string
	Standard     bool              `json:",omitempty"`
	DepOnly      bool              `json:",omitempty"`
	ForTest      string            `json:",omitempty"`
	Module       *moduleEdgeModule `json:",omitempty"`
	GoFiles      []string          `json:",omitempty"`
	TestGoFiles  []string          `json:",omitempty"`
	XTestGoFiles []string          `json:",omitempty"`
	Imports      []string          `json:",omitempty"`
	TestImports  []string          `json:",omitempty"`
	XTestImports []string          `json:",omitempty"`
}

func readLocalModuleTestEdge(ownerPath, scopePath, scopeSHA string, out, diagnostic io.Writer) int {
	refuse := func(reason string) int {
		fmt.Fprintln(diagnostic, "Go test module edge unavailable: "+reason)
		return 2
	}
	scopeDir, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, filepath.Dir(scopePath), false)
	if err != nil {
		return refuse("independent scope directory is not private")
	}
	defer unix.Close(scopeDir)
	raw, err := readLocalDirectNamedGoSealedLeaf(scopeDir, filepath.Base(scopePath), 4096)
	if err != nil || providerWitnessDigest(raw) != scopeSHA {
		return refuse("independent scope pin does not match")
	}
	limits := strictjson.Limits{MaxInputBytes: 4096, MaxDepth: 2, MaxArrayItems: 1,
		MaxObjectKeys: 32, MaxValues: 40, MaxStringBytes: 1024}
	var scope map[string]string
	if strictjson.Decode(raw, &scope, limits) != nil {
		return refuse("invalid independent scope")
	}
	capture, goRoot := scope["capture_root_label"], scope["go_root_label"]
	expected := map[string]string{
		"role": moduleEdgeRole, "capture_root_label": capture, "go_root_label": goRoot,
		"subject_commit": "4400c33a45eafd29275450533b23bda0db74fcc5",
		"subject_tree":   "04980a7065af518ee1fa1a8cda8b26266ce8949b",
		"source":         "tools/scriptstest/workflows/container_workflow_test.go",
		"source_blob":    "ee620efc525a313d5739f0884b74d5bad2717a4c", "source_import_line": "10",
		"test_import": moduleEdgeImport, "module": "golang.org/x/mod",
		"module_version": moduleEdgeVersion,
		"archive_h1":     moduleEdgeArchiveH1, "go_mod_h1": moduleEdgeModH1,
		"archive_h1_anchor": "tools/go.sum:88", "go_mod_h1_anchor": "tools/go.sum:89",
		"projection_sha256": "592ca4b3f6d23abb8e9a0cc5155af4c79019c602ea076e9c4ae097c8d4c42c6e",
		"proxy_sha256":      "1c0ae174b2359d153f22f614be78340922787d8e1f734ec0880efe5d92312143",
	}
	for _, p := range moduleEdgePins {
		expected[p.name+"_sha256"] = p.sha
	}
	if !maps.Equal(scope, expected) || !validProtectedOwnerPath(capture) ||
		!validProtectedOwnerPath(goRoot) ||
		strings.ContainsAny(capture+goRoot, " \t\r\n\x00") || ownerPath != filepath.Join(capture,
		"proof") {
		return refuse("scope does not bind this capture and source")
	}
	fd, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, ownerPath, false)
	if err != nil {
		return refuse("originals directory is not private")
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&0o7777 != 0o500 {
		return refuse("originals directory is not sealed")
	}
	inputs := map[string][]byte{}
	for _, p := range moduleEdgePins {
		b, err := readLocalDirectNamedGoSealedLeaf(fd, p.name, p.bytes)
		if err != nil || int64(len(b)) != p.bytes || providerWitnessDigest(b) != p.sha {
			return refuse("original leaf does not match its byte pin")
		}
		inputs[p.name] = b
	}

	project := capture + "/projection"
	argv := []string{goRoot + "/bin/go", "list", "-deps", "-test", "-mod=readonly",
		"-buildvcs=false", "-json=" + moduleEdgeFields, "./tools/scriptstest/workflows"}
	if string(inputs["actual.argv"]) != strings.Join(argv, "\n")+"\n" || string(
		inputs["actual.cwd"]) != project+"\n" ||
		string(inputs["actual.wait.json"]) != "{\"exit\":0,\"normal_exit\":true}\n" ||
		string(inputs["actual.stderr"]) != "go: downloading golang.org/x/mod v0.37.0\n" {
		return refuse("literal metadata invocation or normal wait differs")
	}
	env := map[string]string{
		"CGO_ENABLED": "0", "GO111MODULE": "on", "GOAMD64": "v1", "GOARCH": "amd64", "GOENV": "off",
		"GOEXPERIMENT": "nodwarf5",
		"GOFLAGS":      "", "GOINSECURE": "", "GONOPROXY": "none", "GONOSUMDB": "none",
		"GOOS": "linux", "GOPACKAGESDRIVER": "off",
		"GOPRIVATE": "", "GOPROXY": "file://" + capture + "/proxy", "GOROOT": goRoot, "GOSUMDB": "off",
		"GOTELEMETRY": "off",
		"GOTOOLCHAIN": "local", "GOVCS": "*:off", "GOWORK": project + "/go.work", "LC_ALL": "C",
		"PATH": goRoot + "/bin", "TZ": "UTC",
	}
	for key, dir := range map[string]string{"HOME": "home", "GOCACHE": "gocache",
		"GOTMPDIR": "gotmp", "TMPDIR": "gotmp", "GOPATH": "gopath", "GOMODCACHE": "gomodcache"} {
		env[key] = capture + "/" + dir
	}
	var settings map[string]string
	limits.MaxObjectKeys, limits.MaxValues = 32, 64
	if strictjson.Decode(inputs["actual.env.json"], &settings, limits) != nil || !maps.Equal(
		settings, env) {
		return refuse("recorded file-only environment differs")
	}
	if !verifyRecordedModuleTestEdge(inputs["actual.stdout"], capture, goRoot) {
		return refuse("projected owner, test variant, or module edge did not verify")
	}
	report := map[string]any{
		"schema": "tetra.verify.local-go-test-module-edge.v1",
		"scope":  "local-candidate-recorded-metadata-only",
		"role":   moduleEdgeRole, "status": "edge_verified", "package": moduleEdgeOwner,
		"test_variant": moduleEdgeOwner + " [" + moduleEdgeOwner + ".test]",
		"dependency":   moduleEdgeImport,
		"module":       "golang.org/x/mod", "module_version": moduleEdgeVersion,
		"archive_h1": moduleEdgeArchiveH1, "go_mod_h1": moduleEdgeModH1,
		"recorded_metadata_wait":  map[string]any{"normal_exit": true, "exit": 0},
		"test_execution_observed": false, "rows_checked": 132,
		"expected_scope_sha256": scopeSHA, "stdout_sha256": scope["actual.stdout_sha256"],
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return refuse("result could not be written")
	}
	return 0
}

func verifyRecordedModuleTestEdge(raw []byte, capture, goRoot string) bool {
	const main = moduleEdgeOwner + ".test"
	const variant = moduleEdgeOwner + " [" + main + "]"
	const module = "golang.org/x/mod"
	const gate = "tetra_language/tools/internal/gatecontract"
	const strict = "tetra_language/internal/strictjson"
	project := capture + "/projection"
	moduleDir := capture + "/gomodcache/" + module + "@" + moduleEdgeVersion
	ownerMod := moduleEdgeModule{Path: "tetra_language/tools", Dir: project + "/tools",
		GoMod: project + "/tools/go.mod", GoVersion: "1.25.0", Main: true}
	rootMod := moduleEdgeModule{Path: "tetra_language", Dir: project, GoMod: project + "/go.mod",
		GoVersion: "1.20", Main: true}
	depMod := moduleEdgeModule{Path: module, Dir: moduleDir, GoVersion: "1.25.0",
		Version: moduleEdgeVersion, Time: "2026-06-08T15:10:58Z",
		GoMod: capture + "/gomodcache/cache/download/" + module + "/@v/" + moduleEdgeVersion + ".mod",
		Sum:   moduleEdgeArchiveH1, GoModSum: moduleEdgeModH1}
	ownerDir := project + "/tools/scriptstest/workflows"
	subpaths := map[string]string{moduleEdgeImport: "semver", module + "/modfile": "modfile",
		module + "/module": "module", module + "/internal/lazyregexp": "internal/lazyregexp"}
	limits := strictjson.Limits{MaxInputBytes: 16 << 10, MaxDepth: 4, MaxArrayItems: 192,
		MaxObjectKeys: 20, MaxValues: 512, MaxStringBytes: 1024}
	reader := strictjson.NewStream(bytes.NewReader(raw), limits)
	rows := map[string]moduleEdgeRow{}
	standard := 0
	for {
		body, err := reader.Next()
		if err == io.EOF {
			break
		}
		var row moduleEdgeRow
		if err != nil || len(rows) >= 132 || strictjson.Decode(body, &row, limits) != nil ||
			!protectedOwnerExactConfig(body, row) || row.Name == "" || row.ImportPath == "" {
			return false
		}
		key := row.ImportPath
		if _, ok := rows[key]; ok {
			return false
		}
		for _, items := range [][]string{row.GoFiles, row.TestGoFiles, row.XTestGoFiles, row.Imports,
			row.TestImports, row.XTestImports} {
			for i, s := range items {
				if s == "" || slices.Contains(items[:i], s) {
					return false
				}
			}
		}
		isOwner := key == moduleEdgeOwner || key == variant || key == main
		if row.DepOnly == isOwner || (key == variant && row.ForTest != moduleEdgeOwner) || (key !=
			variant && row.ForTest != "") {
			return false
		}
		switch {
		case isOwner:
			if row.Standard || row.Module == nil || *row.Module != ownerMod || row.Dir != ownerDir ||
				len(row.XTestGoFiles) != 0 || len(row.XTestImports) != 0 {
				return false
			}
		case row.Standard:
			if !localGoEdgeImportPath(key) || row.Module != nil || row.Dir != goRoot+"/src/"+key {
				return false
			}
			standard++
		case key == gate:
			if row.Module == nil || *row.Module != ownerMod || row.Dir != project+
				"/tools/internal/gatecontract" {
				return false
			}
		case key == strict:
			if row.Module == nil || *row.Module != rootMod || row.Dir != project+"/internal/strictjson" {
				return false
			}
		default:
			sub, ok := subpaths[key]
			if !ok || row.Module == nil || *row.Module != depMod || row.Dir != moduleDir+"/"+sub {
				return false
			}
		}
		rows[key] = row
	}
	if len(rows) != 132 || standard != 123 {
		return false
	}
	base, test, launcher := rows[moduleEdgeOwner], rows[variant], rows[main]
	dep, ok := rows[moduleEdgeImport]
	if !ok || dep.Standard || dep.Module == nil || *dep.Module != depMod || dep.Name != "semver" ||
		!slices.Equal(dep.GoFiles, []string{"semver.go"}) {
		return false
	}
	expectedFiles := []string{"ci_workflow_test.go", "container_workflow_test.go",
		"full_platform_ui_runtime_ci_test.go", "helpers_test.go",
		"json_toon_assurance_workflow_test.go", "release_full_platform_ui_runtime_gate_test.go",
		"release_packages_gates_test.go"}
	expectedImports := []string{"encoding/json", "golang.org/x/mod/modfile", moduleEdgeImport, "os",
		"os/exec", "path/filepath", "runtime", "strings", "testing", gate}
	for _, r := range [][]string{base.TestGoFiles, test.TestGoFiles, test.GoFiles} {
		if !slices.Equal(slices.Sorted(slices.Values(r)), expectedFiles) {
			return false
		}
	}
	for _, r := range [][]string{base.TestImports, test.TestImports, test.Imports} {
		if !slices.Equal(slices.Sorted(slices.Values(r)), expectedImports) {
			return false
		}
	}
	if base.Name != "workflows" || test.Name != "workflows" || launcher.Name != "main" || len(
		base.GoFiles) != 0 || len(base.Imports) != 0 ||
		len(launcher.TestGoFiles) != 0 || len(launcher.TestImports) != 0 || !slices.Contains(
		launcher.Imports, variant) || len(launcher.GoFiles) != 1 {
		return false
	}
	generated, ok := strings.CutPrefix(launcher.GoFiles[0], capture+"/gocache/")
	bucket, leaf, hasBucket := strings.Cut(generated, "/")
	id, hasSuffix := strings.CutSuffix(leaf, "-d")
	if !ok || !hasBucket || !hasSuffix || !protectedSHA256(id) || bucket != id[:2] {
		return false
	}
	seen := map[string]bool{main: true}
	queue := []string{main}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, n := range rows[node].Imports {
			if _, ok := rows[n]; !ok || n == moduleEdgeOwner {
				return false
			}
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return len(seen) == len(rows)-1
}
