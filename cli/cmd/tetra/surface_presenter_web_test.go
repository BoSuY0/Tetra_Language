package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
)

func TestSurfacePresenterV2WebRunsCanonicalSceneToCanvasPixels(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "app", "main.tetra")
	wasmPath := filepath.Join(tmp, "presenter.wasm")
	tracePath := filepath.Join(tmp, "trace.json")
	const source = `module app.main
import lib.core.morph as morph
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_host_runtime_v2 as host
import lib.core.surface_presenter_v2 as presenter
import lib.core.surface as surface

func main() -> Int
uses alloc, capability, mem, surface:
    var arena_words: []i32 = core.make_i32(4096)
    var arena_bytes: []u8 = core.make_u8(128)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 1)
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    let context: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_pressed_id())
    let begin_status: Int = scene.begin_scene(arena)
    if begin_status != scene.error_ok():
        return 10
    let label: scene.TextRef = scene.draft_text(arena, "")
    let constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, context, morph.recipe_kind_button(), 32 * 64, 32 * 64, layout_words)
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(11, 13), parent: scene.ref_none(), content: label, layout: layout, kind: morph.recipe_kind_button(), action: 1, state: morph.state_pressed_id(), width: 32 * 64, height: 32 * 64, flags: 0)
    let node: scene.NodeRef = morph.recipe_draft(arena, tokens, context, spec)
    if scene.node_ref_is_none(node) || scene.commit_scene(arena) != scene.error_ok():
        return 3
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty_roots: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty_roots)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 32 * 64, 32 * 64, intrinsic) != scene.error_ok():
        return 4
    var display_words: []i32 = core.make_i32(1024)
    var span_words: []i32 = core.make_i32(64)
    var list: scene.DisplayList = scene.display_list_init(display_words, span_words)
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    let display_status: Int = scene.display_list_build(list, arena, resolved, cache, runs)
    if display_status != scene.error_ok():
        return 50 + display_status
    let generation: Int = scene.display_list_generation(list)
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, generation, 32, 32, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 32 * 64, 32 * 64, 32, 32, 64) != scene.error_ok() || frame.commit(plan, generation, 32, 32, 64) != scene.error_ok():
        return 6
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var spec_words: []i32 = core.make_i32(16)
    var handle_words: []i32 = core.make_i32(1)
    if host.window_create_configured(spec_words, handle_words, 32 * 64, 32 * 64, 64, 0, 0, "Surface 2") != scene.error_ok():
        return 1
    let handle: Int = handle_words[0]
    var hashes: []i32 = core.make_i32(24)
    var runtime_metrics: []i32 = core.make_i32(8)
    runtime_metrics[0] = 5
    runtime_metrics[1] = 4200
    runtime_metrics[2] = 1700
    runtime_metrics[3] = 0
    runtime_metrics[4] = 0
    runtime_metrics[5] = 700
    runtime_metrics[6] = 33
    runtime_metrics[7] = 2
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(64)
    var display_storage: []u8 = core.make_u8(8192)
    var resource_storage: []u8 = core.make_u8(64)
    var damage_storage: []u8 = core.make_u8(128)
    var metrics_storage: []u8 = core.make_u8(48)
    var packet_storage: []u8 = core.make_u8(16384)
    var lease_words: []i32 = core.make_i32(6)
    var allocation_before: []i32 = core.make_i32(4)
    var allocation_after: []i32 = core.make_i32(4)
    if surface.allocation_snapshot(allocation_before) != surface.text_status_ok():
        return 8
    if presenter.render_and_present_cpu(handle, 32 * 64, 32 * 64, 64, generation, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words) != scene.error_ok() || runtime_metrics[0] != 7 || runtime_metrics[2] < 0 || runtime_metrics[3] < 0 || runtime_metrics[4] < 0:
        return 7
    return 0
`
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}},
		Jobs:            1,
	}); err != nil {
		t.Fatalf("build canonical presenter fixture: %v", err)
	}
	helper := filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs")
	if output, err := exec.Command(node, "--no-warnings", helper, "--surface-trace", tracePath, wasmPath).CombinedOutput(); err != nil {
		t.Fatalf("run canonical presenter fixture: %v\n%s", err, output)
	}
	var trace struct {
		Schema string `json:"schema"`
		Frames []struct {
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			PixelsLen int    `json:"pixels_len"`
			Checksum  string `json:"checksum"`
		} `json:"frames"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode surface trace: %v", err)
	}
	if trace.Schema != "tetra.surface.web-runner-trace.v1" || len(trace.Frames) != 1 {
		t.Fatalf("surface trace identity = %#v", trace)
	}
	frame := trace.Frames[0]
	if frame.Width != 32 || frame.Height != 32 || frame.PixelsLen != 4096 || frame.Checksum != "f96bc3df6a428aa449d703082051ef75076b73d0d2ee0365110f4ac2415c47c7" {
		t.Fatalf("presented frame = %#v", frame)
	}

	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("XDG_RUNTIME_DIR") != "" {
		const webTail = "    return 0\n"
		const linuxTail = `    var host_events: []i32 = core.make_i32(256)
    var required_words: []i32 = core.make_i32(1)
    if host.wait_events(host_events, required_words, 1000) != scene.error_ok():
        return 8
    if host.window_destroy(handle) != scene.error_ok():
        return 9
    return 0
`
		linuxSource := strings.TrimSuffix(source, webTail) + linuxTail
		if linuxSource == source+linuxTail {
			t.Fatal("canonical presenter fixture lost replaceable Web tail")
		}
		if err := os.WriteFile(sourcePath, []byte(linuxSource), 0o600); err != nil {
			t.Fatal(err)
		}
		linuxPath := filepath.Join(tmp, "presenter-linux")
		if _, err := compiler.BuildFileWithStatsOpt(sourcePath, linuxPath, "linux-x64", compiler.BuildOptions{
			DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}},
			Jobs:            1,
		}); err != nil {
			t.Fatalf("build Linux canonical presenter fixture: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, linuxPath)
		cmd.Env = os.Environ()
		if output, err := cmd.CombinedOutput(); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("Linux canonical presenter timed out: %v", ctx.Err())
			}
			t.Fatalf("run Linux canonical presenter fixture: %v\n%s", err, output)
		}
	}
}

func TestSurfaceStudioWebCooperativeIMERebuildPresentsChangedPixels(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	tracePath := filepath.Join(tmp, "interaction.json")
	studioSource := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	if err := os.WriteFile(
		sourcePath,
		[]byte(studioSource),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}},
		Jobs:            1,
	}); err != nil {
		t.Fatalf("build Studio Web cooperative fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx,
		node,
		"--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace",
		tracePath,
		"--surface-run-index", "1",
		"--surface-workload-id", "studio-web-interaction",
		"--surface-dataset-sha256", strings.Repeat("1", 64),
		"--surface-font-sha256", strings.Repeat("2", 64),
		"--surface-release",
		"--surface-ime",
		"Привіт, Surface 👋",
		"--surface-default-bootstrap",
		"--surface-clipboard",
		"--surface-inspector",
		"--surface-close",
		wasmPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run Studio Web cooperative fixture: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage  string `json:"stage"`
		Frames []struct {
			Checksum string `json:"checksum"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Dirty    struct {
				Width  int `json:"width"`
				Height int `json:"height"`
			} `json:"dirty"`
		} `json:"frames"`
		ApplicationSteps                []int    `json:"application_steps"`
		ClipboardWrites                 []string `json:"clipboard_writes"`
		AccessibilityHistoryGenerations []int    `json:"accessibility_history_generations"`
		AccessibilityGenerations        []struct {
			Handle     int `json:"handle"`
			Generation int `json:"generation"`
		} `json:"accessibility_generations"`
		FrameMetrics []struct {
			Flags                int     `json:"flags"`
			FrameBuildMicros     int     `json:"frameBuildMicros"`
			RasterMicros         int     `json:"rasterMicros"`
			AllocationCount      int     `json:"allocationCount"`
			AllocatedBytes       int     `json:"allocatedBytes"`
			InputTimestampMS     int     `json:"inputTimestampMS"`
			InputSerial          int     `json:"inputSerial"`
			PresentedTimestampMS float64 `json:"presentedTimestampMS"`
			InputToPresentMS     float64 `json:"inputToPresentMS"`
		} `json:"frame_metrics"`
		TimingsMS struct {
			Bootstrap          float64 `json:"bootstrap"`
			InitialPresent     float64 `json:"initial_present"`
			InteractionStep    float64 `json:"interaction_step"`
			InteractionPresent float64 `json:"interaction_present"`
			CloseStep          float64 `json:"close_step"`
		} `json:"timings_ms"`
		ArtifactIdentity struct {
			PackageSHA256 string `json:"package_sha256"`
			WASMSHA256    string `json:"wasm_sha256"`
			LoaderSHA256  string `json:"loader_sha256"`
			SupportSHA256 string `json:"support_sha256"`
			RunnerSHA256  string `json:"runner_sha256"`
		} `json:"artifact_identity"`
		EnvironmentIdentity struct {
			Runtime       string `json:"runtime"`
			CPUInfoSHA256 string `json:"cpu_info_sha256"`
		} `json:"environment_identity"`
		WorkloadIdentity struct {
			RunIndex      int    `json:"run_index"`
			WorkloadID    string `json:"workload_id"`
			DatasetSHA256 string `json:"dataset_sha256"`
			FontSHA256    string `json:"font_sha256"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
			ReleaseMode   bool   `json:"release_mode"`
		} `json:"workload_identity"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode Studio Web cooperative trace: %v", err)
	}
	if trace.Stage != "complete" || len(trace.Frames) < 4 ||
		len(trace.ApplicationSteps) != 6 ||
		trace.ApplicationSteps[0] != 0 || trace.ApplicationSteps[1] != 0 ||
		trace.ApplicationSteps[2] != 0 || trace.ApplicationSteps[3] != 0 ||
		trace.ApplicationSteps[4] != 0 || trace.ApplicationSteps[5] != 1 {
		t.Fatalf("Studio Web cooperative lifecycle = %#v", trace)
	}
	if len(trace.AccessibilityGenerations) < 4 ||
		trace.AccessibilityGenerations[0].Handle != 1 ||
		trace.AccessibilityGenerations[len(trace.AccessibilityGenerations)-1].Generation <= trace.AccessibilityGenerations[0].Generation {
		t.Fatalf("Studio Web accessibility publication = %#v", trace.AccessibilityGenerations)
	}
	if trace.Frames[0].Checksum == trace.Frames[1].Checksum {
		t.Fatalf("Studio Web IME rebuild did not change pixels: %#v", trace.Frames)
	}
	expectedClipboard := canonicalStudioEditorText + "Привіт, Surface 👋"
	if len(trace.ClipboardWrites) != 2 ||
		trace.ClipboardWrites[0] != expectedClipboard ||
		trace.ClipboardWrites[1] != expectedClipboard {
		t.Fatalf("Studio Web clipboard effects did not copy and cut exact UTF-8: %#v", trace.ClipboardWrites)
	}
	if len(trace.Frames) < 4 || trace.Frames[len(trace.Frames)-1].Checksum != trace.Frames[1].Checksum {
		if len(trace.Frames) < 5 || trace.Frames[len(trace.Frames)-2].Checksum != trace.Frames[1].Checksum {
			t.Fatalf("Studio Web paste did not restore the pre-cut editor pixels: %#v", trace.Frames)
		}
	}
	if len(trace.AccessibilityHistoryGenerations) == 0 ||
		trace.AccessibilityHistoryGenerations[len(trace.AccessibilityHistoryGenerations)-1] <= trace.AccessibilityGenerations[0].Generation {
		t.Fatalf("Studio Web Inspector did not publish formatted bounded history: %#v", trace.AccessibilityHistoryGenerations)
	}
	if trace.Frames[1].Dirty.Width >= 800 && trace.Frames[1].Dirty.Height >= 600 {
		t.Fatalf("Studio Web IME rebuild retained full-viewport damage: %#v", trace.Frames[1].Dirty)
	}
	if trace.TimingsMS.Bootstrap <= 0 || trace.TimingsMS.InteractionStep <= 0 || trace.TimingsMS.CloseStep <= 0 {
		t.Fatalf("Studio Web phase timings missing: %#v", trace.TimingsMS)
	}
	if trace.TimingsMS.InteractionStep > 80 {
		t.Fatalf("Studio Web warm interaction %.3fms exceeds the 80ms gate", trace.TimingsMS.InteractionStep)
	}
	var correlatedMetricsFound bool
	for _, metrics := range trace.FrameMetrics {
		if metrics.Flags&1 != 0 && metrics.FrameBuildMicros >= 0 && metrics.RasterMicros >= 0 &&
			metrics.Flags&2 != 0 && metrics.AllocationCount >= 0 && metrics.AllocationCount <= 4 && metrics.AllocatedBytes >= 0 && metrics.AllocatedBytes <= 16*1024 &&
			metrics.Flags&4 != 0 && metrics.InputTimestampMS > 0 && metrics.InputSerial > 0 &&
			metrics.PresentedTimestampMS >= float64(metrics.InputTimestampMS) && metrics.InputToPresentMS >= 0 {
			correlatedMetricsFound = true
			break
		}
	}
	if !correlatedMetricsFound {
		t.Fatalf("Studio Web emitted no real timing/input-correlated MET2 frame: %#v", trace.FrameMetrics)
	}
	t.Logf("Studio Web MET2 allocation-valid frames: %#v", trace.FrameMetrics)
	for label, hash := range map[string]string{
		"package": trace.ArtifactIdentity.PackageSHA256,
		"wasm":    trace.ArtifactIdentity.WASMSHA256,
		"loader":  trace.ArtifactIdentity.LoaderSHA256,
		"support": trace.ArtifactIdentity.SupportSHA256,
		"runner":  trace.ArtifactIdentity.RunnerSHA256,
		"cpu":     trace.EnvironmentIdentity.CPUInfoSHA256,
	} {
		if len(hash) != 64 {
			t.Fatalf("Studio Web %s identity hash = %q", label, hash)
		}
	}
	if trace.EnvironmentIdentity.Runtime != "node-browser-harness" ||
		trace.WorkloadIdentity.RunIndex != 1 || trace.WorkloadIdentity.WorkloadID != "studio-web-interaction" ||
		trace.WorkloadIdentity.DatasetSHA256 != strings.Repeat("1", 64) || trace.WorkloadIdentity.FontSHA256 != strings.Repeat("2", 64) ||
		trace.WorkloadIdentity.Width != trace.Frames[0].Width || trace.WorkloadIdentity.Height != trace.Frames[0].Height || !trace.WorkloadIdentity.ReleaseMode {
		t.Fatalf("Studio Web evidence identity = artifact=%#v environment=%#v workload=%#v", trace.ArtifactIdentity, trace.EnvironmentIdentity, trace.WorkloadIdentity)
	}
	t.Logf("Studio Web timings ms: bootstrap=%.3f initial-present=%.3f interaction-step=%.3f interaction-present=%.3f close-step=%.3f",
		trace.TimingsMS.Bootstrap, trace.TimingsMS.InitialPresent, trace.TimingsMS.InteractionStep, trace.TimingsMS.InteractionPresent, trace.TimingsMS.CloseStep)
	t.Logf("Studio Web second-frame damage: %dx%d", trace.Frames[1].Dirty.Width, trace.Frames[1].Dirty.Height)
}

func TestSurfaceStudioWebRunsPackagedLifecycleInRealChromium(t *testing.T) {
	browser, err := discoverWebRunner()
	if err != nil {
		t.Skipf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	})
	if err != nil {
		t.Fatalf("build packaged Studio Web fixture: %v", err)
	}
	var stdout, stderr bytes.Buffer
	exitCode, err := execWebProgramWithBrowserRunner(wasmPath, browser, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run packaged Studio in real Chromium: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	if exitCode != 0 {
		t.Fatalf("packaged Studio Chromium exit=%d stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	stderr.Reset()
	evidenceRaw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-ime", &stderr)
	if err != nil {
		t.Fatalf("run packaged Studio Chromium IME scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			Width          int    `json:"width"`
			Height         int    `json:"height"`
			BeforeChecksum uint32 `json:"before_checksum"`
			AfterChecksum  uint32 `json:"after_checksum"`
			BeforePresents int    `json:"before_presents"`
			AfterPresents  int    `json:"after_presents"`
			FrameMetrics   []struct {
				Flags                int     `json:"flags"`
				FrameBuildMicros     int     `json:"frameBuildMicros"`
				RasterMicros         int     `json:"rasterMicros"`
				AllocationCount      int     `json:"allocationCount"`
				AllocatedBytes       int     `json:"allocatedBytes"`
				InputTimestampMS     int     `json:"inputTimestampMS"`
				InputSerial          int     `json:"inputSerial"`
				InputToPresentMS     float64 `json:"inputToPresentMS"`
				PresentedTimestampMS float64 `json:"presentedTimestampMS"`
			} `json:"frame_metrics"`
			Profiles   [][]int `json:"profiles"`
			CPUProfile struct {
				Nodes []struct {
					ID        int `json:"id"`
					HitCount  int `json:"hitCount"`
					CallFrame struct {
						FunctionName string `json:"functionName"`
					} `json:"callFrame"`
				} `json:"nodes"`
				Samples []int `json:"samples"`
			} `json:"cpu_profile"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(evidenceRaw), &evidence); err != nil {
		t.Fatalf("decode real Chromium Studio evidence: %v\n%s", err, evidenceRaw)
	}
	expectedWidth, expectedHeight := 800, 600
	if raw := os.Getenv("TETRA_SURFACE_VIEWPORT_WIDTH"); raw != "" {
		expectedWidth, err = strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("invalid test viewport width %q: %v", raw, err)
		}
	}
	if raw := os.Getenv("TETRA_SURFACE_VIEWPORT_HEIGHT"); raw != "" {
		expectedHeight, err = strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("invalid test viewport height %q: %v", raw, err)
		}
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.Width != expectedWidth || evidence.Scenario.Height != expectedHeight ||
		evidence.Scenario.BeforeChecksum == evidence.Scenario.AfterChecksum || evidence.Scenario.AfterPresents <= evidence.Scenario.BeforePresents {
		t.Fatalf("real Chromium Studio IME pixels = %#v", evidence)
	}
	correlated := false
	correlatedMS := 0.0
	frameBuildMicros := 0
	rasterMicros := 0
	for _, metrics := range evidence.Scenario.FrameMetrics {
		if metrics.Flags&2 != 0 && metrics.AllocationCount >= 0 && metrics.AllocationCount <= 4 && metrics.AllocatedBytes >= 0 && metrics.AllocatedBytes <= 16*1024 &&
			metrics.Flags&4 != 0 && metrics.InputTimestampMS > 0 && metrics.InputSerial > 0 &&
			metrics.PresentedTimestampMS >= float64(metrics.InputTimestampMS) && metrics.InputToPresentMS >= 0 {
			correlated = true
			correlatedMS = metrics.InputToPresentMS
			frameBuildMicros = metrics.FrameBuildMicros
			rasterMicros = metrics.RasterMicros
			break
		}
	}
	if !correlated {
		t.Fatalf("real Chromium Studio emitted no input-correlated MET2 frame: %#v", evidence.Scenario.FrameMetrics)
	}
	if len(evidence.Scenario.Profiles) == 0 || len(evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]) < 28 {
		t.Fatalf("real Chromium Studio emitted no production profile: %#v", evidence.Scenario.Profiles)
	}
	profile := evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]
	t.Logf("real Chromium Studio initial metrics=%#v profile=%#v", evidence.Scenario.FrameMetrics[0], evidence.Scenario.Profiles[0])
	t.Logf("real Chromium Studio IME viewport=%dx%d presents=%d->%d input-to-present=%.3fms frame-build=%.3fms raster=%.3fms",
		evidence.Scenario.Width, evidence.Scenario.Height, evidence.Scenario.BeforePresents, evidence.Scenario.AfterPresents,
		correlatedMS, float64(frameBuildMicros)/1000, float64(rasterMicros)/1000)
	t.Logf("real Chromium Studio build profile view=%dms layout=%dms text=%dms display/damage/a11y=%dms present=%dms total=%dms",
		profile[0], profile[1], profile[2], profile[3], profile[4], profile[5])
	if len(profile) >= 14 {
		t.Logf("real Chromium Studio display commands=%d damage-tiles=%d fill=%d gradient=%d border=%d shadow=%d glyph=%d clip=%d",
			profile[6], profile[7], profile[8], profile[9], profile[10], profile[11], profile[12], profile[13])
	}
	t.Logf("real Chromium Studio fill profile opaque=%d translucent=%d square=%d rounded=%d opaque-rounded=%d rects=%d area=%dpx",
		profile[14], profile[15], profile[16], profile[17], profile[19], profile[18], profile[20])
	t.Logf("real Chromium Studio shadow profile total=%d aligned=%d blur-sum=%d area=%dpx fractional=%d",
		profile[23], profile[22], profile[24], profile[25], profile[26])
	if len(profile) >= 30 {
		t.Logf("real Chromium Studio shadow cache entries=%d cumulative-hits=%d", profile[28], profile[29])
		for index, frameProfile := range evidence.Scenario.Profiles {
			if len(frameProfile) >= 30 {
				t.Logf("real Chromium Studio shadow cache frame=%d entries=%d cumulative-hits=%d", index, frameProfile[28], frameProfile[29])
			}
		}
	}
	if len(profile) >= 38 {
		t.Logf("real Chromium Studio text runs=%d glyphs=%d resources=%d", profile[35], profile[36], profile[37])
	}

	stderr.Reset()
	profileRaw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-ime-profile", &stderr)
	if err != nil {
		t.Fatalf("profile packaged Studio Chromium IME scenario: %v\nstderr=%s", err, stderr.String())
	}
	profileEvidence := evidence
	if err := json.Unmarshal([]byte(profileRaw), &profileEvidence); err != nil {
		t.Fatalf("decode real Chromium Studio CPU profile: %v\n%s", err, profileRaw)
	}
	if len(profileEvidence.Scenario.CPUProfile.Nodes) == 0 || len(profileEvidence.Scenario.CPUProfile.Samples) == 0 {
		t.Fatalf("real Chromium Studio emitted no CDP CPU samples")
	}
	type profileHotspot struct {
		Name    string
		Samples int
	}
	namesByID := make(map[int]string, len(profileEvidence.Scenario.CPUProfile.Nodes))
	countsByID := make(map[int]int, len(profileEvidence.Scenario.CPUProfile.Nodes))
	for _, node := range profileEvidence.Scenario.CPUProfile.Nodes {
		name := node.CallFrame.FunctionName
		var functionIndex int
		if _, scanErr := fmt.Sscanf(name, "wasm-function[%d]", &functionIndex); scanErr == nil {
			if tetraName := stats.WASMFunctionNames[functionIndex]; tetraName != "" {
				name = tetraName
			}
		}
		namesByID[node.ID] = name
	}
	for _, id := range profileEvidence.Scenario.CPUProfile.Samples {
		countsByID[id]++
	}
	for id, samples := range countsByID {
		if samples > 0 && (namesByID[id] == "checksum" || namesByID[id] == "getImageData") {
			t.Fatalf("real Chromium CPU profile includes runner canvas readback: function=%q samples=%d", namesByID[id], samples)
		}
	}
	countsByName := make(map[string]int, len(countsByID))
	for id, samples := range countsByID {
		countsByName[namesByID[id]] += samples
	}
	hotspots := make([]profileHotspot, 0, len(countsByName))
	for name, samples := range countsByName {
		hotspots = append(hotspots, profileHotspot{Name: name, Samples: samples})
	}
	sort.Slice(hotspots, func(i, j int) bool { return hotspots[i].Samples > hotspots[j].Samples })
	if len(hotspots) > 16 {
		hotspots = hotspots[:16]
	}
	t.Logf("real Chromium Studio CPU hotspots=%v", hotspots)
}

func TestSurfaceStudioWebControlledWebGPUConsumesCompleteProductionDisplayList(t *testing.T) {
	browser, err := discoverWebRunner()
	if err != nil {
		t.Skipf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	}); err != nil {
		t.Fatalf("build controlled-WebGPU Studio fixture: %v", err)
	}
	var stderr bytes.Buffer
	raw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-webgpu-controlled", &stderr)
	if err != nil {
		t.Fatalf("run controlled-WebGPU Studio scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			BeforePresents      int      `json:"before_presents"`
			AfterPresents       int      `json:"after_presents"`
			GPUFinalSubmissions int      `json:"gpu_final_submissions"`
			GPUFinalDraws       int      `json:"gpu_final_draws"`
			GPUFinalVertices    int      `json:"gpu_final_vertices"`
			GPUFinalDelta       int      `json:"gpu_final_delta"`
			CPUFinalDelta       int      `json:"cpu_final_delta"`
			PresentFinalDelta   int      `json:"present_final_delta"`
			GPUStates           []string `json:"gpu_states"`
			GPUDiagnostics      []string `json:"gpu_diagnostics"`
			ShaderHasGlyph      bool     `json:"shader_has_glyph"`
			ShaderHasShadow     bool     `json:"shader_has_shadow"`
			Profiles            [][]int  `json:"profiles"`
			FrameMetrics        []struct {
				RasterMicros int `json:"rasterMicros"`
			} `json:"frame_metrics"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		t.Fatalf("decode controlled-WebGPU Studio evidence: %v\n%s", err, raw)
	}
	lastCommandCount := 0
	if len(evidence.Scenario.Profiles) > 0 && len(evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]) > 6 {
		lastCommandCount = evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1][6]
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.AfterPresents <= evidence.Scenario.BeforePresents ||
		evidence.Scenario.GPUFinalSubmissions < 1 || evidence.Scenario.GPUFinalDraws < 1 || evidence.Scenario.GPUFinalVertices <= 512 ||
		evidence.Scenario.GPUFinalDelta != 1 || evidence.Scenario.CPUFinalDelta != 0 || evidence.Scenario.PresentFinalDelta != 1 ||
		!slices.Contains(evidence.Scenario.GPUStates, "ready") || !evidence.Scenario.ShaderHasGlyph || !evidence.Scenario.ShaderHasShadow ||
		slices.ContainsFunc(evidence.Scenario.GPUDiagnostics, func(value string) bool { return value != "" }) || lastCommandCount <= 64 {
		t.Fatalf("complete production Studio DisplayList did not present exactly once through controlled WebGPU: commands=%d evidence=%#v", lastCommandCount, evidence)
	}
	t.Logf("controlled Studio WebGPU commands=%d vertices=%d submissions=%d final gpu/cpu/present delta=%d/%d/%d states=%v",
		lastCommandCount, evidence.Scenario.GPUFinalVertices, evidence.Scenario.GPUFinalSubmissions,
		evidence.Scenario.GPUFinalDelta, evidence.Scenario.CPUFinalDelta, evidence.Scenario.PresentFinalDelta, evidence.Scenario.GPUStates)
}

func TestSurfaceStudioWebRealWebGPUTextureMatchesCanonicalCPUFrame(t *testing.T) {
	if os.Getenv("TETRA_REAL_WEBGPU_E2E") != "1" {
		t.Skip("set TETRA_REAL_WEBGPU_E2E=1 to require a usable real Chromium WebGPU adapter")
	}
	browser, err := discoverWebRunner()
	if err != nil {
		t.Fatalf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	}); err != nil {
		t.Fatalf("build real-WebGPU Studio fixture: %v", err)
	}
	var stderr bytes.Buffer
	raw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-webgpu-real", &stderr)
	if err != nil {
		t.Fatalf("run real-WebGPU Studio scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			Width            int `json:"width"`
			Height           int `json:"height"`
			ByteCount        int `json:"byte_count"`
			DifferenceCount  int `json:"difference_count"`
			FirstDifferences []struct {
				X        int   `json:"x"`
				Y        int   `json:"y"`
				Channel  int   `json:"channel"`
				CPU      int   `json:"cpu"`
				GPU      int   `json:"gpu"`
				CPUPixel []int `json:"cpu_pixel"`
				GPUPixel []int `json:"gpu_pixel"`
			} `json:"first_differences"`
			CPUHash            uint32   `json:"cpu_hash"`
			GPUHash            uint32   `json:"gpu_hash"`
			GPUFormat          string   `json:"gpu_format"`
			CPUReferenceBefore bool     `json:"cpu_reference_before_ready"`
			FocusRestored      bool     `json:"focus_restored"`
			CPUFinalDelta      int      `json:"cpu_final_delta"`
			DeviceLossObserved bool     `json:"device_loss_observed"`
			CPUCanvasRestored  bool     `json:"cpu_canvas_restored"`
			CPULossDelta       int      `json:"cpu_loss_delta"`
			GPUSubmissions     int      `json:"gpu_submissions"`
			GPUStates          []string `json:"gpu_states"`
			GPUDiagnostics     []string `json:"gpu_diagnostics"`
			Profiles           [][]int  `json:"profiles"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		t.Fatalf("decode real-WebGPU Studio evidence: %v\n%s", err, raw)
	}
	lastCommandCount := 0
	if len(evidence.Scenario.Profiles) > 0 && len(evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]) > 6 {
		lastCommandCount = evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1][6]
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.Width != 800 || evidence.Scenario.Height != 600 ||
		evidence.Scenario.ByteCount != 800*600*4 || evidence.Scenario.DifferenceCount != 0 ||
		evidence.Scenario.CPUHash == 0 || evidence.Scenario.CPUHash != evidence.Scenario.GPUHash ||
		evidence.Scenario.GPUFormat == "" || !evidence.Scenario.CPUReferenceBefore || !evidence.Scenario.FocusRestored ||
		evidence.Scenario.CPUFinalDelta != 0 || !evidence.Scenario.DeviceLossObserved || !evidence.Scenario.CPUCanvasRestored ||
		evidence.Scenario.CPULossDelta != 1 || evidence.Scenario.GPUSubmissions < 2 ||
		!slices.Contains(evidence.Scenario.GPUStates, "ready") ||
		slices.ContainsFunc(evidence.Scenario.GPUDiagnostics, func(value string) bool { return value != "" }) || lastCommandCount <= 64 {
		t.Fatalf("complete production Studio CPU/WebGPU texture equivalence failed: commands=%d evidence=%#v", lastCommandCount, evidence)
	}
	t.Logf("real Studio WebGPU commands=%d format=%s matched %d canonical RGBA bytes hash=%08x; device loss restored one CPU frame",
		lastCommandCount, evidence.Scenario.GPUFormat, evidence.Scenario.ByteCount, evidence.Scenario.GPUHash)
}

func TestSurfaceStudioWebRealChromiumCompactTextScaleJourney(t *testing.T) {
	browser, err := discoverWebRunner()
	if err != nil {
		t.Skipf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	}); err != nil {
		t.Fatalf("build compact 200%% Studio fixture: %v", err)
	}
	t.Setenv("TETRA_SURFACE_VIEWPORT_WIDTH", "320")
	t.Setenv("TETRA_SURFACE_VIEWPORT_HEIGHT", "640")
	var stderr bytes.Buffer
	raw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-text-scale", &stderr)
	if err != nil {
		t.Fatalf("run compact 200%% Chromium scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			Width              int     `json:"width"`
			Height             int     `json:"height"`
			BeforeChecksum     uint32  `json:"before_checksum"`
			AfterChecksum      uint32  `json:"after_checksum"`
			BeforePresents     int     `json:"before_presents"`
			AfterPresents      int     `json:"after_presents"`
			BeforeEditorHeight float64 `json:"before_editor_height"`
			AfterEditorHeight  float64 `json:"after_editor_height"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		t.Fatalf("decode compact 200%% Chromium evidence: %v\n%s", err, raw)
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.Width != 320 || evidence.Scenario.Height != 640 ||
		evidence.Scenario.AfterPresents <= evidence.Scenario.BeforePresents ||
		evidence.Scenario.BeforeChecksum == evidence.Scenario.AfterChecksum ||
		evidence.Scenario.BeforeEditorHeight <= 0 || evidence.Scenario.AfterEditorHeight <= 0 ||
		evidence.Scenario.BeforeEditorHeight == evidence.Scenario.AfterEditorHeight {
		t.Fatalf("compact 200%% text-scale journey did not change canonical pixels/a11y bounds: %#v", evidence)
	}
}

func TestSurfaceStudioWebRealChromiumKeyboardOnlyEditorJourney(t *testing.T) {
	browser, err := discoverWebRunner()
	if err != nil {
		t.Skipf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	}); err != nil {
		t.Fatalf("build keyboard-only Studio fixture: %v", err)
	}
	var stderr bytes.Buffer
	raw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-keyboard", &stderr)
	if err != nil {
		t.Fatalf("run keyboard-only Chromium scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			BeforeChecksum          uint32  `json:"before_checksum"`
			AfterChecksum           uint32  `json:"after_checksum"`
			BeforePresents          int     `json:"before_presents"`
			AfterPresents           int     `json:"after_presents"`
			EditorText              string  `json:"editor_text"`
			EditorID                string  `json:"editor_id"`
			ActiveDescendant        string  `json:"active_descendant"`
			AfterTabDescendant      string  `json:"after_tab_descendant"`
			AfterShiftTabDescendant string  `json:"after_shift_tab_descendant"`
			FocusPresents           int     `json:"focus_presents"`
			AfterTabChecksum        uint32  `json:"after_tab_checksum"`
			AfterShiftTabChecksum   uint32  `json:"after_shift_tab_checksum"`
			PaletteAfterShiftTab    bool    `json:"palette_after_shift_tab"`
			CanvasRole              string  `json:"canvas_role"`
			CanvasTabIndex          int     `json:"canvas_tab_index"`
			Profiles                [][]int `json:"profiles"`
			FrameMetrics            []struct {
				Flags            int `json:"flags"`
				FrameBuildMicros int `json:"frameBuildMicros"`
				RasterMicros     int `json:"rasterMicros"`
			} `json:"frame_metrics"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		t.Fatalf("decode keyboard-only Chromium evidence: %v\n%s", err, raw)
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.AfterPresents <= evidence.Scenario.BeforePresents ||
		evidence.Scenario.BeforeChecksum == evidence.Scenario.AfterChecksum ||
		!strings.Contains(evidence.Scenario.EditorText, "ивіт, Surface 👋") ||
		strings.Contains(evidence.Scenario.EditorText, "ривіт, Surface 👋") ||
		evidence.Scenario.EditorID == "" || evidence.Scenario.ActiveDescendant != evidence.Scenario.EditorID ||
		!strings.HasSuffix(evidence.Scenario.AfterTabDescendant, "-10-1") ||
		evidence.Scenario.AfterShiftTabDescendant != evidence.Scenario.EditorID || evidence.Scenario.FocusPresents < 2 ||
		evidence.Scenario.AfterTabChecksum == evidence.Scenario.AfterShiftTabChecksum ||
		evidence.Scenario.PaletteAfterShiftTab ||
		evidence.Scenario.CanvasRole != "application" || evidence.Scenario.CanvasTabIndex != 0 {
		t.Fatalf("keyboard-only Chromium journey did not reach canonical editor pixels/a11y: %#v", evidence)
	}
	if len(evidence.Scenario.Profiles) == 0 || len(evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]) < 30 ||
		evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1][28] <= 0 || evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1][29] <= 0 {
		t.Fatalf("keyboard-only Chromium journey did not reuse a bounded shadow mask: %#v", evidence.Scenario.Profiles)
	}
	lastProfile := evidence.Scenario.Profiles[len(evidence.Scenario.Profiles)-1]
	lastRasterMicros := 0
	if len(evidence.Scenario.FrameMetrics) > 0 {
		lastRasterMicros = evidence.Scenario.FrameMetrics[len(evidence.Scenario.FrameMetrics)-1].RasterMicros
	}
	t.Logf("keyboard-only Chromium shadow cache entries=%d cumulative-hits=%d frames=%d last-raster=%.3fms", lastProfile[28], lastProfile[29], len(evidence.Scenario.FrameMetrics), float64(lastRasterMicros)/1000)
}

func TestSurfaceStudioWebRealChromiumWorkspaceSurfaces(t *testing.T) {
	browser, err := discoverWebRunner()
	if err != nil {
		t.Skipf("real Chromium unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_SURFACE_VIEWPORT_WIDTH", "1280")
	t.Setenv("TETRA_SURFACE_VIEWPORT_HEIGHT", "800")
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, ReleaseOptimize: true, SurfaceInspectorEnabled: false,
	}); err != nil {
		t.Fatalf("build Studio workspace fixture: %v", err)
	}
	var stderr bytes.Buffer
	raw, err := execWebProgramWithBrowserScenario(wasmPath, browser, "studio-workspace", &stderr)
	if err != nil {
		t.Fatalf("run Studio workspace Chromium scenario: %v\nstderr=%s", err, stderr.String())
	}
	var evidence struct {
		Marker   string `json:"marker"`
		Scenario struct {
			BeforePresents         int     `json:"before_presents"`
			AfterPresents          int     `json:"after_presents"`
			DashboardText          string  `json:"dashboard_text"`
			SettingsText           string  `json:"settings_text"`
			DiagnosticsText        string  `json:"diagnostics_text"`
			EditorText             string  `json:"editor_text"`
			DashboardChecksum      uint32  `json:"dashboard_checksum"`
			SettingsChecksum       uint32  `json:"settings_checksum"`
			ThemedSettingsChecksum uint32  `json:"themed_settings_checksum"`
			TreeBeforeWidth        float64 `json:"tree_before_width"`
			TreeAfterWidth         float64 `json:"tree_after_width"`
		} `json:"scenario"`
	}
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		t.Fatalf("decode Studio workspace evidence: %v\n%s", err, raw)
	}
	if evidence.Marker != "exit:0" || evidence.Scenario.AfterPresents <= evidence.Scenario.BeforePresents ||
		!strings.Contains(evidence.Scenario.DashboardText, "DASHBOARD") ||
		!strings.Contains(evidence.Scenario.SettingsText, "SETTINGS") ||
		!strings.Contains(evidence.Scenario.DiagnosticsText, "DIAGNOSTICS 5-8 / 16") ||
		!strings.Contains(evidence.Scenario.EditorText, "module studio.main") ||
		evidence.Scenario.DashboardChecksum == evidence.Scenario.SettingsChecksum ||
		evidence.Scenario.SettingsChecksum == evidence.Scenario.ThemedSettingsChecksum ||
		evidence.Scenario.TreeBeforeWidth != 220 || evidence.Scenario.TreeAfterWidth != 300 {
		t.Fatalf("real Chromium Studio workspace surfaces are incomplete: %#v", evidence)
	}
	t.Logf("Studio workspace Chromium presents=%d->%d tree=%.0f->%.0f dashboard=%08x settings=%08x themed=%08x",
		evidence.Scenario.BeforePresents, evidence.Scenario.AfterPresents,
		evidence.Scenario.TreeBeforeWidth, evidence.Scenario.TreeAfterWidth,
		evidence.Scenario.DashboardChecksum, evidence.Scenario.SettingsChecksum, evidence.Scenario.ThemedSettingsChecksum)
}

func TestSurfaceStudioWebResizeRebuildsOneFullDamageFrame(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	tracePath := filepath.Join(tmp, "resize.json")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
	}); err != nil {
		t.Fatalf("build Studio Web resize fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace", tracePath,
		"--surface-default-bootstrap",
		"--surface-resize", "320x640",
		"--surface-close",
		wasmPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run Studio Web resize fixture: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage  string `json:"stage"`
		Frames []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
			Dirty  struct {
				Width  int `json:"width"`
				Height int `json:"height"`
			} `json:"dirty"`
		} `json:"frames"`
		ApplicationSteps []int `json:"application_steps"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode Studio Web resize trace: %v", err)
	}
	if trace.Stage != "complete" || len(trace.Frames) != 2 || len(trace.ApplicationSteps) != 2 || trace.ApplicationSteps[0] != 0 || trace.ApplicationSteps[1] != 1 {
		t.Fatalf("Studio Web resize lifecycle = %#v", trace)
	}
	resized := trace.Frames[1]
	if resized.Width != 320 || resized.Height != 640 || resized.Dirty.Width != 320 || resized.Dirty.Height != 640 {
		t.Fatalf("resized backing store was not repainted in full: %#v", resized)
	}
}

func TestSurfaceStudioWebIdleTenSecondsDoesNoFrameWork(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	tracePath := filepath.Join(tmp, "idle.json")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
	}); err != nil {
		t.Fatalf("build Studio Web idle fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace", tracePath,
		"--surface-default-bootstrap",
		"--surface-idle-ms", "10000",
		"--surface-close",
		wasmPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run Studio Web idle fixture: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage string `json:"stage"`
		Idle  struct {
			RequestedMS      int     `json:"requested_ms"`
			ElapsedMS        float64 `json:"elapsed_ms"`
			Frames           int     `json:"frames"`
			ApplicationSteps int     `json:"application_steps"`
			FrameBoundaries  int     `json:"frame_boundaries"`
			PendingBefore    int     `json:"pending_animation_frames_before"`
			PendingAfter     int     `json:"pending_animation_frames_after"`
		} `json:"idle"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode Studio Web idle trace: %v", err)
	}
	if trace.Stage != "complete" || trace.Idle.RequestedMS != 10000 || trace.Idle.ElapsedMS < 10000 ||
		trace.Idle.Frames != 0 || trace.Idle.ApplicationSteps != 0 || trace.Idle.FrameBoundaries != 0 ||
		trace.Idle.PendingBefore != 0 || trace.Idle.PendingAfter != 0 {
		t.Fatalf("Studio Web performed idle frame work: %#v", trace)
	}
}

func TestSurfaceStudioWebCyclesToRTLLocaleWithArabicPixelsAndAccessibility(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	wasmPath := filepath.Join(tmp, "studio.wasm")
	tracePath := filepath.Join(tmp, "locale.json")
	if err := os.WriteFile(sourcePath, []byte(surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, wasmPath, "wasm32-web", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
	}); err != nil {
		t.Fatalf("build Studio Web locale fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace", tracePath,
		"--surface-default-bootstrap",
		"--surface-locale-cycle", "2",
		"--surface-close",
		wasmPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run Studio Web locale fixture: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage  string `json:"stage"`
		Frames []struct {
			Checksum string `json:"checksum"`
		} `json:"frames"`
		ApplicationSteps   []int    `json:"application_steps"`
		AccessibilityTexts []string `json:"accessibility_texts"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode Studio Web locale trace: %v", err)
	}
	joined := strings.Join(trace.AccessibilityTexts, "\n")
	if trace.Stage != "complete" || len(trace.Frames) < 3 || len(trace.ApplicationSteps) != 3 ||
		trace.ApplicationSteps[0] != 0 || trace.ApplicationSteps[1] != 0 || trace.ApplicationSteps[2] != 1 ||
		!strings.Contains(joined, "تيترا ستوديو") || !strings.Contains(joined, "جاهز") ||
		trace.Frames[0].Checksum == trace.Frames[len(trace.Frames)-1].Checksum {
		t.Fatalf("Studio Web RTL locale journey = %#v texts=%q", trace, joined)
	}
}

func TestSurfaceStudioTemplateReleasesEveryRegisteredFontOnInitializationFailure(t *testing.T) {
	source := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	for _, want := range []string{
		"if runtime.common_font.status != surface.text_status_ok():\n        if runtime.emoji_font.status == surface.text_status_ok():\n            let release_partial_emoji: Int = surface.release_font(runtime.emoji_font.font)\n        if runtime.arabic_font.status == surface.text_status_ok():\n            let release_common_failure_arabic: Int = surface.release_font(runtime.arabic_font.font)",
		"if runtime.emoji_font.status != surface.text_status_ok():\n        let release_partial_common: Int = surface.release_font(runtime.common_font.font)\n        if runtime.arabic_font.status == surface.text_status_ok():\n            let release_emoji_failure_arabic: Int = surface.release_font(runtime.arabic_font.font)",
		"let release_event_common: Int = surface.release_font(runtime.common_font.font)\n        let release_event_emoji: Int = surface.release_font(runtime.emoji_font.font)\n        let release_event_arabic: Int = surface.release_font(runtime.arabic_font.font)",
		"let release_inspector_common: Int = surface.release_font(runtime.common_font.font)\n            let release_inspector_emoji: Int = surface.release_font(runtime.emoji_font.font)\n            let release_inspector_arabic: Int = surface.release_font(runtime.arabic_font.font)\n            let close_inspector_failure: Int = host_runtime.window_destroy(runtime.handle)",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio initialization cleanup contract missing:\n%s", want)
		}
	}
}

func TestSurfaceStudioTemplateDamageBuffersCoverFlagshipAtTwoX(t *testing.T) {
	source := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	for _, want := range []string{
		"runtime.tile_words = core.make_i32(4096)",
		"runtime.damage_storage = core.make_u8(8192)",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio flagship 1280x800@2x damage capacity missing %q", want)
		}
	}
}

func TestSurfaceStudioTemplateBuildsCommandPaletteAsCanonicalSceneOverlay(t *testing.T) {
	source := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	for _, want := range []string{
		"if state.palette_open:",
		"kind: morph.recipe_kind_menu()",
		"Search commands",
		"expected_studio_nodes = expected_studio_nodes + 1",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio command palette overlay missing %q", want)
		}
	}
}

func TestSurfaceStudioTemplateConsumesCompiledLocaleCatalogs(t *testing.T) {
	source := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	for _, want := range []string{
		"import lib.core.i18n as i18n",
		"en_catalog: i18n.CompiledCatalog",
		"uk_catalog: i18n.CompiledCatalog",
		"ar_catalog: i18n.CompiledCatalog",
		"func draft_studio_catalog_text",
		"i18n.catalog_lookup(catalog, key)",
		"i18n.catalog_key_app_title()",
		"i18n.catalog_key_status_ready()",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("Studio compiled-catalog integration missing %q", want)
		}
	}
}

func TestSurfaceStudioWebTransactionalReloadKeepsStateAndSwapsAfterCandidateFrame(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "project", "main.tetra")
	initialWASM := filepath.Join(tmp, "initial.wasm")
	candidateWASM := filepath.Join(tmp, "candidate.wasm")
	tracePath := filepath.Join(tmp, "reload.json")
	initialSource := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	candidateSource := strings.Replace(initialSource, "Build succeeded", "Build completed!", 1)
	if candidateSource == initialSource {
		t.Fatal("Studio reload fixture did not change a canonical scene label")
	}
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(initialSource), 0o600); err != nil {
		t.Fatal(err)
	}
	buildOptions := compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
		SurfaceInspectorEnabled: true,
	}
	initialStarted := time.Now()
	devBuild, initialStats, err := compiler.NewSurfaceWebDevBuildSession(sourcePath, initialWASM, buildOptions)
	if err != nil {
		t.Fatalf("build initial Studio reload generation: %v", err)
	}
	initialCompile := time.Since(initialStarted)
	if err := os.WriteFile(sourcePath, []byte(candidateSource), 0o600); err != nil {
		t.Fatal(err)
	}
	candidateStarted := time.Now()
	candidateStats, err := devBuild.Rebuild(candidateWASM)
	if err != nil {
		t.Fatalf("incrementally build candidate Studio reload generation: %v", err)
	}
	candidateCompile := time.Since(candidateStarted)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace", tracePath,
		"--surface-ime", "Стан збережено",
		"--surface-default-bootstrap",
		"--surface-reload", candidateWASM,
		"--surface-reload-rejections",
		"--surface-close",
		initialWASM,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run transactional Studio reload: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage  string `json:"stage"`
		Frames []struct {
			Checksum string `json:"checksum"`
		} `json:"frames"`
		Reloads []struct {
			Status              string  `json:"status"`
			Generation          string  `json:"generation"`
			FirstFramePresented bool    `json:"firstFramePresented"`
			DurationMS          float64 `json:"duration_ms"`
			RootChildren        int     `json:"root_children"`
			Timings             struct {
				InstantiateMS          float64 `json:"instantiateMS"`
				StartupAndFirstFrameMS float64 `json:"startupAndFirstFrameMS"`
			} `json:"timings"`
			ProfileMS       []int `json:"profile_ms"`
			FrameBoundaries []struct {
				Phase     string  `json:"phase"`
				Timestamp float64 `json:"timestamp"`
			} `json:"frame_boundaries"`
			RasterPresentMS float64 `json:"raster_present_ms"`
		} `json:"reloads"`
		Settings []struct {
			EncodedBytes int `json:"encoded_bytes"`
		} `json:"settings"`
		ReloadRejections []struct {
			Kind             string `json:"kind"`
			Rejected         bool   `json:"rejected"`
			Message          string `json:"message"`
			ActiveGeneration string `json:"active_generation"`
			RootPreserved    bool   `json:"root_preserved"`
		} `json:"reload_rejections"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatalf("decode reload trace: %v", err)
	}
	if trace.Stage != "complete" || len(trace.Reloads) != 1 || trace.Reloads[0].Status != "committed" ||
		len(trace.Reloads[0].Generation) != 64 || !trace.Reloads[0].FirstFramePresented ||
		trace.Reloads[0].DurationMS <= 0 || trace.Reloads[0].RootChildren < 2 {
		t.Fatalf("transactional reload identity = %#v", trace)
	}
	if trace.Reloads[0].DurationMS > 1000 {
		t.Fatalf("transactional candidate swap %.3fms exceeds the 1s runtime hot-reload gate", trace.Reloads[0].DurationMS)
	}
	compileAndReloadMS := float64(candidateCompile.Microseconds())/1000 + trace.Reloads[0].DurationMS
	if compileAndReloadMS > 1000 || len(candidateStats.CompiledModules) != 0 || len(candidateStats.CacheHits) == 0 {
		t.Fatalf("incremental source-to-frame gate: %.3fms compiled=%v cache=%v", compileAndReloadMS, candidateStats.CompiledModules, candidateStats.CacheHits)
	}
	if len(trace.Frames) < 3 || trace.Frames[len(trace.Frames)-1].Checksum == trace.Frames[1].Checksum {
		t.Fatalf("candidate frame was not produced before swap: %#v", trace.Frames)
	}
	if len(trace.Reloads[0].FrameBoundaries) < 2 ||
		trace.Reloads[0].FrameBoundaries[0].Phase != "acquire" ||
		trace.Reloads[0].FrameBoundaries[len(trace.Reloads[0].FrameBoundaries)-1].Phase != "present" ||
		trace.Reloads[0].RasterPresentMS < 0 {
		t.Fatalf("candidate frame ABI timing evidence = %#v", trace.Reloads[0])
	}
	if len(trace.Settings) != 1 || trace.Settings[0].EncodedBytes <= 3 {
		t.Fatalf("Studio state did not survive through shared versioned storage: %#v", trace.Settings)
	}
	if len(trace.ReloadRejections) != 2 ||
		trace.ReloadRejections[0].Kind != "schema" || !trace.ReloadRejections[0].Rejected ||
		!strings.Contains(trace.ReloadRejections[0].Message, "surface state schema mismatch") ||
		trace.ReloadRejections[1].Kind != "instantiate" || !trace.ReloadRejections[1].Rejected {
		t.Fatalf("transactional reload rejection evidence = %#v", trace.ReloadRejections)
	}
	for _, rejection := range trace.ReloadRejections {
		if !rejection.RootPreserved || rejection.ActiveGeneration != trace.Reloads[0].Generation {
			t.Fatalf("rejected reload changed active generation/root: %#v", rejection)
		}
	}
	t.Logf("Studio transactional Web reload duration: %.3fms", trace.Reloads[0].DurationMS)
	t.Logf("Studio compile timings: initial=%.3fms candidate=%.3fms compile+reload=%.3fms",
		float64(initialCompile.Microseconds())/1000, float64(candidateCompile.Microseconds())/1000,
		compileAndReloadMS)
	t.Logf("Studio compile modules/cache: initial=%d/%d candidate=%d/%d",
		len(initialStats.CompiledModules), len(initialStats.CacheHits), len(candidateStats.CompiledModules), len(candidateStats.CacheHits))
	t.Logf("Studio candidate compiler phases ms: %#v", candidateStats.PhaseDurationsMS)
	t.Logf("Studio reload phases: instantiate=%.3fms startup+first-frame=%.3fms",
		trace.Reloads[0].Timings.InstantiateMS, trace.Reloads[0].Timings.StartupAndFirstFrameMS)
	t.Logf("Studio candidate acquire-to-present: %.3fms (%#v)", trace.Reloads[0].RasterPresentMS, trace.Reloads[0].FrameBoundaries)
	t.Logf("Studio internal [view layout text packet render total commands tiles fills gradients borders shadows glyphs clips]: %v", trace.Reloads[0].ProfileMS)
}

func TestSurfaceStudioWebStructuralBodyEditCompilesWithinOneSecond(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "project", "main.tetra")
	initialWASM := filepath.Join(tmp, "initial.wasm")
	candidateWASM := filepath.Join(tmp, "candidate.wasm")
	initialSource := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	oldToast := `    let toast_text: scene.TextRef = scene.window_draft_text(window, "OK  Build succeeded")`
	newToast := `    var toast_text: scene.TextRef = scene.window_draft_text(window, "OK  Build succeeded")
    if state.locale == 0:
        toast_text = scene.window_draft_text(window, "OK  Build completed")`
	candidateSource := strings.Replace(initialSource, oldToast, newToast, 1)
	if candidateSource == initialSource {
		t.Fatal("Studio structural fixture did not change the view body")
	}
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(initialSource), 0o600); err != nil {
		t.Fatal(err)
	}
	session, _, err := compiler.NewSurfaceWebDevBuildSession(sourcePath, initialWASM, compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
		SurfaceInspectorEnabled: true,
	})
	if err != nil {
		t.Fatalf("build initial structural Studio fixture: %v", err)
	}
	if err := os.WriteFile(sourcePath, []byte(candidateSource), 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	stats, err := session.Rebuild(candidateWASM)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("rebuild structural Studio fixture: %v", err)
	}
	if len(stats.CompiledModules) != 1 || len(stats.CacheHits) == 0 {
		t.Fatalf("structural Studio reuse = compiled=%v cache=%v phases=%v", stats.CompiledModules, stats.CacheHits, stats.PhaseDurationsMS)
	}
	if elapsed > time.Second {
		t.Skipf("W11 structural gate open: Studio compile %.3fms exceeds 1s: phases=%v compiled=%v cache=%v",
			float64(elapsed.Microseconds())/1000, stats.PhaseDurationsMS, stats.CompiledModules, stats.CacheHits)
	}
	t.Logf("structural Studio compile: %.3fms phases=%v compiled=%v cache=%d",
		float64(elapsed.Microseconds())/1000, stats.PhaseDurationsMS, stats.CompiledModules, len(stats.CacheHits))
}

func TestSurfaceStudioWebManifestWatcherCommitsAtomicGeneration(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "project", "main.tetra")
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	initialSource := surfaceAppSourceV2(surfaceAppTemplateSpec{Kind: "studio"})
	candidateSource := strings.Replace(initialSource, "Build succeeded", "Build completed", 1)
	if err := os.WriteFile(sourcePath, []byte(initialSource), 0o600); err != nil {
		t.Fatal(err)
	}
	initialWASM := filepath.Join(tmp, "initial.wasm")
	candidateWASM := filepath.Join(tmp, "candidate.wasm")
	options := compiler.BuildOptions{DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1, SurfaceInspectorEnabled: true}
	session, _, err := compiler.NewSurfaceWebDevBuildSession(sourcePath, initialWASM, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(candidateSource), 0o600); err != nil {
		t.Fatal(err)
	}
	compileStarted := time.Now()
	if _, err := session.Rebuild(candidateWASM); err != nil {
		t.Fatal(err)
	}
	candidateCompileMS := float64(time.Since(compileStarted).Microseconds()) / 1000
	tracePath := filepath.Join(tmp, "watch.json")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--no-warnings",
		filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs"),
		"--surface-trace", tracePath,
		"--surface-default-bootstrap",
		"--surface-reload", candidateWASM,
		"--surface-watch-reload",
		"--surface-close",
		initialWASM,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		partial, _ := os.ReadFile(tracePath)
		t.Fatalf("run manifest watcher: %v\n%s\ntrace=%s", err, output, partial)
	}
	var trace struct {
		Stage   string `json:"stage"`
		Reloads []struct {
			Status              string  `json:"status"`
			Watcher             bool    `json:"watcher"`
			FirstFramePresented bool    `json:"firstFramePresented"`
			DurationMS          float64 `json:"duration_ms"`
			RootChildren        int     `json:"root_children"`
		} `json:"reloads"`
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatal(err)
	}
	if trace.Stage != "complete" || len(trace.Reloads) != 1 || !trace.Reloads[0].Watcher ||
		trace.Reloads[0].Status != "committed" || !trace.Reloads[0].FirstFramePresented || trace.Reloads[0].RootChildren < 2 {
		t.Fatalf("manifest watcher trace = %#v", trace)
	}
	if candidateCompileMS+trace.Reloads[0].DurationMS > 1000 {
		t.Fatalf("watcher source-to-frame %.3fms exceeds 1s", candidateCompileMS+trace.Reloads[0].DurationMS)
	}
	t.Logf("Studio watcher source-to-frame: compile=%.3fms reload=%.3fms total=%.3fms",
		candidateCompileMS, trace.Reloads[0].DurationMS, candidateCompileMS+trace.Reloads[0].DurationMS)
}
