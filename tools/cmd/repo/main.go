// Command repo runs maintained repository and release tools.
package main

import (
	"fmt"
	"os"
	"slices"
	compiler_production_smoke "tetra_language/tools/internal/repocmd/compiler-production-smoke"
	command2 "tetra_language/tools/internal/repocmd/distributed-actor-runtime-smoke"
	dump_project "tetra_language/tools/internal/repocmd/dump-project"
	gen_docs "tetra_language/tools/internal/repocmd/gen-docs"
	gen_manifest "tetra_language/tools/internal/repocmd/gen-manifest"
	measure_actor_parity "tetra_language/tools/internal/repocmd/measure-actor-parity"
	memory_fuzz_short "tetra_language/tools/internal/repocmd/memory-fuzz-short"
	memory_production_smoke "tetra_language/tools/internal/repocmd/memory-production-smoke"
	native_ui_runtime_smoke "tetra_language/tools/internal/repocmd/native-ui-runtime-smoke"
	p74_dual_conformance "tetra_language/tools/internal/repocmd/p74-dual-conformance"
	parallel_production_smoke "tetra_language/tools/internal/repocmd/parallel-production-smoke"
	platform_ui_runtime_smoke "tetra_language/tools/internal/repocmd/platform-ui-runtime-smoke"
	ram_contract_fuzz_short "tetra_language/tools/internal/repocmd/ram-contract-fuzz-short"
	run_gate "tetra_language/tools/internal/repocmd/run-gate"
	smoke_report_to_checklist "tetra_language/tools/internal/repocmd/smoke-report-to-checklist"
	surface_electron_comparison "tetra_language/tools/internal/repocmd/surface-electron-comparison"
	surface_native_host_report "tetra_language/tools/internal/repocmd/surface-native-host-report"
	surface_package_report "tetra_language/tools/internal/repocmd/surface-package-report"
	surface_perf_smoke "tetra_language/tools/internal/repocmd/surface-perf-smoke"
	surface_visual_diff "tetra_language/tools/internal/repocmd/surface-visual-diff"
	tetra_trust_provision_v1 "tetra_language/tools/internal/repocmd/tetra-trust-provision-v1"
	ui_production_runtime_smoke "tetra_language/tools/internal/repocmd/ui-production-runtime-smoke"
	ui_toolkit_core_smoke "tetra_language/tools/internal/repocmd/ui-toolkit-core-smoke"
	command24 "tetra_language/tools/internal/repocmd/validate-actions-availability"
	command25 "tetra_language/tools/internal/repocmd/validate-actions-startup-blocker"
	validate_actor_capabilities "tetra_language/tools/internal/repocmd/validate-actor-capabilities"
	validate_actor_claim_state "tetra_language/tools/internal/repocmd/validate-actor-claim-state"
	command28 "tetra_language/tools/internal/repocmd/validate-actor-runtime-foundation"
	command29 "tetra_language/tools/internal/repocmd/validate-actor-system-messages"
	validate_api_docs "tetra_language/tools/internal/repocmd/validate-api-docs"
	validate_artifact_hashes "tetra_language/tools/internal/repocmd/validate-artifact-hashes"
	validate_compiler_production "tetra_language/tools/internal/repocmd/validate-compiler-production"
	validate_copy_blockers "tetra_language/tools/internal/repocmd/validate-copy-blockers"
	command34 "tetra_language/tools/internal/repocmd/validate-cross-platform-ui-runtime"
	validate_diagnostic "tetra_language/tools/internal/repocmd/validate-diagnostic"
	command36 "tetra_language/tools/internal/repocmd/validate-distributed-actor-runtime"
	validate_doctor "tetra_language/tools/internal/repocmd/validate-doctor"
	validate_eco_lock "tetra_language/tools/internal/repocmd/validate-eco-lock"
	validate_eco_materialization "tetra_language/tools/internal/repocmd/validate-eco-materialization"
	validate_eco_mirror "tetra_language/tools/internal/repocmd/validate-eco-mirror"
	validate_eco_needmap "tetra_language/tools/internal/repocmd/validate-eco-needmap"
	validate_eco_publish "tetra_language/tools/internal/repocmd/validate-eco-publish"
	validate_eco_seed "tetra_language/tools/internal/repocmd/validate-eco-seed"
	validate_eco_trust "tetra_language/tools/internal/repocmd/validate-eco-trust"
	validate_eco_unpack "tetra_language/tools/internal/repocmd/validate-eco-unpack"
	validate_eco_vault "tetra_language/tools/internal/repocmd/validate-eco-vault"
	validate_features "tetra_language/tools/internal/repocmd/validate-features"
	validate_flow_only "tetra_language/tools/internal/repocmd/validate-flow-only"
	validate_formats "tetra_language/tools/internal/repocmd/validate-formats"
	validate_fuzz_summary "tetra_language/tools/internal/repocmd/validate-fuzz-summary"
	validate_heap_blockers "tetra_language/tools/internal/repocmd/validate-heap-blockers"
	validate_island_proof "tetra_language/tools/internal/repocmd/validate-island-proof"
	command52 "tetra_language/tools/internal/repocmd/validate-linux-native-targets"
	validate_lsp_smoke "tetra_language/tools/internal/repocmd/validate-lsp-smoke"
	validate_lsp_stdio "tetra_language/tools/internal/repocmd/validate-lsp-stdio"
	validate_macos_ui_runtime "tetra_language/tools/internal/repocmd/validate-macos-ui-runtime"
	validate_manifest "tetra_language/tools/internal/repocmd/validate-manifest"
	command57 "tetra_language/tools/internal/repocmd/validate-memory-100-prod-stable"
	validate_memory_closure_v2 "tetra_language/tools/internal/repocmd/validate-memory-closure-v2"
	validate_memory_core_v2 "tetra_language/tools/internal/repocmd/validate-memory-core-v2"
	validate_memory_fuzz_oracle "tetra_language/tools/internal/repocmd/validate-memory-fuzz-oracle"
	validate_memory_gates "tetra_language/tools/internal/repocmd/validate-memory-gates"
	validate_memory_grade_report "tetra_language/tools/internal/repocmd/validate-memory-grade-report"
	command63 "tetra_language/tools/internal/repocmd/validate-memory-islands-surface-production"
	validate_memory_production "tetra_language/tools/internal/repocmd/validate-memory-production"
	validate_native_ui_runtime "tetra_language/tools/internal/repocmd/validate-native-ui-runtime"
	validate_native_ui_smoke "tetra_language/tools/internal/repocmd/validate-native-ui-smoke"
	validate_ownership_audit "tetra_language/tools/internal/repocmd/validate-ownership-audit"
	validate_parallel_production "tetra_language/tools/internal/repocmd/validate-parallel-production"
	validate_performance_report "tetra_language/tools/internal/repocmd/validate-performance-report"
	command69 "tetra_language/tools/internal/repocmd/validate-post-v04-production-audit"
	validate_proof_store_summary "tetra_language/tools/internal/repocmd/validate-proof-store-summary"
	command71 "tetra_language/tools/internal/repocmd/validate-ram-contract-fuzz-oracle"
	command72 "tetra_language/tools/internal/repocmd/validate-ram-contract-release"
	validate_ram_contract_report "tetra_language/tools/internal/repocmd/validate-ram-contract-report"
	command74 "tetra_language/tools/internal/repocmd/validate-release-gate-summary"
	validate_release_state "tetra_language/tools/internal/repocmd/validate-release-state"
	validate_residual_risks "tetra_language/tools/internal/repocmd/validate-residual-risks"
	validate_safety_readiness "tetra_language/tools/internal/repocmd/validate-safety-readiness"
	validate_smoke_list "tetra_language/tools/internal/repocmd/validate-smoke-list"
	command79 "tetra_language/tools/internal/repocmd/validate-surface-block-contract"
	command80 "tetra_language/tools/internal/repocmd/validate-surface-block-examples"
	command81 "tetra_language/tools/internal/repocmd/validate-surface-block-report"
	validate_surface_claims "tetra_language/tools/internal/repocmd/validate-surface-claims"
	command83 "tetra_language/tools/internal/repocmd/validate-surface-crash-report"
	validate_surface_dev_report "tetra_language/tools/internal/repocmd/validate-surface-dev-report"
	command85 "tetra_language/tools/internal/repocmd/validate-surface-dev-workflow"
	command86 "tetra_language/tools/internal/repocmd/validate-surface-electron-comparison-report"
	command87 "tetra_language/tools/internal/repocmd/validate-surface-example-suite"
	command88 "tetra_language/tools/internal/repocmd/validate-surface-final-readiness"
	validate_surface_i18n "tetra_language/tools/internal/repocmd/validate-surface-i18n"
	validate_surface_i18n_report "tetra_language/tools/internal/repocmd/validate-surface-i18n-report"
	validate_surface_inspector "tetra_language/tools/internal/repocmd/validate-surface-inspector"
	validate_surface_ipc_report "tetra_language/tools/internal/repocmd/validate-surface-ipc-report"
	command93 "tetra_language/tools/internal/repocmd/validate-surface-migration-report"
	command94 "tetra_language/tools/internal/repocmd/validate-surface-morph-gate-summary"
	command95 "tetra_language/tools/internal/repocmd/validate-surface-morph-report"
	validate_surface_package "tetra_language/tools/internal/repocmd/validate-surface-package"
	command97 "tetra_language/tools/internal/repocmd/validate-surface-package-report"
	validate_surface_perf_report "tetra_language/tools/internal/repocmd/validate-surface-perf-report"
	command99 "tetra_language/tools/internal/repocmd/validate-surface-performance-budget"
	validate_surface_prod_claim "tetra_language/tools/internal/repocmd/validate-surface-prod-claim"
	command101 "tetra_language/tools/internal/repocmd/validate-surface-product-slice"
	command102 "tetra_language/tools/internal/repocmd/validate-surface-product-summary"
	command103 "tetra_language/tools/internal/repocmd/validate-surface-reference-apps"
	command104 "tetra_language/tools/internal/repocmd/validate-surface-release-state"
	command105 "tetra_language/tools/internal/repocmd/validate-surface-renderer-report"
	validate_surface_runtime "tetra_language/tools/internal/repocmd/validate-surface-runtime"
	command107 "tetra_language/tools/internal/repocmd/validate-surface-security-report"
	command108 "tetra_language/tools/internal/repocmd/validate-surface-template-smoke"
	validate_surface_token_graph "tetra_language/tools/internal/repocmd/validate-surface-token-graph"
	command110 "tetra_language/tools/internal/repocmd/validate-surface-visual-report"
	command111 "tetra_language/tools/internal/repocmd/validate-surface-widget-migration"
	validate_surface2_truth "tetra_language/tools/internal/repocmd/validate-surface2-truth"
	command113 "tetra_language/tools/internal/repocmd/validate-target-host-evidence-request"
	validate_targets "tetra_language/tools/internal/repocmd/validate-targets"
	validate_techempower_report "tetra_language/tools/internal/repocmd/validate-techempower-report"
	validate_test_all_summary "tetra_language/tools/internal/repocmd/validate-test-all-summary"
	validate_test_report "tetra_language/tools/internal/repocmd/validate-test-report"
	validate_toolchain_lock "tetra_language/tools/internal/repocmd/validate-toolchain-lock"
	command119 "tetra_language/tools/internal/repocmd/validate-toon-v33-conformance"
	validate_trust_bootstrap_v1 "tetra_language/tools/internal/repocmd/validate-trust-bootstrap-v1"
	command121 "tetra_language/tools/internal/repocmd/validate-ui-production-runtime"
	validate_ui_toolkit_core "tetra_language/tools/internal/repocmd/validate-ui-toolkit-core"
	command123 "tetra_language/tools/internal/repocmd/validate-v0-4-completion-audit"
	validate_v0_4_readiness "tetra_language/tools/internal/repocmd/validate-v0-4-readiness"
	command125 "tetra_language/tools/internal/repocmd/validate-v0-4-readiness-blockers"
	validate_v0_4_release_state "tetra_language/tools/internal/repocmd/validate-v0-4-release-state"
	validate_v1_profiles "tetra_language/tools/internal/repocmd/validate-v1-profiles"
	command128 "tetra_language/tools/internal/repocmd/validate-validation-pipeline-coverage"
	validate_wasi_smoke_report "tetra_language/tools/internal/repocmd/validate-wasi-smoke-report"
	validate_wasm_imports "tetra_language/tools/internal/repocmd/validate-wasm-imports"
	validate_web_ui_smoke "tetra_language/tools/internal/repocmd/validate-web-ui-smoke"
	validate_windows_ui_runtime "tetra_language/tools/internal/repocmd/validate-windows-ui-runtime"
	verify_docs "tetra_language/tools/internal/repocmd/verify-docs"
	verify_trace_isolation_build "tetra_language/tools/internal/repocmd/verify-trace-isolation-build"
	command135 "tetra_language/tools/internal/repocmd/verify-trace-isolation-runtime"
)

var commands = map[string]func(){
	"compiler-production-smoke":                   compiler_production_smoke.Main,
	"distributed-actor-runtime-smoke":             command2.Main,
	"dump-project":                                dump_project.Main,
	"gen-docs":                                    gen_docs.Main,
	"gen-manifest":                                gen_manifest.Main,
	"measure-actor-parity":                        measure_actor_parity.Main,
	"memory-fuzz-short":                           memory_fuzz_short.Main,
	"memory-production-smoke":                     memory_production_smoke.Main,
	"native-ui-runtime-smoke":                     native_ui_runtime_smoke.Main,
	"p74-dual-conformance":                        p74_dual_conformance.Main,
	"parallel-production-smoke":                   parallel_production_smoke.Main,
	"platform-ui-runtime-smoke":                   platform_ui_runtime_smoke.Main,
	"ram-contract-fuzz-short":                     ram_contract_fuzz_short.Main,
	"run-gate":                                    run_gate.Main,
	"smoke-report-to-checklist":                   smoke_report_to_checklist.Main,
	"surface-electron-comparison":                 surface_electron_comparison.Main,
	"surface-native-host-report":                  surface_native_host_report.Main,
	"surface-package-report":                      surface_package_report.Main,
	"surface-perf-smoke":                          surface_perf_smoke.Main,
	"surface-visual-diff":                         surface_visual_diff.Main,
	"tetra-trust-provision-v1":                    tetra_trust_provision_v1.Main,
	"ui-production-runtime-smoke":                 ui_production_runtime_smoke.Main,
	"ui-toolkit-core-smoke":                       ui_toolkit_core_smoke.Main,
	"validate-actions-availability":               command24.Main,
	"validate-actions-startup-blocker":            command25.Main,
	"validate-actor-capabilities":                 validate_actor_capabilities.Main,
	"validate-actor-claim-state":                  validate_actor_claim_state.Main,
	"validate-actor-runtime-foundation":           command28.Main,
	"validate-actor-system-messages":              command29.Main,
	"validate-api-docs":                           validate_api_docs.Main,
	"validate-artifact-hashes":                    validate_artifact_hashes.Main,
	"validate-compiler-production":                validate_compiler_production.Main,
	"validate-copy-blockers":                      validate_copy_blockers.Main,
	"validate-cross-platform-ui-runtime":          command34.Main,
	"validate-diagnostic":                         validate_diagnostic.Main,
	"validate-distributed-actor-runtime":          command36.Main,
	"validate-doctor":                             validate_doctor.Main,
	"validate-eco-lock":                           validate_eco_lock.Main,
	"validate-eco-materialization":                validate_eco_materialization.Main,
	"validate-eco-mirror":                         validate_eco_mirror.Main,
	"validate-eco-needmap":                        validate_eco_needmap.Main,
	"validate-eco-publish":                        validate_eco_publish.Main,
	"validate-eco-seed":                           validate_eco_seed.Main,
	"validate-eco-trust":                          validate_eco_trust.Main,
	"validate-eco-unpack":                         validate_eco_unpack.Main,
	"validate-eco-vault":                          validate_eco_vault.Main,
	"validate-features":                           validate_features.Main,
	"validate-flow-only":                          validate_flow_only.Main,
	"validate-formats":                            validate_formats.Main,
	"validate-fuzz-summary":                       validate_fuzz_summary.Main,
	"validate-heap-blockers":                      validate_heap_blockers.Main,
	"validate-island-proof":                       validate_island_proof.Main,
	"validate-linux-native-targets":               command52.Main,
	"validate-lsp-smoke":                          validate_lsp_smoke.Main,
	"validate-lsp-stdio":                          validate_lsp_stdio.Main,
	"validate-macos-ui-runtime":                   validate_macos_ui_runtime.Main,
	"validate-manifest":                           validate_manifest.Main,
	"validate-memory-100-prod-stable":             command57.Main,
	"validate-memory-closure-v2":                  validate_memory_closure_v2.Main,
	"validate-memory-core-v2":                     validate_memory_core_v2.Main,
	"validate-memory-fuzz-oracle":                 validate_memory_fuzz_oracle.Main,
	"validate-memory-gates":                       validate_memory_gates.Main,
	"validate-memory-grade-report":                validate_memory_grade_report.Main,
	"validate-memory-islands-surface-production":  command63.Main,
	"validate-memory-production":                  validate_memory_production.Main,
	"validate-native-ui-runtime":                  validate_native_ui_runtime.Main,
	"validate-native-ui-smoke":                    validate_native_ui_smoke.Main,
	"validate-ownership-audit":                    validate_ownership_audit.Main,
	"validate-parallel-production":                validate_parallel_production.Main,
	"validate-performance-report":                 validate_performance_report.Main,
	"validate-post-v04-production-audit":          command69.Main,
	"validate-proof-store-summary":                validate_proof_store_summary.Main,
	"validate-ram-contract-fuzz-oracle":           command71.Main,
	"validate-ram-contract-release":               command72.Main,
	"validate-ram-contract-report":                validate_ram_contract_report.Main,
	"validate-release-gate-summary":               command74.Main,
	"validate-release-state":                      validate_release_state.Main,
	"validate-residual-risks":                     validate_residual_risks.Main,
	"validate-safety-readiness":                   validate_safety_readiness.Main,
	"validate-smoke-list":                         validate_smoke_list.Main,
	"validate-surface-block-contract":             command79.Main,
	"validate-surface-block-examples":             command80.Main,
	"validate-surface-block-report":               command81.Main,
	"validate-surface-claims":                     validate_surface_claims.Main,
	"validate-surface-crash-report":               command83.Main,
	"validate-surface-dev-report":                 validate_surface_dev_report.Main,
	"validate-surface-dev-workflow":               command85.Main,
	"validate-surface-electron-comparison-report": command86.Main,
	"validate-surface-example-suite":              command87.Main,
	"validate-surface-final-readiness":            command88.Main,
	"validate-surface-i18n":                       validate_surface_i18n.Main,
	"validate-surface-i18n-report":                validate_surface_i18n_report.Main,
	"validate-surface-inspector":                  validate_surface_inspector.Main,
	"validate-surface-ipc-report":                 validate_surface_ipc_report.Main,
	"validate-surface-migration-report":           command93.Main,
	"validate-surface-morph-gate-summary":         command94.Main,
	"validate-surface-morph-report":               command95.Main,
	"validate-surface-package":                    validate_surface_package.Main,
	"validate-surface-package-report":             command97.Main,
	"validate-surface-perf-report":                validate_surface_perf_report.Main,
	"validate-surface-performance-budget":         command99.Main,
	"validate-surface-prod-claim":                 validate_surface_prod_claim.Main,
	"validate-surface-product-slice":              command101.Main,
	"validate-surface-product-summary":            command102.Main,
	"validate-surface-reference-apps":             command103.Main,
	"validate-surface-release-state":              command104.Main,
	"validate-surface-renderer-report":            command105.Main,
	"validate-surface-runtime":                    validate_surface_runtime.Main,
	"validate-surface-security-report":            command107.Main,
	"validate-surface-template-smoke":             command108.Main,
	"validate-surface-token-graph":                validate_surface_token_graph.Main,
	"validate-surface-visual-report":              command110.Main,
	"validate-surface-widget-migration":           command111.Main,
	"validate-surface2-truth":                     validate_surface2_truth.Main,
	"validate-target-host-evidence-request":       command113.Main,
	"validate-targets":                            validate_targets.Main,
	"validate-techempower-report":                 validate_techempower_report.Main,
	"validate-test-all-summary":                   validate_test_all_summary.Main,
	"validate-test-report":                        validate_test_report.Main,
	"validate-toolchain-lock":                     validate_toolchain_lock.Main,
	"validate-toon-v33-conformance":               command119.Main,
	"validate-trust-bootstrap-v1":                 validate_trust_bootstrap_v1.Main,
	"validate-ui-production-runtime":              command121.Main,
	"validate-ui-toolkit-core":                    validate_ui_toolkit_core.Main,
	"validate-v0-4-completion-audit":              command123.Main,
	"validate-v0-4-readiness":                     validate_v0_4_readiness.Main,
	"validate-v0-4-readiness-blockers":            command125.Main,
	"validate-v0-4-release-state":                 validate_v0_4_release_state.Main,
	"validate-v1-profiles":                        validate_v1_profiles.Main,
	"validate-validation-pipeline-coverage":       command128.Main,
	"validate-wasi-smoke-report":                  validate_wasi_smoke_report.Main,
	"validate-wasm-imports":                       validate_wasm_imports.Main,
	"validate-web-ui-smoke":                       validate_web_ui_smoke.Main,
	"validate-windows-ui-runtime":                 validate_windows_ui_runtime.Main,
	"verify-docs":                                 verify_docs.Main,
	"verify-trace-isolation-build":                verify_trace_isolation_build.Main,
	"verify-trace-isolation-runtime":              command135.Main,
}

func main() {
	if len(os.Args) < 2 || os.Args[1] == "--help" {
		names := make([]string, 0, len(commands))
		for name := range commands {
			names = append(names, name)
		}
		slices.Sort(names)
		fmt.Println("Usage: repo COMMAND [arguments]")
		for _, name := range names {
			fmt.Println(" ", name)
		}
		return
	}
	name := os.Args[1]
	run, ok := commands[name]
	if !ok {
		fmt.Fprintln(os.Stderr, "repo: unknown command:", name)
		os.Exit(2)
	}
	os.Args = os.Args[1:]
	run()
}
