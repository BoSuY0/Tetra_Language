package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidatesSurfaceTemplateSmokeReport(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-template-smoke.json")
	if err := os.WriteFile(
		reportPath,
		[]byte(validSurfaceTemplateSmokeReportJSON()),
		0o644,
	); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := run([]string{"--report", reportPath}); err != nil {
		t.Fatalf("run failed: %v", err)
	}
}

func TestRunRejectsSurfaceTemplateForbiddenRuntime(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-template-smoke.json")
	raw := strings.Replace(
		validSurfaceTemplateSmokeReportJSON(),
		`"no_react_import":true`,
		`"no_react_import":false`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := run([]string{"--report", reportPath})
	if err == nil {
		t.Fatalf("expected forbidden runtime guard to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "react") {
		t.Fatalf("error = %v, want React diagnostic", err)
	}
}

func validSurfaceTemplateSmokeReportJSON() string {
	kinds := []string{
		"command-palette",
		"settings",
		"dashboard",
		"editor-shell",
		"studio-shell",
		"multi-window-notes",
		"web-canvas",
	}
	var templates []string
	for _, kind := range kinds {
		imports := `"imports":["lib.core.surface","lib.core.block","lib.core.morph"]`
		usesAppShell := "false"
		webCanvas := "false"
		if kind == "multi-window-notes" || kind == "studio-shell" {
			imports = ("\"imports\":[\"lib.core.surface\",\"lib.core.block\",\"lib.cor" +
				"e.morph\",\"lib.core.surface_app_shell\"]")
			usesAppShell = "true"
		}
		if kind == "web-canvas" {
			webCanvas = "true"
		}
		templates = append(
			templates,
			`{"kind":"`+kind+("\",\"project_dir\":\"t"+
				"emplates/")+kind+("\",\"source\":\"templa"+
				"tes/")+kind+(("/src/main.tetra\",\"ca"+
				"psule\":\"templa")+
				"tes/")+kind+("/Capsule.t4\",\"template_metadata\":\""+
				"templates/")+kind+(("/surface-template.json\",\"targets\":["+
				"\"linux-x64\",\"wasm32-w")+
				"eb\"],")+imports+(",\"recipe_count\":4,\"block_morph_only\":true,\"uses_app_shell"+
				"\":")+usesAppShell+`,"web_canvas":`+webCanvas+((",\"commands\":[{\"kind\":\"generate\","+
				"\"command\":\"tetra new ")+
				"surface-app --template ")+kind+(("\",\"pass\":true,\"exit_code\":0},{\"k"+
				"ind\":\"check\",\"comman")+
				"d\":\"tetra check\",\"pass\":true,\"exit_code\":0},{\"kind\":"+
				"\"build\",\"command\":\"tetra build --target linux-x64\",\"pas"+
				"s\":true,\"exit_code\":0},{\"kind\":\"run\",\"command\":\"tetr"+
				"a run --target linux-x64\",\"pass\":true,\"exit_code\":0},{\"k"+
				"ind\":\"inspect\",\"command\":\"surface-inspector\",\"pass\":t"+
				"rue,\"exit_code\":0},{\"kind\":\"visual\",\"command\":\"surfac"+
				"e-visual-diff\",\"pass\":true,\"exit_code\":0},{\"kind\":\"pac"+
				("kage\",\"command\":\"tar surface-templ"+
					"ate-"))+kind+((".tar.gz\",\"pass\":true,\"exit_code\":"+
				"0}],\"source_scan\":{\"r")+
				"eact_import\":false,\"electron_import\":false,\"dom_app_ui_tre"+
				"e\":false,\"css_runtime\":false,\"core_widgets\":false,\"platf"+
				"orm_widgets\":false,\"user_js_app_logic\":false,\"pass\":true}"+
				"}"),
		)
	}
	return ("{\"schema\":\"tetra.surface.template-smoke.v1\",\"model\":\"su" +
		"rface-template-smoke-v1\",\"release_scope\":\"surface-v1-linux" +
		"-web\",\"producer\":\"scripts/release/surface/surface-template" +
		"-smoke.sh\",\"command\":\"tetra new surface-app\",\"template_c" +
		"ount\":7,\"templates\":[") + strings.Join(
		templates,
		",",
	) + ("],\"inspector_evidence\":{\"path\":\"surface-inspector.json\"," +
		"\"model\":\"surface-inspector-v1\",\"pass\":true},\"visual_evi" +
		"dence\":{\"path\":\"template-visual/surface-visual-regression." +
		"json\",\"schema\":\"tetra.surface.visual-regression.v1\",\"pas" +
		"s\":true},\"morph_to_pixels\":") + morphToPixelsChainJSON(
		"templates/studio-shell/src/main.tetra",
	) + (",\"package_evidence\":[{\"path\":\"packages/surface-template-c" +
		"ommand-palette.tar.gz\",\"kind\":\"tar.gz\",\"sha256\":\"sha25" +
		"6:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
		"aaaa\",\"pass\":true}],\"negative_guards\":{\"no_react_import" +
		"\":true,\"no_electron_import\":true,\"no_dom_app_ui_tree\":tru" +
		"e,\"no_css_runtime\":true,\"no_core_widgets\":true,\"no_platfo" +
		"rm_widgets\":true,\"no_user_js_app_logic\":true,\"cookbook_use" +
		"s_block_morph\":true},\"pass\":true}") + "\n"
}

func morphToPixelsChainJSON(source string) string {
	return ("{\"chain_id\":\"sha256:000000000000000000000000000000000000000" +
		"0000000000000000000000900\",\"report_path\":\"reports/surface/" +
		"morph-rendered-beauty.json\",\"schema\":\"tetra.surface.morph-" +
		"rendered-beauty.v1\",\"status\":\"pass\",\"surface_scope\":\"s" +
		("urface-morph-rendered-beauty-linux-web" +
			"\",\"source\":\"")) + source + (("\",\"source_sha256\":\"sha256:00000000" +
		"000000000000000000000000") +
		"00000000000000000000000000000001\",\"target\":\"headless\",\"s" +
		"cenario_name\":\"headless-morph:") + source + (("\",\"git_head\":\"0123456789abcdef0123" +
		"456789abcdef01234567\",") +
		"\"git_commit\":\"0123456789abcdef0123456789abcdef01234567\",\"" +
		"token_graph_hash\":\"sha256:0000000000000000000000000000000000" +
		"000000000000000000000000000003\",\"token_count\":6,\"token_cat" +
		"egories\":[\"color\",\"space\",\"radius\",\"typography\",\"mot" +
		"ion\",\"assets\"],\"recipe_count\":3,\"recipe_expansion_count" +
		"\":4,\"recipe_names\":[\"studio_shell\",\"hero_panel\",\"toolb" +
		"ar\"],\"block_scene_hash\":\"sha256:00000000000000000000000000" +
		"00000000000000000000000000000000000005\",\"block_scene_node_co" +
		"unt\":12,\"render_command_stream_hash\":\"sha256:0000000000000" +
		"000000000000000000000000000000000000000000000000007\",\"render" +
		"_command_count\":10,\"renderer\":\"software-rgba-headless\",\"" +
		"frame_artifact\":\"reports/surface/frame.rgba\",\"frame_artifa" +
		"ct_sha256\":\"sha256:00000000000000000000000000000000000000000" +
		"0000000000000000000003c\",\"frame_checksum\":\"sha256:00000000" +
		"0000000000000000000000000000000000000000000000000000003c\",\"g" +
		"olden_artifact\":\"reports/surface/golden.rgba\",\"golden_arti" +
		"fact_sha256\":\"sha256:000000000000000000000000000000000000000" +
		"000000000000000000000003d\",\"golden_checksum\":\"sha256:00000" +
		"0000000000000000000000000000000000000000000000000000000003d\"," +
		"\"diff_pixels\":1,\"diff_ratio_milli\":0,\"max_channel_delta\"" +
		":1,\"product_claim\":false,\"final_signoff\":false,\"pass\":tr" +
		"ue}")
}
