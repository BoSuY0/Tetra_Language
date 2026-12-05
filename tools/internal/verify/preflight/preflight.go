// Package preflight detects selected infrastructure failures before capture.
package preflight

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

// Check reports each detected failure with an actionable fix.
func Check(ctx context.Context, root string, tests []selector.Test, m slot.Manifest) []string {
	return check(ctx, root, tests, m, true)
}

func CheckGoOnly(
	ctx context.Context, root string, tests []selector.Test, m slot.Manifest,
) []string {
	return check(ctx, root, tests, m, false)
}

func check(ctx context.Context, root string, tests []selector.Test, m slot.Manifest,
	checkCompilerSetup bool,
) []string {
	var failures []string
	space := func(path string, min uint64, fix string) {
		if problem := spaceFailure(path, min, fix); problem != "" {
			failures = append(failures, problem)
		}
	}
	space(root, 8<<30, "free at least 8 GiB on the repository filesystem")
	space(os.TempDir(), 256<<20, "free at least 256 MiB in the temporary filesystem")
	if mem, err := availableMemory(); err != nil || mem < 2<<30 {
		failures = append(failures, "less than 2 GiB available RAM or memory is unknown; free RAM")
	}
	cmd := exec.CommandContext(ctx, "go", "version")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=go1.26.5", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "go1.26.5 ") {
		failures = append(failures, "Go 1.26.5 is unavailable; install the pinned toolchain locally")
	}
	if os.Getenv("GOFLAGS") != "" {
		failures = append(failures, "GOFLAGS can change the test inventory; unset GOFLAGS")
	}
	if work := os.Getenv("GOWORK"); work != "" && work != filepath.Join(root, "go.work") {
		failures = append(failures, "GOWORK changes the workspace; unset GOWORK")
	}
	compilerTests, graphTests, displayTests := false, false, false
	for _, t := range tests {
		compilerTests = compilerTests || strings.HasPrefix(t.Package, "./compiler") ||
			strings.HasPrefix(t.Package, "./cli") || strings.HasPrefix(t.Package, "./tools/scriptstest")
		graphTests = graphTests || UsesKnowledgeGraph(t)
		displayTests = displayTests || strings.Contains(t.Name, "WebGPU")
		for _, writer := range m.UnsupportedWriters {
			if strings.Split(t.Name, "/")[0] == writer.Test {
				failures = append(failures, writer.Test+": "+writer.Reason)
			}
		}
	}
	if compilerTests && checkCompilerSetup {
		c := exec.CommandContext(ctx, "/usr/bin/python3", "-c", trustCheck, root)
		if out, err := c.CombinedOutput(); err != nil {
			failures = append(failures, "RTM2008 trust inventory differs: "+
				strings.TrimSpace(string(out))+"; regenerate the trust inventory under its shared lock")
		}
		if staleTetra(root) {
			failures = append(failures, "./tetra is missing or older than compiler sources; "+
				"rebuild it through the shared heavy guard with pinned Go settings")
		}
	}
	if graphTests {
		c := exec.CommandContext(ctx, "bash", "scripts/tools/knowledge_graph.sh", "check")
		c.Dir = root
		if out, err := c.CombinedOutput(); err != nil {
			failures = append(failures, "graph index check failed: "+strings.TrimSpace(string(out))+
				"; run the documented knowledge graph refresh")
		}
	}
	if displayTests && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		failures = append(failures,
			"display is unavailable for the selected WebGPU test; start a display")
	}
	return failures
}

// UsesKnowledgeGraph identifies requests for the checkout's generated indexes.
func UsesKnowledgeGraph(t selector.Test) bool {
	return t.Package == "./tools/knowledge_graph" ||
		strings.HasPrefix(t.Package, "./tools/knowledge_graph/") ||
		strings.Contains(t.Name, "Graphify") || strings.Contains(t.Name, "CodeGraph")
}

func spaceFailure(path string, min uint64, fix string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return fmt.Sprintf("check free space at %s: %v; %s", path, err, fix)
	}
	if st.Bavail*uint64(st.Bsize) < min {
		return fmt.Sprintf("low free space at %s; %s", path, fix)
	}
	return ""
}

func availableMemory() (uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) >= 2 && fields[0] == "MemAvailable:" {
			n, err := strconv.ParseUint(fields[1], 10, 64)
			return n * 1024, err
		}
	}
	return 0, fmt.Errorf("MemAvailable not found")
}

func staleTetra(root string) bool {
	info, err := os.Stat(filepath.Join(root, "tetra"))
	if err != nil {
		return true
	}
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--",
		"compiler/*.go", "cli/*.go", "go.work", "go.mod", "compiler/go.mod", "cli/go.mod")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return true
	}
	for _, p := range bytes.Split(raw, []byte{0}) {
		if len(p) == 0 {
			continue
		}
		if s, err := os.Stat(filepath.Join(root, string(p))); err == nil &&
			s.ModTime().After(info.ModTime()) {
			return true
		}
	}
	return false
}

// The manifest authenticates the projection helper before it is evaluated.
const trustCheck = `import hashlib,json,os,pathlib,stat,sys
root=pathlib.Path(sys.argv[1])
manifest=root/'docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json'
data=json.loads(manifest.read_bytes())
if data.get('schema')!='tetra.runtime-object-trust-manifest.standalone-static.v2':
    raise SystemExit('invalid manifest schema')
records=data.get('inputs',[])
helper=[r for r in records if r.get('path')=='repo/scripts/tools/rtm_v1_projection_v3.py']
if len(helper)!=1: raise SystemExit('projection helper is missing')
contents=(root/'scripts/tools/rtm_v1_projection_v3.py').read_bytes()
if 'sha256:'+hashlib.sha256(contents).hexdigest()!=helper[0].get('sha256'):
    raise SystemExit('projection helper differs')
projection={}
exec(compile(contents,'rtm_v1_projection_v3.py','exec'),projection)
for r in records:
    if r.get('class')!='Repository': continue
    name=r.get('path','')
    if not name.startswith('repo/') or any(x in ('','.','..') for x in name[5:].split('/')):
        raise SystemExit('invalid inventory path')
    p=root/name[5:]
    try:
        st=p.lstat()
        if not stat.S_ISREG(st.st_mode): raise OSError('not a regular file')
        b=p.read_bytes()
    except OSError:
        if r.get('kind')==5 and r.get('bytes')==0 and r.get('sha256')=='sha256:'+'0'*64: continue
        raise SystemExit(name+' missing or unreadable')
    if len(b)!=r.get('bytes') or 'sha256:'+projection['source_digest'](r,b)!=r.get('sha256'):
        raise SystemExit(name+' differs')
`
