// Package contractpath reconstructs the path spellings used by frozen v1 contracts.
package contractpath

import "strings"

// Legacy projects the path migration in 96a27caae back onto the signed input.
// Callers must still check the complete result against the original digest.
func Legacy(document string, raw []byte) []byte {
	text := hierarchy.Replace(string(raw))
	if document == "supervisor_factory_registry_v1.md" {
		text = strings.ReplaceAll(text, "memrt/linux_x64.go", "memrt/linux_x64_v2.go")
	}
	if document == "memory_language_api_v1.md" {
		text = strings.Replace(text, "docs/spec/memory/islands.md", "docs/spec/islands.md", 1)
	}
	return []byte(filenames.Replace(text))
}

var hierarchy = strings.NewReplacer(
	"compiler/runtime/wire ", "compiler/runtime/wire ",
	"compiler/link/runtime/release", "compiler/link/runtime/release",
	"compiler/frontend/syntax/", "compiler/internal/frontend/",
	"compiler/runtime/", "compiler/internal/",
	"compiler/codegen/", "compiler/internal/",
	"compiler/ir/", "compiler/internal/",
	"compiler/link/", "compiler/internal/",
	"compiler/sema/", "compiler/internal/",
	"compiler/driver/", "compiler/internal/",
	"compiler/frontend/", "compiler/internal/",
	"docs/spec/flow/flow_syntax_v1.md", "docs/spec/flow_syntax_v1.md",
	"examples/apps/surface/", "examples/surface/",
	"scripts/release/verify-seccomp-program-v2.py",
	"scripts/release/v1_0/verify-seccomp-program-v2.py",
	"scripts/release/security-review.sh", "scripts/release/v1_0/security-review.sh",
	"scripts/release/gate.sh", "scripts/release/v1_0/gate.sh",
)

var filenames = strings.NewReplacer(
	"linux_x64_domain_move.go", "linux_x64_v2_domain_move.go",
	"linux_x64_worker.go", "linux_x64_v2_worker.go",
	"memory_runtime.go", "memory_runtime_v2.go",
	"memrt_worker_tls_control.go", "memrt_worker_tls_control_v1.go",
	"generated_linux_x64.go", "generated_linux_x64_v1.go",
	"generated_denials.go", "generated_denials_v1.go",
	"surface_host.go", "surface_host_v2.go",
	"surface_host_test.go", "surface_host_v2_test.go",
	"runtimeabi/surface_text.go", "runtimeabi/surface_text_v1.go",
	"surfacetext/document.go", "surfacetext/document_v1.go",
	"surfacetext/document_test.go", "surfacetext/document_v1_test.go",
)
