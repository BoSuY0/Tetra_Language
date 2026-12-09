package structure

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestNoWrapperTargetDirectoriesHaveReadmes(t *testing.T) {
	root := repoRoot(t)
	requiredReadmes := []string{
		"scripts/README.md",
		"scripts/ci/README.md",
		"scripts/dev/README.md",
		"scripts/release/README.md",
		"scripts/tools/README.md",
		"cli/internal/README.md",
	}

	for _, rel := range requiredReadmes {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("%s must exist: %v", rel, err)
		}
		if info.IsDir() {
			t.Fatalf("%s must be a README file, got directory", rel)
		}
		if info.Size() == 0 {
			t.Fatalf("%s must document the target directory boundary", rel)
		}
	}
}

func TestNoWrapperScriptstestDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "tools/scriptstest")
}

func TestNoWrapperReleaseDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "scripts/release")
}

func TestNoWrapperCompilerTestDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "compiler/tests")
	assertChildDirectoriesHaveReadmes(t, "compiler/testdata")
}

func TestNoWrapperToolAndExampleDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "tools/validators")
	assertChildDirectoriesHaveReadmes(t, "examples/cli/smoke")
}

func assertChildDirectoriesHaveReadmes(t *testing.T, parentRel string) {
	t.Helper()

	root := repoRoot(t)
	matches, err := filepath.Glob(
		filepath.Join(root, filepath.FromSlash(parentRel), "*"),
	)
	if err != nil {
		t.Fatalf("glob %s child directories: %v", parentRel, err)
	}

	var missing []string
	for _, match := range matches {
		info, err := os.Stat(match)
		if err != nil {
			t.Fatalf("stat child directory %s: %v", match, err)
		}
		if !info.IsDir() {
			continue
		}

		readmePath := filepath.Join(match, "README.md")
		readmeInfo, err := os.Stat(readmePath)
		if err != nil {
			rel, relErr := filepath.Rel(root, readmePath)
			if relErr != nil {
				t.Fatalf("relativize child README %s: %v", readmePath, relErr)
			}
			missing = append(missing, rel)
			continue
		}
		if readmeInfo.IsDir() || readmeInfo.Size() == 0 {
			rel, relErr := filepath.Rel(root, readmePath)
			if relErr != nil {
				t.Fatalf("relativize child README %s: %v", readmePath, relErr)
			}
			missing = append(missing, rel)
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf(
			"every %s child directory must document its boundary: %s",
			parentRel,
			strings.Join(missing, ", "),
		)
	}
}

func TestNoWrapperRootScriptEntryPointsAreRemoved(t *testing.T) {
	root := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "scripts"))
	if err != nil {
		t.Fatalf("read scripts directory: %v", err)
	}

	var rootFiles []string
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "README.md" {
			continue
		}
		path := filepath.Join(root, "scripts", entry.Name())
		info, err := entry.Info()
		if err != nil {
			t.Fatalf("stat scripts root file %s: %v", path, err)
		}
		if strings.HasSuffix(entry.Name(), ".sh") || info.Mode().Perm()&0111 != 0 ||
			hasShebang(t, path) {
			rootFiles = append(rootFiles, filepath.Join("scripts", entry.Name()))
		}
	}
	if len(rootFiles) > 0 {
		sort.Strings(rootFiles)
		t.Fatalf(
			"root-level scripts entrypoint wrappers must be removed; found: %s",
			strings.Join(rootFiles, ", "),
		)
	}
}

func hasShebang(t *testing.T, path string) bool {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open scripts root file %s: %v", path, err)
	}
	defer file.Close()

	prefix := make([]byte, 2)
	n, err := file.Read(prefix)
	if err != nil && n == 0 {
		return false
	}
	return n == len(prefix) && string(prefix) == "#!"
}

func TestNoWrapperCompilerRootTestsAreDocumentedExceptions(t *testing.T) {
	root := repoRoot(t)
	allowed := map[string]bool{
		"abi_suite_test.go":                          true,
		"actors_capacity_test.go":                    true,
		"actors_declaration_state_test.go":           true,
		"actors_runtime_symbols_test.go":             true,
		"actors_scheduler_targets_test.go":           true,
		"actors_test.go":                             true,
		"actors_typed_messages_test.go":              true,
		"atomic_contended_cas_swo451_test.go":        true,
		"atomic_suite_test.go":                       true,
		"atomic_target_diagnostics_test.go":          true,
		"compatibility_stability_v1_test.go":         true,
		"compiler_build_helpers_test.go":             true,
		"compiler_build_provenance_test.go":          true,
		"compiler_build_runtime_v1_test.go":          true,
		"compiler_operation_gate_test.go":            true,
		"compiler_operation_test.go":                 true,
		"compiler_core_runtime_test.go":              true,
		"compiler_incremental_session_test.go":       true,
		"compiler_release_tree_shake_test.go":        true,
		"compiler_runtime_object_security_test.go":   true,
		"compiler_surface_inspector_release_test.go": true,
		"compiler_surface_runtime_test.go":           true,
		"compiler_surface_web_dev_session_test.go":   true,
		"compiler_examples_microservices_test.go":    true,
		"compiler_external_test.go":                  true,
		"compiler_interface_only_callable_test.go":   true,
		"compiler_interface_only_region_test.go":     true,
		"compiler_interface_only_resources_test.go":  true,
		"compiler_integer_literal_cache_test.go":     true,
		"intel_codegen_cache_variant_test.go":        true,
		"compiler_language_world_test.go":            true,
		"compiler_pipeline_stage_test.go":            true,
		"compiler_suite_test.go":                     true,
		"compiler_t13_optimizer_test.go":             true,
		"compiler_targets_cache_test.go":             true,
		"compiler_test.go":                           true,
		"distributed_actor_runtime_test.go":          true,
		"explain_reports_alloc_test.go":              true,
		"explain_reports_bounds_test.go":             true,
		"explain_reports_memory_test.go":             true,
		"explain_reports_test.go":                    true,
		"feature_surface_audit_test.go":              true,
		"ffi_target_diagnostics_test.go":             true,
		"filesystem_runtime_test.go":                 true,
		"first_class_callables_coverage_test.go":     true,
		"formal_core_v1_test.go":                     true,
		"full_feature_ledger_test.go":                true,
		"fuzz_property_differential_v1_test.go":      true,
		"fuzz_suite_test.go":                         true,
		"link_object_contract_test.go":               true,
		"manifest_test.go":                           true,
		"memory_drop_e2e_test.go":                    true,
		"memory_fuzz_oracle_v1_test.go":              true,
		"net_runtime_http_test.go":                   true,
		"net_runtime_linux_x64_epoll_test.go":        true,
		"net_runtime_linux_x64_socket_test.go":       true,
		"net_runtime_target_helpers_test.go":         true,
		"net_runtime_target_smoke_test.go":           true,
		"net_runtime_test.go":                        true,
		"plir_api_test.go":                           true,
		"protocol_trait_object_decision_test.go":     true,
		"ram_contract_build_test.go":                 true,
		"reports_internal_test.go":                   true,
		"runtime_heap_telemetry_test.go":             true,
		"runtime_hardening_v1_test.go":               true,
		"runtime_override_test.go":                   true,
		"security_review_gate_v1_test.go":            true,
		"self_hosting_gate_v1_test.go":               true,
		"surface_runtime_test.go":                    true,
		"t4i_contracts_test.go":                      true,
		"t4i_release_contracts_test.go":              true,
		"task_runtime_cancellation_actor_test.go":    true,
		"task_runtime_deadlines_test.go":             true,
		"task_runtime_group_cancel_test.go":          true,
		"task_runtime_helpers_test.go":               true,
		"task_runtime_lowering_test.go":              true,
		"task_runtime_targets_test.go":               true,
		"task_runtime_test.go":                       true,
		"tetra_bug_regression_test.go":               true,
		"translation_validation_v2_test.go":          true,
		"v8_object_support_test.go":                  true,
		"wasm_policy_test.go":                        true,
		"wasm_runtime_diagnostics_test.go":           true,

		// This test needs package-private compiler APIs.
		"compiler_island_literal_loop_native_v2_test.go": true,

		// This test needs package-private compiler APIs: closed source snapshots.
		"compiler_checked_source_closed_v2_test.go": true,

		// This test needs package-private compiler APIs: checked source receipts.
		"compiler_checked_source_receipt_v1_test.go": true,

		// This test needs package-private compiler APIs.
		"compiler_checked_source_strict_json_ingress_v4_test.go": true,

		// This test needs package-private compiler APIs: explicit source receipts.
		"compiler_explicit_island_source_receipt_v2_test.go": true,

		// This test needs package-private compiler APIs: checked route snapshots.
		"compiler_explicit_island_static_route_v2_test.go": true,

		// This test needs package-private compiler APIs: optimizer proof tickets.
		"compiler_guarded_consume_view_optimizer_v3_test.go": true,

		// This test needs package-private compiler APIs: fresh loop output fences.
		"compiler_loop_current_owner_fresh_final_v1_test.go": true,

		// This test needs package-private compiler APIs: source IR permits.
		"compiler_loop_current_owner_native_candidate_v1_test.go": true,

		// This test needs package-private compiler APIs: checked fixture permits.
		"compiler_loop_current_owner_native_fixture_v1_test.go": true,

		// This test needs package-private compiler APIs: provider and image factories.
		"compiler_loop_current_owner_native_link_v1_test.go": true,

		// This test needs package-private compiler APIs: source object permits.
		"compiler_loop_current_owner_native_source_objects_v1_test.go": true,

		// This test needs package-private compiler APIs: prepared lowering fences.
		"compiler_loop_current_owner_quarantine_v1_test.go": true,

		// This test needs package-private compiler APIs: checked collection products.
		"compiler_memory_auto_collection_product_v3_test.go": true,

		// This test needs package-private compiler APIs: the closed Island classifier.
		"compiler_memory_auto_island_product_v2_test.go": true,

		// This test needs package-private compiler APIs: grouped type formatters.
		"collection_optional_formatter_v4_test.go": true,

		// This test needs package-private compiler APIs: checked P68 witnesses.
		"compiler_p68_source_witness_v3_test.go": true,

		// This test needs package-private compiler APIs: authenticated link fixtures.
		"compiler_standalone_static_e2e_test.go": true,

		// This test needs package-private compiler APIs: Auto route and object closure.
		"memory_runtime_auto_test.go": true,

		// This test needs package-private compiler APIs: the unselected async origin.
		"compiler_async_authority_origin_v3_test.go": true,

		// This test needs package-private compiler APIs: checked Task authority inputs.
		"compiler_task_authority_origin_v3_test.go": true,
	}

	matches, err := filepath.Glob(filepath.Join(root, "compiler", "*_test.go"))
	if err != nil {
		t.Fatalf("glob compiler root tests: %v", err)
	}

	var unexpected []string
	for _, match := range matches {
		name := filepath.Base(match)
		if !allowed[name] {
			unexpected = append(unexpected, filepath.Join("compiler", name))
		}
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		t.Fatalf(
			("compiler root tests must move under compiler/tests or be " +
				"documented in compiler/tests/README.md: %s"),
			strings.Join(unexpected, ", "),
		)
	}

	readmePath := filepath.Join(root, "compiler", "tests", "README.md")
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("read compiler/tests README: %v", err)
	}
	for name := range allowed {
		if !strings.Contains(string(readme), "`"+name+"`") {
			t.Fatalf(
				"compiler root test exception %s must be documented in compiler/tests/README.md",
				name,
			)
		}
	}
}
