package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/strictjson"
	"tetra_language/internal/surface2frame"
	"tetra_language/internal/surface2golden"
	"tetra_language/internal/surface2performance"
	"tetra_language/tools/validators/surface"
	"tetra_language/tools/validators/surfaceinspector"
	"time"
)

type surfaceDevReport struct {
	Schema                 string                            `json:"schema"`
	Model                  string                            `json:"model"`
	ReleaseScope           string                            `json:"release_scope"`
	Command                string                            `json:"command"`
	Source                 string                            `json:"source"`
	Target                 string                            `json:"target"`
	Mode                   string                            `json:"mode"`
	ReloadSemantics        string                            `json:"reload_semantics"`
	ProcessRestartRequired bool                              `json:"process_restart_required"`
	HotReloadClaim         bool                              `json:"hot_reload_claim"`
	Watch                  bool                              `json:"watch"`
	SupportedTargets       []string                          `json:"supported_targets"`
	Steps                  []surfaceDevStep                  `json:"steps"`
	SourceDiagnostics      []surfaceDevDiagnostic            `json:"source_diagnostics"`
	MorphToPixels          *surface.MorphToPixelsChainReport `json:"morph_to_pixels,omitempty"`
	NegativeGuards         surfaceDevGuards                  `json:"negative_guards"`
	Pass                   bool                              `json:"pass"`
}

type surfaceDevStep struct {
	Name            string           `json:"name"`
	Kind            string           `json:"kind"`
	ChangedPath     string           `json:"changed_path"`
	OutputPath      string           `json:"output_path"`
	DurationMS      int64            `json:"duration_ms"`
	CompiledModules []string         `json:"compiled_modules"`
	CacheHits       []string         `json:"cache_hits"`
	PhaseDurations  map[string]int64 `json:"phase_durations_ms,omitempty"`
	StateSlots      int              `json:"state_slots,omitempty"`
	StateSchema     string           `json:"state_schema_sha256,omitempty"`
	Pass            bool             `json:"pass"`
	Error           string           `json:"error,omitempty"`
}

type surfaceDevDiagnostic struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Pass     bool   `json:"pass"`
}

type surfaceDevGuards struct {
	NoHotReloadClaim                   bool `json:"no_hot_reload_claim"`
	FullRestartDocumentedAsFastRebuild bool `json:"full_restart_documented_as_fast_rebuild"`
	NoElectronDevServer                bool `json:"no_electron_dev_server"`
	NoReactFastRefresh                 bool `json:"no_react_fast_refresh"`
	NoDOMHotReload                     bool `json:"no_dom_hot_reload"`
}

type surfaceDevChange struct {
	kind string
	path string
}

func (cli cliInvocation) runSurface(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		printSurfaceUsage(stderr)
		return 2
	}
	if isHelpArgs(args) {
		printSurfaceUsage(stdout)
		return 0
	}
	switch args[0] {
	case "check":
		return cli.runCheck(args[1:], stdout, stderr)
	case "run":
		return cli.runSurfaceRun(args[1:], stdout, stderr)
	case "dev":
		return runSurfaceDev(args[1:], stdout, stderr)
	case "inspect":
		return runSurfaceInspectCommand(args[1:], stdout, stderr)
	case "migrate":
		return runSurfaceMigrate(args[1:], stdout, stderr)
	case "provenance":
		return runSurfaceProvenance(args[1:], stdout, stderr)
	case "golden":
		return surface2golden.Run(args[1:], stdout, stderr)
	case "measure":
		return surface2performance.Run(args[1:], stdout, stderr)
	case "compile-svg":
		return runSurfaceCompileSVG(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown surface command %q\n", args[0])
		printSurfaceUsage(stderr)
		return 2
	}
}

func printSurfaceUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: tetra surface <check|run|dev|inspect|migrate|provenance|golden|measure|compile-svg> [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  check  run Surface-related semantic checks")
	fmt.Fprintln(w, "  run    run a native Surface app through the Wayland host")
	fmt.Fprintln(w, "  dev    run the scoped Surface fast rebuild developer loop")
	fmt.Fprintln(w, "  inspect  build a Surface inspector snapshot from a runtime report")
	fmt.Fprintln(w, "  migrate  audit source for Surface v1 authoring that must be migrated")
	fmt.Fprintln(w, "  provenance  bind canonical source-to-frame SHA-256 evidence")
	fmt.Fprintln(w, "  golden  capture, approve, or compare immutable canonical visual bundles")
	fmt.Fprintln(w, "  measure  collect raw PID/executable-bound Linux performance samples")
	fmt.Fprintln(w, "  compile-svg  compile safe static SVG geometry to a PathBlob")
}

type surfaceMigrationDiagnostic struct {
	Path    string
	Line    int
	Column  int
	Code    string
	Message string
}

type surfaceMigrationPattern struct {
	Needle  string
	Code    string
	Message string
}

var surfaceMigrationPatterns = []surfaceMigrationPattern{
	{Needle: "import lib.core.block", Code: "surface.migrate.block_v1", Message: "replace Block v1 authoring with canonical scene and Morph 2 recipes"},
	{Needle: "LegacyBlock", Code: "surface.migrate.block_v1", Message: "replace LegacyBlock with scene.NodeRef"},
	{Needle: "morph.Capsule", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 Capsule with typed Morph 2 TokenTable"},
	{Needle: "morph.capsule_", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 Capsule helpers with typed Morph 2 tokens"},
	{Needle: "morph.expand_", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 expansion with morph.recipe_draft"},
	{Needle: "RecipeExpansion", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 RecipeExpansion with morph.recipe_draft"},
	{Needle: "ComponentTree", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree with ResolvedScene"},
	{Needle: "component_tree_", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree helpers with ResolvedScene"},
	{Needle: "import lib.core.component", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree with ResolvedScene"},
	{Needle: "import lib.core.draw", Code: "surface.migrate.manual_framebuffer", Message: "replace manual drawing with canonical scene paint records"},
	{Needle: "present_rgba", Code: "surface.migrate.manual_framebuffer", Message: "remove manual framebuffer presentation and commit a canonical scene"},
	{Needle: "present_bgra", Code: "surface.migrate.manual_framebuffer", Message: "remove manual framebuffer presentation and commit a canonical scene"},
	{Needle: "drawRect", Code: "surface.migrate.manual_framebuffer", Message: "replace manual drawing with canonical scene paint records"},
	{Needle: "surface.legacy", Code: "surface.migrate.surface_legacy", Message: "surface.legacy is unavailable to Surface 2 applications"},
	{Needle: "lib.core.widgets", Code: "surface.migrate.widgets_v1", Message: "replace compatibility widgets with Morph 2 recipes"},
	{Needle: "\"command-palette\"", Code: "surface.migrate.template_v1", Message: "replace old template name with minimal, dashboard, settings, or studio"},
	{Needle: "\"editor-shell\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"studio-shell\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"multi-window\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"web-canvas\"", Code: "surface.migrate.template_v1", Message: "replace old template name with minimal"},
}

func runSurfaceMigrate(args []string, stdout io.Writer, stderr io.Writer) int {
	fsFlags := flag.NewFlagSet("surface migrate", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	check := fsFlags.Bool("check", false, "audit without modifying source")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !*check || fsFlags.NArg() > 1 {
		fmt.Fprintln(stderr, "usage: tetra surface migrate --check [PATH]")
		return 2
	}
	root := "."
	if fsFlags.NArg() == 1 {
		root = fsFlags.Arg(0)
	}
	diagnostics, err := scanSurfaceMigration(root)
	if err != nil {
		fmt.Fprintf(stderr, "surface migration check: %v\n", err)
		return 1
	}
	if len(diagnostics) == 0 {
		fmt.Fprintln(stdout, "Surface 2 migration check: clean")
		return 0
	}
	for _, diagnostic := range diagnostics {
		fmt.Fprintf(stdout, "%s:%d:%d: %s: %s\n", diagnostic.Path, diagnostic.Line, diagnostic.Column, diagnostic.Code, diagnostic.Message)
	}
	fmt.Fprintf(stdout, "%d legacy Surface authoring issue(s) found\n", len(diagnostics))
	return 1
}

func scanSurfaceMigration(root string) ([]surfaceMigrationDiagnostic, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	base := root
	if !info.IsDir() {
		base = filepath.Dir(root)
	}
	var diagnostics []surfaceMigrationDiagnostic
	visit := func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		extension := strings.ToLower(filepath.Ext(path))
		if extension != ".tetra" && extension != ".t4" && extension != ".json" {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		relative, relErr := filepath.Rel(base, path)
		if relErr != nil {
			return relErr
		}
		diagnostics = append(diagnostics, surfaceMigrationDiagnosticsForSource(filepath.ToSlash(relative), string(raw))...)
		return nil
	}
	if info.IsDir() {
		err = filepath.WalkDir(root, visit)
	} else {
		entry, entryErr := os.ReadDir(base)
		if entryErr != nil {
			return nil, entryErr
		}
		for _, candidate := range entry {
			if candidate.Name() == filepath.Base(root) {
				err = visit(root, candidate, nil)
				break
			}
		}
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(diagnostics, func(i int, j int) bool {
		if diagnostics[i].Path != diagnostics[j].Path {
			return diagnostics[i].Path < diagnostics[j].Path
		}
		if diagnostics[i].Line != diagnostics[j].Line {
			return diagnostics[i].Line < diagnostics[j].Line
		}
		if diagnostics[i].Column != diagnostics[j].Column {
			return diagnostics[i].Column < diagnostics[j].Column
		}
		return diagnostics[i].Code < diagnostics[j].Code
	})
	return diagnostics, nil
}

func surfaceMigrationDiagnosticsForSource(path string, source string) []surfaceMigrationDiagnostic {
	lines := strings.Split(source, "\n")
	diagnostics := make([]surfaceMigrationDiagnostic, 0)
	for lineIndex, line := range lines {
		seenCodes := make(map[string]bool)
		for _, pattern := range surfaceMigrationPatterns {
			column := strings.Index(line, pattern.Needle)
			if column < 0 || seenCodes[pattern.Code] {
				continue
			}
			seenCodes[pattern.Code] = true
			diagnostics = append(diagnostics, surfaceMigrationDiagnostic{
				Path: path, Line: lineIndex + 1, Column: column + 1,
				Code: pattern.Code, Message: pattern.Message,
			})
		}
	}
	return diagnostics
}

type surfaceProvenanceReport struct {
	Schema             string `json:"schema"`
	SourceSHA256       string `json:"source_sha256"`
	BinarySHA256       string `json:"binary_sha256"`
	DependenciesSHA256 string `json:"dependency_manifest_sha256"`
	RuntimeTraceSHA256 string `json:"runtime_trace_sha256"`
	SceneSHA256        string `json:"scene_sha256"`
	DisplayListSHA256  string `json:"display_list_sha256"`
	FrameSHA256        string `json:"frame_sha256"`
	WindowID           int32  `json:"window_id"`
	Generation         int32  `json:"generation"`
	HostHashesMatch    bool   `json:"host_hashes_match"`
	Pass               bool   `json:"pass"`
}

func runSurfaceProvenance(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface provenance", flag.ContinueOnError)
	flags.SetOutput(stderr)
	sourcePath := flags.String("source", "", "exact Tetra source artifact")
	binaryPath := flags.String("binary", "", "exact packaged application binary")
	dependenciesPath := flags.String("dependencies", "", "pinned dependency manifest")
	tracePath := flags.String("trace", "", "runtime interaction trace")
	framePacketPath := flags.String("frame-packet", "", "canonical Surface 2 frame packet")
	hostPacketPath := flags.String("host-packet", "", "matching Host ABI v2 packet")
	framePath := flags.String("frame", "", "presented frame bytes")
	outPath := flags.String("out", "", "write provenance JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *sourcePath == "" || *binaryPath == "" || *dependenciesPath == "" ||
		*tracePath == "" || *framePacketPath == "" || *hostPacketPath == "" || *framePath == "" || *outPath == "" {
		fmt.Fprintln(stderr, "usage: tetra surface provenance --source FILE --binary FILE --dependencies FILE --trace FILE --frame-packet FILE --host-packet FILE --frame FILE --out FILE")
		return 2
	}
	read := func(label string, path string) ([]byte, bool) {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "read %s: %v\n", label, err)
			return nil, false
		}
		return raw, true
	}
	source, ok := read("source", *sourcePath)
	if !ok {
		return 1
	}
	binaryArtifact, ok := read("binary", *binaryPath)
	if !ok {
		return 1
	}
	dependencies, ok := read("dependency manifest", *dependenciesPath)
	if !ok {
		return 1
	}
	trace, ok := read("runtime trace", *tracePath)
	if !ok {
		return 1
	}
	framePacketRaw, ok := read("frame packet", *framePacketPath)
	if !ok {
		return 1
	}
	hostPacketRaw, ok := read("Host packet", *hostPacketPath)
	if !ok {
		return 1
	}
	frameRaw, ok := read("frame", *framePath)
	if !ok {
		return 1
	}
	framePacket, hostPacket, digests, err := surfaceProvenanceDigests(framePacketRaw, hostPacketRaw, frameRaw)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	hashesMatch := surfaceHostHashesMatch(hostPacket.Hashes, digests)
	if !hashesMatch {
		fmt.Fprintln(stderr, "Surface provenance Host hashes do not match canonical scene, DisplayList, and frame artifacts")
		return 1
	}
	report := surfaceProvenanceReport{
		Schema: "tetra.surface.provenance.v2", SourceSHA256: surfaceSHA256(source),
		BinarySHA256: surfaceSHA256(binaryArtifact), DependenciesSHA256: surfaceSHA256(dependencies),
		RuntimeTraceSHA256: surfaceSHA256(trace), SceneSHA256: hex.EncodeToString(digests[0][:]),
		DisplayListSHA256: hex.EncodeToString(digests[1][:]), FrameSHA256: hex.EncodeToString(digests[2][:]),
		WindowID: framePacket.WindowID, Generation: framePacket.Generation, HostHashesMatch: true, Pass: true,
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeSurfaceArtifactAtomic(*outPath, append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote canonical Surface 2 provenance to %s\n", *outPath)
	return 0
}

func surfaceProvenanceDigests(frameRaw []byte, hostRaw []byte, pixels []byte) (surface2frame.FramePacket, surface2frame.HostFramePacket, [3][32]byte, error) {
	framePacket, err := surface2frame.Decode(frameRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, err
	}
	hostPacket, err := surface2frame.DecodeHostPacket(hostRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, err
	}
	if framePacket.WindowID != hostPacket.WindowID || framePacket.Generation != hostPacket.Generation ||
		framePacket.Width26_6 != hostPacket.Width26_6 || framePacket.Height26_6 != hostPacket.Height26_6 || framePacket.Scale26_6 != hostPacket.Scale26_6 {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, errors.New("Surface provenance frame/Host identity mismatch")
	}
	sceneBytes := make([]byte, len(framePacket.Scene.Words)*4+len(framePacket.Scene.Text))
	for index, word := range framePacket.Scene.Words {
		binary.LittleEndian.PutUint32(sceneBytes[index*4:], uint32(word))
	}
	copy(sceneBytes[len(framePacket.Scene.Words)*4:], framePacket.Scene.Text)
	digests := [3][32]byte{sha256.Sum256(sceneBytes), sha256.Sum256(hostPacket.Sections[0]), sha256.Sum256(pixels)}
	return framePacket, hostPacket, digests, nil
}

func surfaceHostHashesMatch(words [3][8]int32, digests [3][32]byte) bool {
	for kind := 0; kind < 3; kind++ {
		for index := 0; index < 8; index++ {
			if words[kind][index] != int32(binary.LittleEndian.Uint32(digests[kind][index*4:])) {
				return false
			}
		}
	}
	return true
}

func surfaceSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func runSurfaceCompileSVG(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface compile-svg", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("out", "", "output .pathblob file")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || strings.TrimSpace(*outPath) == "" {
		fmt.Fprintln(stderr, "usage: tetra surface compile-svg --out FILE.pathblob INPUT.svg")
		return 2
	}
	inputPath := fs.Arg(0)
	source, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "read Surface SVG: %v\n", err)
		return 1
	}
	blob, err := compiler.CompileSurfaceSVGPathBlob(source)
	if err != nil {
		fmt.Fprintf(stderr, "compile Surface SVG: %v\n", err)
		return 1
	}
	if err := writeSurfaceArtifactAtomic(*outPath, blob); err != nil {
		fmt.Fprintf(stderr, "write Surface PathBlob: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "compiled Surface SVG PathBlob: %s -> %s (%d bytes)\n", inputPath, *outPath, len(blob))
	return 0
}

func writeSurfaceArtifactAtomic(path string, raw []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	committed := false
	defer func() {
		_ = temporary.Close()
		if !committed {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	committed = true
	return nil
}

func runSurfaceInspectCommand(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	framePacketPath := fs.String("frame-packet", "", "canonical Surface 2 frame packet")
	hostPacketPath := fs.String("host-packet", "", "matching Host ABI v2 packet with DisplayList and damage")
	legacyReportPath := fs.String("report", "", "removed v1 reconstructed-report input")
	outPath := fs.String("out", "", "write inspector snapshot JSON to this path; defaults to stdout")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "surface inspect does not accept positional arguments")
		return 2
	}
	if strings.TrimSpace(*legacyReportPath) != "" {
		fmt.Fprintln(stderr, "surface inspect --report was removed because reconstructed v1 reports are not canonical evidence; use --frame-packet")
		return 2
	}
	if *framePacketPath == "" {
		fmt.Fprintln(stderr, "--frame-packet is required")
		return 2
	}
	raw, err := os.ReadFile(*framePacketPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var hostRaw []byte
	if strings.TrimSpace(*hostPacketPath) != "" {
		hostRaw, err = os.ReadFile(*hostPacketPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	snapshot, err := surfaceinspector.CanonicalSnapshotFromPackets(raw, hostRaw, *framePacketPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	out, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	out = append(out, '\n')
	if *outPath == "" {
		if _, err := stdout.Write(out); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if err := writeSurfaceArtifactAtomic(*outPath, out); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote surface inspector snapshot to %s\n", *outPath)
	return 0
}

func (cli cliInvocation) runSurfaceRun(args []string, stdout io.Writer, stderr io.Writer) int {
	runArgs := []string{"--target", "linux-x64"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--host-report":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "surface run --host-report requires a value")
				return 2
			}
			fmt.Fprintln(stderr, "surface run --host-report was removed with the IPC v1 sidecar; use Surface 2 canonical provenance artifacts")
			return 2
		case strings.HasPrefix(arg, "--host-report="):
			fmt.Fprintln(stderr, "surface run --host-report was removed with the IPC v1 sidecar; use Surface 2 canonical provenance artifacts")
			return 2
		default:
			runArgs = append(runArgs, arg)
		}
	}
	return cli.runRun(runArgs, stdout, stderr)
}

func runSurfaceDev(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface dev", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sourceFlag := fs.String(
		"source",
		"",
		"Surface app source path; defaults to positional input or discovered project entry",
	)
	targetFlag := fs.String(
		"target",
		"",
		"target triple; current fast rebuild evidence is linux-x64",
	)
	outDirFlag := fs.String("out-dir", "", "directory for dev-loop build artifacts")
	reportPath := fs.String("report", "", "write tetra.surface.dev-workflow.v1 JSON report")
	morphRenderedBeautyReportPath := fs.String(
		"morph-rendered-beauty-report",
		"",
		"attach validated tetra.surface.morph-rendered-beauty.v1 evidence to the dev report",
	)
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	watch := fs.Bool(
		"watch",
		false,
		"reserve watch-mode metadata; current command records one fast rebuild loop",
	)
	listen := fs.String("listen", "127.0.0.1:0", "localhost address for wasm32-web watch mode")
	pollInterval := fs.Duration("poll-interval", 100*time.Millisecond, "bounded source polling interval for wasm32-web watch mode")
	var changeFlags multiFlag
	fs.Var(
		&changeFlags,
		"change-file",
		"changed Surface path as kind:path; repeat for token, recipe, and source",
	)
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	if fs.NArg() > 1 {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev accepts at most one input path",
		)
		return 2
	}
	source := strings.TrimSpace(*sourceFlag)
	if source != "" && fs.NArg() == 1 {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev accepts either --source or one positional input path, not both",
		)
		return 2
	}
	if source == "" && fs.NArg() == 1 {
		source = fs.Arg(0)
	}
	input, worldOpt, projectCtx, err := resolveCLIProjectInput(source)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	rawTarget := strings.TrimSpace(*targetFlag)
	if rawTarget == "" {
		rawTarget = projectDefaultTarget(projectCtx)
	}
	tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
	if !ok {
		return 2
	}
	if tgt.Triple != "linux-x64" && tgt.Triple != "wasm32-web" {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev supports linux-x64 fast rebuild and wasm32-web transactional generations",
		)
		return 2
	}
	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	targetLinkObjects, err := projectLinkObjects(projectCtx, tgt.Triple, nil)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	opt, err := buildOptions("exe", "auto", false, "", targetLinkObjects, *jobs)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 2
	}
	opt.ProjectRoot = worldOpt.Root
	opt.SourceRoots = worldOpt.SourceRoots
	opt.DependencyRoots = worldOpt.DependencyRoots
	opt.Capsule = worldOpt.Capsule

	outDir, cleanup, err := surfaceDevOutputDir(*outDirFlag)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	defer cleanup()

	report := newSurfaceDevReport(input, tgt, *watch)
	if strings.TrimSpace(*morphRenderedBeautyReportPath) != "" {
		chain, err := loadSurfaceDevMorphToPixelsChain(*morphRenderedBeautyReportPath, input)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		report.MorphToPixels = chain
	}
	changes, err := parseSurfaceDevChanges(changeFlags)
	if err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	if *watch && tgt.Triple == "wasm32-web" && len(changes) == 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runSurfaceWebDevWatch(ctx, input, outDir, *listen, *pollInterval, opt, *reportPath, stdout, stderr)
	}
	report.SourceDiagnostics = append(
		report.SourceDiagnostics,
		surfaceDevInfoDiagnostic("source", input),
	)
	for _, change := range changes {
		report.SourceDiagnostics = append(
			report.SourceDiagnostics,
			surfaceDevInfoDiagnostic(change.kind, change.path),
		)
	}

	var webDevSession *compiler.SurfaceWebDevBuildSession
	buildStep := func(name, kind, changedPath string) surfaceDevStep {
		if tgt.Triple != "wasm32-web" {
			return runSurfaceDevBuild(name, kind, changedPath, input, outDir, tgt, opt)
		}
		outputPath := filepath.Join(outDir, kind, "app"+tgt.ExeExt)
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return surfaceDevStep{Name: name, Kind: kind, ChangedPath: filepath.ToSlash(changedPath), OutputPath: filepath.ToSlash(outputPath), Error: err.Error()}
		}
		started := time.Now()
		var stats *compiler.BuildStats
		var buildErr error
		if webDevSession == nil {
			webDevSession, stats, buildErr = compiler.NewSurfaceWebDevBuildSession(input, outputPath, opt)
		} else {
			stats, buildErr = webDevSession.Rebuild(outputPath)
		}
		return surfaceDevStepFromStats(name, kind, changedPath, outputPath, time.Since(started).Milliseconds(), stats, buildErr)
	}

	initial := buildStep("initial build", "initial", "")
	report.Steps = append(report.Steps, initial)
	if !initial.Pass {
		report.Pass = false
		report.SourceDiagnostics = []surfaceDevDiagnostic{
			surfaceDevErrorDiagnostic(input, initial.Error),
		}
		writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
		writeDiagnostic(stderr, *diagnostics, errors.New(initial.Error))
		return 1
	}
	warm := buildStep("warm rebuild", "warm-cache", "")
	report.Steps = append(report.Steps, warm)
	if !warm.Pass {
		report.Pass = false
		report.SourceDiagnostics = []surfaceDevDiagnostic{
			surfaceDevErrorDiagnostic(input, warm.Error),
		}
		writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
		writeDiagnostic(stderr, *diagnostics, errors.New(warm.Error))
		return 1
	}

	restoreFns := make([]func(), 0, len(changes))
	for _, change := range changes {
		restore, err := appendSurfaceDevChange(change)
		if err != nil {
			report.Pass = false
			report.SourceDiagnostics = []surfaceDevDiagnostic{
				surfaceDevErrorDiagnostic(change.path, err.Error()),
			}
			writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		restoreFns = append(restoreFns, restore)
		step := buildStep(
			surfaceDevStepName(change.kind),
			change.kind+"-change",
			change.path,
		)
		report.Steps = append(report.Steps, step)
		if !step.Pass {
			report.Pass = false
			report.SourceDiagnostics = []surfaceDevDiagnostic{
				surfaceDevErrorDiagnostic(change.path, step.Error),
			}
			writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
			writeDiagnostic(stderr, *diagnostics, errors.New(step.Error))
			for i := len(restoreFns) - 1; i >= 0; i-- {
				restoreFns[i]()
			}
			return 1
		}
	}
	for i := len(restoreFns) - 1; i >= 0; i-- {
		restoreFns[i]()
	}

	report.Pass = surfaceDevReportPass(report)
	if err := writeSurfaceDevReportIfRequested(*reportPath, report, stderr); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if report.Pass {
		label := "Surface dev fast rebuild report"
		if tgt.Triple == "wasm32-web" {
			label = "Surface dev incremental generation report"
		}
		fmt.Fprintf(
			stdout,
			"%s: %s\n",
			label,
			defaultReportLabel(*reportPath),
		)
		return 0
	}
	writeDiagnostic(
		stderr,
		*diagnostics,
		errors.New(
			"surface dev fast rebuild report did not satisfy required token/recipe/source evidence",
		),
	)
	return 1
}

func newSurfaceDevReport(input string, tgt ctarget.Target, watch bool) surfaceDevReport {
	report := surfaceDevReport{
		Schema:                 "tetra.surface.dev-workflow.v1",
		Model:                  "surface-dev-workflow-v1",
		ReleaseScope:           "surface-v1-linux-web",
		Command:                "tetra surface dev",
		Source:                 filepath.ToSlash(input),
		Target:                 tgt.Triple,
		Mode:                   "fast-rebuild",
		ReloadSemantics:        "fast-rebuild",
		ProcessRestartRequired: true,
		HotReloadClaim:         false,
		Watch:                  watch,
		SupportedTargets:       []string{"headless", "linux-x64", "wasm32-web"},
		NegativeGuards: surfaceDevGuards{
			NoHotReloadClaim:                   true,
			FullRestartDocumentedAsFastRebuild: true,
			NoElectronDevServer:                true,
			NoReactFastRefresh:                 true,
			NoDOMHotReload:                     true,
		},
	}
	if tgt.Triple == "wasm32-web" {
		report.Schema = "tetra.surface.dev-workflow.v2"
		report.Model = "surface-2-web-incremental-generation"
		report.ReleaseScope = "surface-2-wasm32-web"
		report.Mode = "incremental-generation"
		report.ReloadSemantics = "candidate-first-frame-transaction"
		report.ProcessRestartRequired = false
		report.HotReloadClaim = false
		report.NegativeGuards.FullRestartDocumentedAsFastRebuild = false
	}
	return report
}

func runSurfaceWebDevWatch(
	ctx context.Context,
	input, outDir, listenAddress string,
	pollInterval time.Duration,
	opt compiler.BuildOptions,
	reportPath string,
	stdout, stderr io.Writer,
) int {
	if ctx == nil || pollInterval < 25*time.Millisecond || pollInterval > 5*time.Second {
		fmt.Fprintln(stderr, "surface dev web watch requires a 25ms..5s polling interval")
		return 2
	}
	host, _, err := net.SplitHostPort(listenAddress)
	if err != nil || host != "127.0.0.1" && host != "localhost" && host != "::1" {
		fmt.Fprintln(stderr, "surface dev web watch listens only on localhost")
		return 2
	}
	liveDir := filepath.Join(outDir, "live")
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	outputPath := filepath.Join(liveDir, "app.wasm")
	started := time.Now()
	session, stats, err := compiler.NewSurfaceWebDevBuildSession(input, outputPath, opt)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	initialStep := surfaceDevStepFromStats("initial build", "initial", "", outputPath, time.Since(started).Milliseconds(), stats, nil)
	page := `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Tetra Surface Dev</title><style>html,body,#tetra-surface-root{margin:0;width:100%;height:100%;overflow:hidden}canvas{outline:none}</style></head>
<body><main id="tetra-surface-root"></main><script type="module">
import { watchTetraDevGenerations } from "./app.mjs";
const root = document.getElementById("tetra-surface-root");
let watcher = null;
try {
  watcher = await watchTetraDevGenerations(new URL("./app.wasm-web-generation.json", import.meta.url), {
    surfaceRoot: root,
    onPresent: handle => { root.dataset.tetraLastPresent = String(handle); },
    onApplicationStep: status => { root.dataset.tetraLastStep = String(status); },
    diagnosticSink: reason => { root.dataset.tetraDiagnostic = String(reason); },
    onError: error => console.error("Tetra Surface reload rejected; previous generation remains active", error),
  });
  root.dataset.tetraReady = "true";
} catch (error) {
  root.dataset.tetraError = String(error && error.message || error);
  console.error("Tetra Surface startup failed", error);
}
addEventListener("beforeunload", () => { if (watcher) watcher.close(); }, { once: true });
</script></body></html>
`
	if err := os.WriteFile(filepath.Join(liveDir, "index.html"), []byte(page), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	listener, err := net.Listen("tcp", listenAddress)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer listener.Close()
	files := http.FileServer(http.Dir(liveDir))
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(response, request)
	})}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()
	report := newSurfaceDevReport(input, ctarget.Target{Triple: "wasm32-web"}, true)
	report.Mode = "live-hot-reload"
	report.HotReloadClaim = true
	report.NegativeGuards.NoHotReloadClaim = false
	report.Steps = []surfaceDevStep{initialStep}
	report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevInfoDiagnostic("source", input)}
	report.Pass = true
	if err := writeSurfaceDevReportIfRequested(reportPath, report, stderr); err != nil {
		_ = server.Close()
		return 1
	}
	fmt.Fprintf(stdout, "Surface dev live URL: http://%s/\n", listener.Addr().String())
	watchFiles, err := surfaceWebWatchFiles(input, opt)
	if err != nil {
		_ = server.Close()
		fmt.Fprintln(stderr, err)
		return 1
	}
	fingerprint, err := surfaceWebWatchFingerprint(watchFiles)
	if err != nil {
		_ = server.Close()
		fmt.Fprintln(stderr, err)
		return 1
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = server.Shutdown(shutdownCtx)
			cancel()
			return 0
		case serveErr := <-serverErrors:
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				fmt.Fprintln(stderr, serveErr)
				return 1
			}
			return 0
		case <-ticker.C:
			next, scanErr := surfaceWebWatchFingerprint(watchFiles)
			if scanErr != nil {
				fmt.Fprintf(stderr, "surface dev watch scan failed: %v\n", scanErr)
				continue
			}
			if next == fingerprint {
				continue
			}
			buildStarted := time.Now()
			nextStats, buildErr := session.Rebuild(outputPath)
			if buildErr != nil {
				fingerprint = next
				step := surfaceDevStepFromStats("watch rebuild rejected", "watch-change", input, outputPath, time.Since(buildStarted).Milliseconds(), nextStats, buildErr)
				report.Steps = append(report.Steps, step)
				report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevErrorDiagnostic(input, buildErr.Error())}
				report.Pass = false
				_ = writeSurfaceDevReportIfRequested(reportPath, report, stderr)
				fmt.Fprintf(stderr, "surface dev rebuild rejected; previous generation remains active: %v\n", buildErr)
				continue
			}
			fingerprint = next
			step := surfaceDevStepFromStats("watch rebuild", "watch-change", input, outputPath, time.Since(buildStarted).Milliseconds(), nextStats, nil)
			report.Steps = append(report.Steps, step)
			report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevInfoDiagnostic("source", input)}
			report.Pass = true
			_ = writeSurfaceDevReportIfRequested(reportPath, report, stderr)
			fmt.Fprintf(stdout, "Surface dev generation committed in %dms\n", step.DurationMS)
		}
	}
}

func surfaceWebWatchFiles(input string, opt compiler.BuildOptions) ([]string, error) {
	world, err := compiler.LoadWorldOpt(input, compiler.WorldOptions{
		Root: opt.ProjectRoot, SourceRoots: opt.SourceRoots, DependencyRoots: opt.DependencyRoots,
		Capsule: opt.Capsule,
	})
	if err != nil {
		return nil, err
	}
	if len(world.Files) == 0 || len(world.Files) > 4096 {
		return nil, fmt.Errorf("surface dev watch module closure must contain 1..4096 files")
	}
	seen := make(map[string]bool, len(world.Files))
	files := make([]string, 0, len(world.Files))
	for _, file := range world.Files {
		if file == nil || strings.TrimSpace(file.Path) == "" {
			return nil, fmt.Errorf("surface dev watch module closure contains a source without a path")
		}
		path, absErr := filepath.Abs(file.Path)
		if absErr != nil {
			return nil, absErr
		}
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files, nil
}

func surfaceWebWatchFingerprint(files []string) ([32]byte, error) {
	var zero [32]byte
	hash := sha256.New()
	if len(files) == 0 || len(files) > 4096 {
		return zero, fmt.Errorf("surface dev watch module closure must contain 1..4096 files")
	}
	for _, path := range files {
		_, _ = hash.Write([]byte(filepath.ToSlash(path)))
		_, _ = hash.Write([]byte{0})
		raw, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				_, _ = hash.Write([]byte("missing"))
				_, _ = hash.Write([]byte{0})
				continue
			}
			return zero, err
		}
		_, _ = hash.Write(raw)
		_, _ = hash.Write([]byte{0})
	}
	copy(zero[:], hash.Sum(nil))
	return zero, nil
}

func surfaceDevOutputDir(raw string) (string, func(), error) {
	if strings.TrimSpace(raw) != "" {
		if err := os.MkdirAll(raw, 0o755); err != nil {
			return "", func() {}, err
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", func() {}, err
		}
		return abs, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "tetra-surface-dev-*")
	if err != nil {
		return "", func() {}, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

func parseSurfaceDevChanges(values []string) ([]surfaceDevChange, error) {
	changes := make([]surfaceDevChange, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		kind, path, ok := strings.Cut(raw, ":")
		if !ok {
			return nil, fmt.Errorf("surface dev --change-file must use kind:path")
		}
		kind = strings.TrimSpace(kind)
		path = strings.TrimSpace(path)
		switch kind {
		case "token", "recipe", "source", "block", "morph":
		default:
			return nil, fmt.Errorf("surface dev --change-file kind %q is unsupported", kind)
		}
		if path == "" {
			return nil, fmt.Errorf("surface dev --change-file path is required")
		}
		if seen[kind] {
			return nil, fmt.Errorf("surface dev --change-file duplicate kind %q", kind)
		}
		seen[kind] = true
		changes = append(changes, surfaceDevChange{kind: kind, path: path})
	}
	sort.Slice(changes, func(i, j int) bool {
		order := map[string]int{"token": 0, "recipe": 1, "source": 2, "block": 3, "morph": 4}
		return order[changes[i].kind] < order[changes[j].kind]
	})
	return changes, nil
}

func runSurfaceDevBuild(
	name string,
	kind string,
	changedPath string,
	input string,
	outDir string,
	tgt ctarget.Target,
	opt compiler.BuildOptions,
) surfaceDevStep {
	outputPath := filepath.Join(outDir, kind, "app"+tgt.ExeExt)
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return surfaceDevStep{
			Name:        name,
			Kind:        kind,
			ChangedPath: filepath.ToSlash(changedPath),
			OutputPath:  filepath.ToSlash(outputPath),
			Pass:        false,
			Error:       err.Error(),
		}
	}
	start := time.Now()
	stats, err := compiler.BuildFileWithStatsOpt(input, outputPath, tgt.Triple, opt)
	duration := time.Since(start).Milliseconds()
	return surfaceDevStepFromStats(name, kind, changedPath, outputPath, duration, stats, err)
}

func surfaceDevStepFromStats(name, kind, changedPath, outputPath string, duration int64, stats *compiler.BuildStats, err error) surfaceDevStep {
	step := surfaceDevStep{
		Name:        name,
		Kind:        kind,
		ChangedPath: filepath.ToSlash(changedPath),
		OutputPath:  filepath.ToSlash(outputPath),
		DurationMS:  duration,
		Pass:        err == nil,
	}
	if stats != nil {
		step.CompiledModules = append([]string(nil), stats.CompiledModules...)
		step.CacheHits = append([]string(nil), stats.CacheHits...)
		sort.Strings(step.CompiledModules)
		sort.Strings(step.CacheHits)
		step.StateSlots = stats.SurfaceStateSlots
		step.StateSchema = stats.SurfaceStateSchemaSHA256
		if len(stats.PhaseDurationsMS) > 0 {
			step.PhaseDurations = make(map[string]int64, len(stats.PhaseDurationsMS))
			for phase, elapsed := range stats.PhaseDurationsMS {
				step.PhaseDurations[phase] = elapsed
			}
		}
	}
	if err != nil {
		step.Error = err.Error()
	}
	return step
}

func appendSurfaceDevChange(change surfaceDevChange) (func(), error) {
	raw, err := os.ReadFile(change.path)
	if err != nil {
		return func() {}, err
	}
	next := append([]byte(nil), raw...)
	next = append(
		next,
		[]byte(
			fmt.Sprintf(
				"\n// tetra surface dev %s fast-rebuild change %d\n",
				change.kind,
				time.Now().UnixNano(),
			),
		)...)
	if err := os.WriteFile(change.path, next, 0o644); err != nil {
		return func() {}, err
	}
	return func() { _ = os.WriteFile(change.path, raw, 0o644) }, nil
}

func surfaceDevInfoDiagnostic(kind string, path string) surfaceDevDiagnostic {
	if kind == "" {
		kind = classifySurfaceDevPath(path, nil)
	}
	codeKind := strings.ToUpper(strings.ReplaceAll(kind, "-", "_"))
	return surfaceDevDiagnostic{
		Kind:     kind,
		Path:     filepath.ToSlash(path),
		Line:     1,
		Column:   1,
		Code:     "SURFACE_DEV_" + codeKind + "_PATH",
		Message:  kind + " file participates in Surface fast rebuild",
		Severity: "info",
		Pass:     true,
	}
}

func surfaceDevErrorDiagnostic(path string, message string) surfaceDevDiagnostic {
	diag := compiler.DiagnosticFromError(errors.New(message))
	kind := classifySurfaceDevPath(path, nil)
	line := diag.Line
	column := diag.Column
	if line <= 0 {
		line = 1
	}
	if column <= 0 {
		column = 1
	}
	diagPath := diag.File
	if diagPath == "" {
		diagPath = path
	}
	return surfaceDevDiagnostic{
		Kind:     kind,
		Path:     filepath.ToSlash(diagPath),
		Line:     line,
		Column:   column,
		Code:     diag.Code,
		Message:  diag.Message,
		Severity: "error",
		Pass:     false,
	}
}

func classifySurfaceDevPath(path string, content []byte) string {
	lower := strings.ToLower(filepath.ToSlash(path))
	if len(content) == 0 {
		if raw, err := os.ReadFile(path); err == nil {
			content = raw
		}
	}
	text := strings.ToLower(string(content))
	switch {
	case strings.Contains(lower, "token") || strings.Contains(text, "token"):
		return "token"
	case strings.Contains(lower, "recipe") || strings.Contains(text, "recipe"):
		return "recipe"
	case strings.Contains(lower, "morph") || strings.Contains(text, "morph"):
		return "morph"
	case strings.Contains(lower, "block") || strings.Contains(text, "block"):
		return "block"
	default:
		return "source"
	}
}

func surfaceDevStepName(kind string) string {
	switch kind {
	case "token":
		return "token rebuild"
	case "recipe":
		return "recipe rebuild"
	case "source":
		return "source rebuild"
	case "block":
		return "block rebuild"
	case "morph":
		return "morph rebuild"
	default:
		return kind + " rebuild"
	}
}

func surfaceDevReportPass(report surfaceDevReport) bool {
	kinds := map[string]surfaceDevStep{}
	for _, step := range report.Steps {
		if !step.Pass {
			return false
		}
		kinds[step.Kind] = step
	}
	warm, ok := kinds["warm-cache"]
	if !ok || len(warm.CompiledModules) != 0 || len(warm.CacheHits) == 0 {
		return false
	}
	changeCount := 0
	for kind := range kinds {
		if strings.HasSuffix(kind, "-change") {
			changeCount++
		}
	}
	if changeCount == 0 {
		return len(report.SourceDiagnostics) == 1 && report.SourceDiagnostics[0].Pass &&
			report.SourceDiagnostics[0].Kind == "source"
	}
	for _, kind := range []string{"initial", "token-change", "recipe-change", "source-change"} {
		step, ok := kinds[kind]
		if !ok {
			return false
		}
		if kind != "initial" && len(step.CompiledModules) == 0 {
			verifiedReuse := report.Target == "wasm32-web" && len(step.CacheHits) > 0 &&
				(step.PhaseDurations["incremental_patch"] >= 0 &&
					(step.PhaseDurations["incremental_parse"] > 0 || step.PhaseDurations["publish"] > 0))
			if !verifiedReuse {
				return false
			}
		}
	}
	diagKinds := map[string]bool{}
	for _, diag := range report.SourceDiagnostics {
		diagKinds[diag.Kind] = diag.Pass
	}
	if report.MorphToPixels != nil && !report.MorphToPixels.Pass {
		return false
	}
	return diagKinds["token"] && diagKinds["recipe"] && diagKinds["source"]
}

func loadSurfaceDevMorphToPixelsChain(
	path string,
	expectedSource string,
) (*surface.MorphToPixelsChainReport, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Morph rendered beauty report %s: %w", path, err)
	}
	if err := surface.ValidateMorphRenderedBeautyReport(raw); err != nil {
		return nil, fmt.Errorf("validate Morph rendered beauty report %s: %w", path, err)
	}
	var report surface.MorphRenderedBeautyReport
	if err := strictjson.DecodeExtensible(raw, &report, strictjson.DefaultLimits()); err != nil {
		return nil, fmt.Errorf("decode Morph rendered beauty report %s: %w", path, err)
	}
	chain := surface.MorphToPixelsChainFromRenderedBeauty(filepath.ToSlash(path), report)
	if err := surface.ValidateMorphToPixelsChainReport(chain, expectedSource); err != nil {
		return nil, fmt.Errorf("validate Morph-to-pixels dev evidence %s: %w", path, err)
	}
	return &chain, nil
}

func writeSurfaceDevReportIfRequested(
	path string,
	report surfaceDevReport,
	stderr io.Writer,
) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := writeJSON(path, report); err != nil {
		fmt.Fprintf(stderr, "surface dev report write failed: %v\n", err)
		return err
	}
	return nil
}

func defaultReportLabel(path string) string {
	if strings.TrimSpace(path) == "" {
		return "(not written)"
	}
	return path
}
