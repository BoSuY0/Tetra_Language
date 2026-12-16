package verifydocs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler"
)

func verifyStableModuleDocs(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		lines := strings.Split(string(raw), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if !strings.HasPrefix(trimmed, "//") {
				return fmt.Errorf("%s: missing stable module docs comment", path)
			}
			break
		}
	}
	return nil
}

func verifyStableModuleExamples(paths []string) error {
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		example := stableModuleExamplePath(name)
		if example == "" {
			return fmt.Errorf("%s: no stable module example mapping for %q", path, name)
		}
		raw, err := os.ReadFile(example)
		if err != nil {
			return fmt.Errorf(
				"%s: missing stable module example %q: %v",
				path,
				example,
				err,
			)
		}
		moduleRef, err := stdlibDeclaredModule(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(raw), moduleRef) {
			return fmt.Errorf(
				"%s: stable module example %q does not reference %q",
				path,
				example,
				moduleRef,
			)
		}
	}
	return nil
}

func stableModuleExamplePath(moduleName string) string {
	switch moduleName {
	case "aead",
		"aes256_gcm",
		"chacha20_poly1305",
		"wire":
		return filepath.FromSlash("examples/cli/stdlib/authenticated_encryption.tetra")
	case "fs",
		"path",
		"buffered":
		return filepath.FromSlash("examples/cli/stdlib/buffered_io.tetra")
	case "futex",
		"mpsc",
		"thread":
		return filepath.FromSlash("examples/cli/stdlib/channel_contention.tetra")
	case "storage",
		"vector":
		return filepath.FromSlash("examples/cli/stdlib/collection_growth.tetra")
	case "hkdf",
		"sha256",
		"sha512":
		return filepath.FromSlash("examples/cli/stdlib/crypto_digests.tetra")
	case "value",
		"string":
		return filepath.FromSlash("examples/cli/stdlib/data.tetra")
	case "socket":
		return filepath.FromSlash("examples/cli/stdlib/datagram_unix.tetra")
	case "ed25519":
		return filepath.FromSlash("examples/cli/stdlib/ed25519.tetra")
	case "resolver",
		"environment":
		return filepath.FromSlash("examples/cli/stdlib/environment_resolver.tetra")
	case "os":
		return filepath.FromSlash("examples/cli/stdlib/files.tetra")
	case "fmt":
		return filepath.FromSlash("examples/cli/stdlib/format.tetra")
	case "date",
		"encode",
		"message":
		return filepath.FromSlash("examples/cli/stdlib/http_message.tetra")
	case "session",
		"transport":
		return filepath.FromSlash("examples/cli/stdlib/http_session.tetra")
	case "codec",
		"tls":
		return filepath.FromSlash("examples/cli/stdlib/https_json_client.tetra")
	case "client",
		"pool":
		return filepath.FromSlash("examples/cli/stdlib/https_json_server.tetra")
	case "stream":
		return filepath.FromSlash("examples/cli/stdlib/json_stream.tetra")
	case "real":
		return filepath.FromSlash("examples/cli/stdlib/math_real.tetra")
	case "base64",
		"btree_pages",
		"owned_btree",
		"aes256",
		"edwards25519",
		"field25519",
		"ghash",
		"poly1305",
		"random",
		"scalar25519",
		"scratch",
		"channel",
		"mesh",
		"request_line",
		"exponential",
		"trigonometry",
		"poll",
		"argv",
		"scram",
		"decimal_float",
		"utf8",
		"futex_sys",
		"ring",
		"native_futex",
		"calendar":
		return filepath.FromSlash("examples/cli/stdlib/module_contracts.tetra")
	case "hash",
		"owned_hash":
		return filepath.FromSlash("examples/cli/stdlib/owned_hash.tetra")
	case "heap",
		"order":
		return filepath.FromSlash("examples/cli/stdlib/owned_heap.tetra")
	case "cli":
		return filepath.FromSlash("examples/cli/stdlib/owned_text.tetra")
	case "capture",
		"process":
		return filepath.FromSlash("examples/cli/stdlib/process.tetra")
	case "btree",
		"deque":
		return filepath.FromSlash("examples/cli/stdlib/production_collections.tetra")
	case "scoped":
		return filepath.FromSlash("examples/cli/stdlib/scoped_channels.tetra")
	case "locks",
		"primitives":
		return filepath.FromSlash("examples/cli/stdlib/synchronization.tetra")
	case "actors":
		return filepath.FromSlash("examples/actors/core_actors_smoke.tetra")
	case "accessibility", "block", "component", "draw", "morph", "style":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/surface/core_%s_smoke.tetra", moduleName),
		)
	case "async":
		return filepath.FromSlash("examples/actors/async/core_async_smoke.tetra")
	case "capability":
		return filepath.FromSlash("examples/cli/core/memory/core_memory_smoke.tetra")
	case "collections", "json", "math", "serialization", "slices", "strings":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/data/core_%s_smoke.tetra", moduleName),
		)
	case "crypto", "memory":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/memory/core_%s_smoke.tetra", moduleName),
		)
	case "filesystem", "http", "io", "net", "networking", "time":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/platform/core_%s_smoke.tetra", moduleName),
		)
	case "i18n", "surface", "surface_app", "surface_app_shell", "surface_runtime", "text",
		"widgets":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/surface_app/core_%s_smoke.tetra", moduleName),
		)
	case "assets", "scene", "surface_frame", "surface_gpu",
		"surface_headless_host_v2", "surface_headless_v2",
		"surface_host_runtime_v2", "surface_host_v2", "surface_inspector_v2",
		"surface_loop", "surface_motion", "surface_prepared_raster_plan",
		"surface_presenter_v2", "surface_presenter_vulkan_v2", "surface_reload",
		"surface_render_domain", "surface_renderer", "surface_text_frame",
		"text_document_v1", "text_editor", "text_history_v1", "text_snapshot_v1":
		return filepath.FromSlash("examples/cli/core/surface/core_surface2_smoke.tetra")
	case "postgres", "sync", "testing":
		return filepath.FromSlash(
			fmt.Sprintf("examples/cli/core/runtime/core_%s_smoke.tetra", moduleName),
		)
	case "relations", "supervisor", "task_payload_v1", "task_scope",
		"typed_actor_v1", "typed_send_v1":
		return filepath.FromSlash("examples/actors/core_actor_contracts_smoke.tetra")
	default:
		return filepath.FromSlash(
			fmt.Sprintf("examples/core_%s_smoke.tetra", moduleName),
		)
	}
}

func stableModuleExamplePaths(modulePaths []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, path := range modulePaths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		example := stableModuleExamplePath(name)
		if example == "" {
			continue
		}
		if _, ok := seen[example]; ok {
			continue
		}
		seen[example] = struct{}{}
		out = append(out, example)
	}
	sort.Strings(out)
	return out
}

func verifyStdlibModulePaths(stablePaths []string, experimentalPaths []string) error {
	for _, path := range stablePaths {
		if err := verifyStdlibModulePath(path, "core", "lib.core.", true); err != nil {
			return err
		}
	}
	for _, path := range experimentalPaths {
		if err := verifyStdlibModulePath(path, "experimental", "lib.experimental.", false); err != nil {
			return err
		}
	}
	return nil
}

func verifyStdlibModulePath(
	path string,
	wantDir string,
	wantPrefix string,
	stable bool,
) error {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if !validStdlibLeafName(name) {
		return fmt.Errorf("%s: invalid stdlib module leaf name %q", path, name)
	}
	if stable && hasStableVersionSuffix(name) &&
		!isFrozenSurfaceProtocolModule(name) {
		return fmt.Errorf(
			"%s: stable module name must not contain version suffix: %q",
			path,
			name,
		)
	}
	rel, ok := stdlibModuleRelPath(path, wantDir)
	if !ok {
		return fmt.Errorf("%s: expected path under lib/%s", path, wantDir)
	}
	parts := strings.Split(rel, "/")
	nested, known := stableNestedModuleForRelPath(rel)
	if len(parts) > 2 && !(stable && known) {
		return fmt.Errorf(
			"%s: unregistered nested module under lib/%s",
			path,
			wantDir,
		)
	}
	if len(parts) == 2 && parts[0] != name {
		parent := filepath.Base(filepath.Dir(path))
		if parent == "" || strings.HasSuffix(parent, ".parts") {
			return fmt.Errorf(
				"%s: expected bucketed module path under lib/%s",
				path,
				wantDir,
			)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	want := wantPrefix + name
	if stable && known {
		want = nested
	}
	if file.Module != want {
		return fmt.Errorf("%s: expected module %s, got %s", path, want, file.Module)
	}
	return nil
}

// These modules expose the frozen Surface 2 host protocol. Their suffix names
// the wire/host ABI generation, not an independently versioned stdlib API.
func isFrozenSurfaceProtocolModule(name string) bool {
	switch name {
	case "surface_headless_host_v2",
		"surface_headless_v2",
		"surface_host_runtime_v2",
		"surface_host_v2",
		"surface_inspector_v2",
		"surface_presenter_v2",
		"surface_presenter_vulkan_v2",
		"text_document_v1",
		"text_history_v1",
		"text_snapshot_v1",
		"task_payload_v1",
		"typed_actor_v1",
		"typed_send_v1":
		return true
	default:
		return false
	}
}

// Only registered paths have a nested import name. Other directories under
// lib/core group files without changing their public module names.
func stableNestedModuleForRelPath(rel string) (string, bool) {
	switch filepath.ToSlash(rel) {
	case "collections/btree.tetra",
		"collections/btree_pages.tetra",
		"collections/deque.tetra",
		"collections/hash.tetra",
		"collections/heap.tetra",
		"collections/order.tetra",
		"collections/owned_btree.tetra",
		"collections/owned_hash.tetra",
		"collections/storage.tetra",
		"collections/vector.tetra",
		"crypto/aead.tetra",
		"crypto/aes256.tetra",
		"crypto/aes256_gcm.tetra",
		"crypto/chacha20_poly1305.tetra",
		"crypto/ed25519.tetra",
		"crypto/edwards25519.tetra",
		"crypto/field25519.tetra",
		"crypto/ghash.tetra",
		"crypto/hkdf.tetra",
		"crypto/poly1305.tetra",
		"crypto/random.tetra",
		"crypto/scalar25519.tetra",
		"crypto/scratch.tetra",
		"crypto/sha256.tetra",
		"crypto/sha512.tetra",
		"econet/channel.tetra",
		"econet/mesh.tetra",
		"fs/path.tetra",
		"http/date.tetra",
		"http/encode.tetra",
		"http/message.tetra",
		"http/request_line.tetra",
		"http/session.tetra",
		"http/transport.tetra",
		"io/buffered.tetra",
		"json/codec.tetra",
		"json/stream.tetra",
		"json/value.tetra",
		"math/exponential.tetra",
		"math/real.tetra",
		"math/trigonometry.tetra",
		"net/poll.tetra",
		"net/resolver.tetra",
		"net/socket.tetra",
		"os/argv.tetra",
		"os/environment.tetra",
		"postgres/client.tetra",
		"postgres/pool.tetra",
		"postgres/scram.tetra",
		"process/capture.tetra",
		"string/decimal_float.tetra",
		"string/utf8.tetra",
		"sync/futex.tetra",
		"sync/futex_sys.tetra",
		"sync/locks.tetra",
		"sync/mpsc.tetra",
		"sync/mpsc/ring.tetra",
		"sync/mpsc/scoped.tetra",
		"sync/native_futex.tetra",
		"sync/primitives.tetra",
		"sync/thread.tetra",
		"time/calendar.tetra":
		path := strings.TrimSuffix(filepath.ToSlash(rel), ".tetra")
		return "lib.core." + strings.ReplaceAll(path, "/", "."), true
	case "surface/text_document_v1.tetra":
		return "lib.core.surface.text_document_v1", true
	case "surface/text_history_v1.tetra":
		return "lib.core.surface.text_history_v1", true
	case "surface/text_snapshot_v1.tetra":
		return "lib.core.surface.text_snapshot_v1", true
	case "widgets/text_editor.tetra":
		return "lib.core.widgets.text_editor", true
	case "actors/relations.tetra":
		return "lib.core.actors.relations", true
	case "actors/supervisor.tetra":
		return "lib.core.actors.supervisor", true
	case "actors/task_payload_v1.tetra":
		return "lib.core.actors.task_payload_v1", true
	case "actors/task_scope.tetra":
		return "lib.core.actors.task_scope", true
	case "actors/typed_actor_v1.tetra":
		return "lib.core.actors.typed_actor_v1", true
	case "actors/typed_send_v1.tetra":
		return "lib.core.actors.typed_send_v1", true
	default:
		return "", false
	}
}

func stdlibDeclaredModule(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s: %v", path, err)
	}
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		return "", fmt.Errorf("%s: %v", path, err)
	}
	if file.Module == "" {
		return "", fmt.Errorf("%s: missing module declaration", path)
	}
	return file.Module, nil
}

func stdlibModuleRelPath(path string, wantDir string) (string, bool) {
	clean := filepath.ToSlash(filepath.Clean(path))
	prefix := "lib/" + wantDir + "/"
	if strings.HasPrefix(clean, prefix) {
		return strings.TrimPrefix(clean, prefix), true
	}
	marker := "/" + prefix
	if index := strings.LastIndex(clean, marker); index >= 0 {
		return clean[index+len(marker):], true
	}
	return "", false
}

func validStdlibLeafName(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func hasStableVersionSuffix(name string) bool {
	for _, part := range strings.Split(name, "_") {
		if len(part) < 2 || part[0] != 'v' {
			continue
		}
		allDigits := true
		for _, r := range part[1:] {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}
	return false
}

func verifyStableExamplesDoNotImportExperimental(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		file, err := compiler.ParseFile(raw, path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		for _, imp := range file.Imports {
			if imp.Path == "lib.experimental" ||
				strings.HasPrefix(imp.Path, "lib.experimental.") {
				return fmt.Errorf(
					"%s: stable example imports experimental module %q",
					path,
					imp.Path,
				)
			}
		}
	}
	return nil
}

func verifyStableModuleEffectsMetadata(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		lines := strings.Split(string(raw), "\n")
		var metadata string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "module ") {
				break
			}
			if strings.HasPrefix(trimmed, "// Effects:") {
				metadata = strings.TrimSpace(strings.TrimPrefix(trimmed, "// Effects:"))
			}
		}
		if metadata == "" {
			return fmt.Errorf("%s: missing effects metadata", path)
		}
		metadataEffects, err := parseStableEffectsMetadata(path, metadata)
		if err != nil {
			return err
		}
		declaredEffects, err := stableModuleDeclaredEffects(path, raw)
		if err != nil {
			return err
		}
		if !sameEffectSet(metadataEffects, declaredEffects) {
			return fmt.Errorf(
				"%s: effects metadata mismatch: got %s want %s",
				path,
				formatEffectSet(metadataEffects),
				formatEffectSet(declaredEffects),
			)
		}
	}
	return nil
}

func verifyExperimentalModuleMirrors(paths []string) error {
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		text := string(raw)
		if !strings.Contains(text, "Experimental") ||
			!strings.Contains(text, "no stability guarantees") {
			return fmt.Errorf("%s: missing experimental stability disclaimer", path)
		}
		stableModule := "lib.core." + name
		if !strings.Contains(text, "Promotion note:") ||
			!strings.Contains(text, stableModule) {
			return fmt.Errorf("%s: missing promotion note for %s", path, stableModule)
		}
		file, err := compiler.ParseFile(raw, path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		foundStableImport := false
		for _, imp := range file.Imports {
			if imp.Path == stableModule {
				foundStableImport = true
				break
			}
		}
		if !foundStableImport {
			return fmt.Errorf(
				"%s: experimental mirror must import %s",
				path,
				stableModule,
			)
		}
	}
	return nil
}

func verifyStdlibGuide(
	path string,
	stablePaths []string,
	experimentalPaths []string,
) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	text := string(raw)
	stableRows := parseStdlibGuideStableRows(text)
	var errs []string
	for _, modulePath := range stablePaths {
		name := strings.TrimSuffix(filepath.Base(modulePath), filepath.Ext(modulePath))
		moduleName, err := stdlibDeclaredModule(modulePath)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		moduleImport := "import " + moduleName + " as "
		row, ok := stableRows[moduleImport]
		if !ok {
			errs = append(
				errs,
				fmt.Sprintf("missing stable guide row for %s", moduleName),
			)
			continue
		}
		expectedExample := stableModuleExamplePath(name)
		if !strings.Contains(row.example, expectedExample) {
			errs = append(
				errs,
				fmt.Sprintf(
					"%s example mismatch: got %q want %q",
					moduleName,
					row.example,
					expectedExample,
				),
			)
		}
		moduleRaw, err := os.ReadFile(modulePath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", modulePath, err))
			continue
		}
		declaredEffects, err := stableModuleDeclaredEffects(modulePath, moduleRaw)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		guideEffects, err := parseGuideEffectSet(path, row.effects)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if !sameEffectSet(guideEffects, declaredEffects) {
			errs = append(
				errs,
				fmt.Sprintf(
					"%s effects mismatch: got %s want %s",
					moduleName,
					formatEffectSet(guideEffects),
					formatEffectSet(declaredEffects),
				),
			)
		}
	}
	if len(experimentalPaths) > 0 &&
		!strings.Contains(text, "## Experimental Mirrors") {
		errs = append(errs, "missing experimental mirrors section")
	}
	for _, modulePath := range experimentalPaths {
		name := strings.TrimSuffix(filepath.Base(modulePath), filepath.Ext(modulePath))
		experimentalImport := "import lib.experimental." + name + " as "
		stableImport := "import lib.core." + name + " as "
		if !strings.Contains(text, experimentalImport) {
			errs = append(
				errs,
				fmt.Sprintf(
					"missing experimental guide row for lib.experimental.%s",
					name,
				),
			)
		}
		if !strings.Contains(text, stableImport) {
			errs = append(
				errs,
				fmt.Sprintf("missing stable replacement for lib.experimental.%s", name),
			)
		}
	}
	if len(experimentalPaths) > 0 &&
		(!strings.Contains(
			text,
			"Experimental mirror",
		) || !strings.Contains(
			text,
			"no stability guarantees",
		)) {
		errs = append(
			errs,
			"experimental mirrors section must state Experimental mirror and no stability guarantees",
		)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s: %s", path, strings.Join(errs, "; "))
	}
	return nil
}

type stdlibGuideStableRow struct {
	example string
	effects string
}

func parseStdlibGuideStableRows(text string) map[string]stdlibGuideStableRow {
	rows := map[string]stdlibGuideStableRow{}
	inStableTable := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") &&
			!strings.HasPrefix(trimmed, "## Stable Module Choices") {
			inStableTable = false
		}
		if trimmed == "| Need | Import | Example | Effects |" {
			inStableTable = true
			continue
		}
		if !inStableTable || !strings.HasPrefix(trimmed, "|") ||
			strings.Contains(trimmed, "---") {
			continue
		}
		cells := splitMarkdownTableRow(trimmed)
		if len(cells) != 4 {
			continue
		}
		importCell := strings.ReplaceAll(cells[1], "`", "")
		importStart := strings.Index(importCell, "import lib.core.")
		if importStart == -1 {
			continue
		}
		importText := importCell[importStart:]
		asIndex := strings.Index(importText, " as ")
		if asIndex == -1 {
			continue
		}
		importKey := importText[:asIndex+4]
		rows[importKey] = stdlibGuideStableRow{
			example: cells[2],
			effects: cells[3],
		}
	}
	for key, row := range parseStdlibGuideStableRecordRows(text) {
		rows[key] = row
	}
	return rows
}

func parseStdlibGuideStableRecordRows(text string) map[string]stdlibGuideStableRow {
	rows := map[string]stdlibGuideStableRow{}
	inStableSection := false
	var importText string
	var example string
	var effects string
	flush := func() {
		importCell := strings.ReplaceAll(importText, "`", "")
		importStart := strings.Index(importCell, "import lib.core.")
		if importStart == -1 {
			importText, example, effects = "", "", ""
			return
		}
		importValue := importCell[importStart:]
		asIndex := strings.Index(importValue, " as ")
		if asIndex != -1 && example != "" && effects != "" {
			rows[importValue[:asIndex+4]] = stdlibGuideStableRow{
				example: example,
				effects: effects,
			}
		}
		importText, example, effects = "", "", ""
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "## Stable Module Choices" {
			inStableSection = true
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			inStableSection = false
			continue
		}
		if !inStableSection {
			continue
		}
		if strings.HasPrefix(line, "- **Need:**") {
			flush()
			continue
		}
		if value, ok := stdlibGuideRecordValue(trimmed, "Import"); ok {
			importText = value
		}
		if value, ok := stdlibGuideRecordValue(trimmed, "Example"); ok {
			example = value
		}
		if value, ok := stdlibGuideRecordValue(trimmed, "Effects"); ok {
			effects = value
		}
	}
	flush()
	return rows
}

func stdlibGuideRecordValue(line string, field string) (string, bool) {
	prefix := "- **" + field + ":**"
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(line, prefix)), true
}

func splitMarkdownTableRow(row string) []string {
	trimmed := strings.Trim(row, "|")
	parts := strings.Split(trimmed, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func parseGuideEffectSet(path string, raw string) ([]string, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(raw, "`", ""))
	if strings.EqualFold(normalized, "none") {
		return nil, nil
	}
	effects := map[string]struct{}{}
	for _, part := range strings.Split(normalized, ",") {
		effect := strings.TrimSpace(part)
		if effect == "" {
			return nil, fmt.Errorf("%s: invalid guide effects %q", path, raw)
		}
		expanded, err := expandStableEffect(effect)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		for _, name := range expanded {
			effects[name] = struct{}{}
		}
	}
	return sortedEffectNames(effects), nil
}

func parseStableEffectsMetadata(path string, metadata string) ([]string, error) {
	if strings.EqualFold(metadata, "none") {
		return nil, nil
	}
	effects := map[string]struct{}{}
	for _, rawEffect := range strings.Split(metadata, ",") {
		effect := strings.TrimSpace(rawEffect)
		if effect == "" {
			return nil, fmt.Errorf("%s: invalid effects metadata %q", path, metadata)
		}
		expanded, err := expandStableEffect(effect)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		for _, name := range expanded {
			effects[name] = struct{}{}
		}
	}
	return sortedEffectNames(effects), nil
}

func stableModuleDeclaredEffects(path string, raw []byte) ([]string, error) {
	effects := map[string]struct{}{}
	if err := addStableModuleDeclaredEffects(effects, path, raw); err != nil {
		return nil, err
	}
	partPaths, err := stableModulePartPaths(path)
	if err != nil {
		return nil, err
	}
	for _, partPath := range partPaths {
		partRaw, err := os.ReadFile(partPath)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", partPath, err)
		}
		if err := addStableModuleDeclaredEffects(effects, partPath, partRaw); err != nil {
			return nil, err
		}
	}
	return sortedEffectNames(effects), nil
}

func stableModulePartPaths(path string) ([]string, error) {
	partsDir := strings.TrimSuffix(path, filepath.Ext(path)) + ".parts"
	entries, err := os.ReadDir(partsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %v", partsDir, err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".tetra" {
			continue
		}
		paths = append(paths, filepath.Join(partsDir, entry.Name()))
	}
	sort.Strings(paths)
	return paths, nil
}

func addStableModuleDeclaredEffects(
	effects map[string]struct{},
	path string,
	raw []byte,
) error {
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	addUses := func(uses []string) error {
		for _, rawEffect := range uses {
			expanded, err := expandStableEffect(rawEffect)
			if err != nil {
				return err
			}
			for _, name := range expanded {
				effects[name] = struct{}{}
			}
		}
		return nil
	}
	for _, fn := range file.Funcs {
		if err := addUses(fn.Uses); err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
	}
	for _, proto := range file.Protocols {
		for _, req := range proto.Requirements {
			if err := addUses(req.Uses); err != nil {
				return fmt.Errorf("%s: %v", path, err)
			}
		}
	}
	for _, ext := range file.Extensions {
		for _, method := range ext.Methods {
			if err := addUses(method.Uses); err != nil {
				return fmt.Errorf("%s: %v", path, err)
			}
		}
	}
	return nil
}

func expandStableEffect(effect string) ([]string, error) {
	canonical := map[string]string{
		"actors":      "actors",
		"alloc":       "alloc",
		"budget":      "budget",
		"cap.io":      "io",
		"cap.mem":     "mem",
		"capability":  "capability",
		"capsule.io":  "capsule.io",
		"capsule.mem": "capsule.mem",
		"control":     "control",
		"io":          "io",
		"islands":     "islands",
		"link":        "link",
		"mem":         "mem",
		"mmio":        "mmio",
		"privacy":     "privacy",
		"runtime":     "runtime",
		"surface":     "surface",
		"tasks":       "tasks",
	}
	if name, ok := canonical[effect]; ok {
		return []string{name}, nil
	}
	groups := map[string][]string{
		"effects.all": {
			"actors",
			"alloc",
			"budget",
			"capability",
			"control",
			"io",
			"islands",
			"link",
			"mem",
			"mmio",
			"privacy",
			"runtime",
			"surface",
			"tasks",
		},
		"effects.cap.io":  {"capability", "io", "mmio"},
		"effects.cap.mem": {"capability", "mem"},
		"effects.memory":  {"alloc", "islands", "mem"},
		"effects.policy":  {"budget", "privacy"},
		"effects.runtime": {"actors", "control", "link", "runtime", "tasks"},
	}
	if members, ok := groups[effect]; ok {
		return members, nil
	}
	for _, r := range effect {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '.' {
			return nil, fmt.Errorf("invalid effect name %q in metadata", effect)
		}
	}
	return nil, fmt.Errorf("unknown stable effect %q in metadata", effect)
}

func sortedEffectNames(effects map[string]struct{}) []string {
	out := make([]string, 0, len(effects))
	for effect := range effects {
		out = append(out, effect)
	}
	sort.Strings(out)
	return out
}

func formatEffectSet(effects []string) string {
	if len(effects) == 0 {
		return "none"
	}
	return strings.Join(effects, ", ")
}

func sameEffectSet(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func currentStableModulePaths() []string {
	paths := currentModulePaths(filepath.FromSlash("lib/core"))
	paths = append(paths, currentModulePaths(
		filepath.FromSlash("packages/tetra-surface/lib/core"),
	)...)
	sort.Strings(paths)
	return paths
}

func currentExperimentalModulePaths() []string {
	return currentModulePaths(filepath.FromSlash("lib/experimental"))
}

func currentModulePaths(root string) []string {
	var paths []string
	err := filepath.WalkDir(
		root,
		func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if strings.HasSuffix(entry.Name(), ".parts") {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) == ".tetra" {
				paths = append(paths, path)
			}
			return nil
		},
	)
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	return paths
}

func verifyEpic14ExampleIndex(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	text := string(raw)

	requiredExamples := []string{
		"examples/cli/smoke/basic/hello.tetra",
		"examples/cli/flow/flow_hello.tetra",
		"examples/cli/smoke/scalars/bool_smoke.tetra",
		"examples/cli/smoke/control/for_range_smoke.tetra",
		"examples/cli/smoke/control/for_collection_smoke.tetra",
		"examples/cli/smoke/control/loop_control_smoke.tetra",
		"examples/cli/smoke/scalars/const_smoke.tetra",
		"examples/cli/smoke/scalars/const_bool_smoke.tetra",
		"examples/cli/smoke/scalars/local_const_smoke.tetra",
		"examples/cli/smoke/scalars/compound_assignment_smoke.tetra",
		"examples/cli/smoke/types/enum_match_smoke.tetra",
		"examples/cli/smoke/types/enum_exhaustive_match_smoke.tetra",
		"examples/cli/smoke/types/optional_smoke.tetra",
		"examples/cli/smoke/types/optional_match_smoke.tetra",
		"examples/cli/smoke/errors/typed_errors_smoke.tetra",
		"examples/cli/smoke/language/generic_smoke.tetra",
		"examples/cli/smoke/language/generic_struct_smoke.tetra",
		"examples/cli/smoke/language/protocol_impl_smoke.tetra",
		"examples/cli/smoke/language/extension_smoke.tetra",
		"examples/cli/memory/ownership/ownership_smoke.tetra",
		"examples/actors/async/async_smoke.tetra",
		"examples/actors/tasks/task_smoke.tetra",
		"examples/actors/actors_pingpong.tetra",
		"examples/cli/memory/islands/islands_hello.tetra",
		"examples/cli/memory/islands/islands_i32.tetra",
		"examples/cli/memory/islands/islands_overflow.tetra",
		"examples/cli/memory/raw/cap_mem_smoke.tetra",
		"examples/cli/memory/raw/mmio_smoke.tetra",
		"examples/cli/memory/raw/memset_smoke.tetra",
		"examples/apps/ui/ui_web_smoke.tetra",
		"examples/apps/ui/ui_native_shell_smoke.tetra",
		"examples/cli/projects/hello_t4/src/main.t4",
		"examples/cli/projects/dogfood_wasi/src/main.tetra",
		"examples/cli/projects/dogfood_web_ui/src/main.tetra",
		"examples/cli/projects/dogfood_cli/src/main.tetra",
		"examples/cli/projects/dogfood_actor_task/src/main.tetra",
		"examples/cli/projects/eco_dogfood/src/main.tetra",
	}

	requiredHeadings := []string{
		"### Basic language examples (`V020-0701..0705`)",
		"### Control-flow examples (`V020-0706..0710`)",
		"### Const and assignment examples (`V020-0711..0715`)",
		"### Enum/match examples (`V020-0716..0720`)",
		"### Optional/error examples (`V020-0721..0725`)",
		"### Generic/protocol/extension examples (`V020-0726..0730`)",
		"### Safety/runtime examples (`V020-0731..0735`)",
		"### Memory/capability examples (`V020-0736..0740`)",
		"### UI/WASM examples (`V020-0741..0745`)",
		"### Project dogfood examples (`V020-0746..0750`)",
	}

	var missing []string
	for _, example := range requiredExamples {
		if !strings.Contains(text, "`"+example+"`") {
			missing = append(missing, "example entry "+example)
		}
	}
	for _, heading := range requiredHeadings {
		if !strings.Contains(text, heading) {
			missing = append(missing, "heading "+heading)
		}
	}
	if !strings.Contains(text, "## Epic 14 Verification Commands") &&
		!strings.Contains(text, "## Epic 15 Verification Commands") {
		missing = append(
			missing,
			"heading ## Epic 14 Verification Commands or ## Epic 15 Verification Commands",
		)
	}
	if !strings.Contains(text, "## Troubleshooting Notes (Epic 14)") &&
		!strings.Contains(text, "## Troubleshooting Notes (Epic 15)") {
		missing = append(
			missing,
			"heading ## Troubleshooting Notes (Epic 14) or ## Troubleshooting Notes (Epic 15)",
		)
	}
	if !strings.Contains(strings.ToLower(text), "unsupported") {
		missing = append(missing, "troubleshooting keyword unsupported")
	}
	if !strings.Contains(strings.ToLower(text), "regression") {
		missing = append(missing, "troubleshooting keyword regression")
	}

	if len(missing) > 0 {
		return fmt.Errorf(
			"%s: missing Epic 14 index coverage: %s",
			path,
			strings.Join(missing, ", "),
		)
	}
	return nil
}
