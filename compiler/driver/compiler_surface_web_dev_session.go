package driver

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"time"
	"unicode/utf8"

	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/internal/strictjson"
)

// SurfaceWebDevBuildSession retains a proven Web generation and applies
// fail-closed incremental rebuilds. Non-data-only edits use the full compiler.
type SurfaceWebDevBuildSession struct {
	inputPath       string
	opt             BuildOptions
	previousSource  []byte
	previousApp     []byte
	textRuntime     []byte
	hasTextRuntime  bool
	stateSlots      int
	stateSchema     string
	actionCount     int
	actionSchema    string
	previousModules []string
	compilerSession *IncrementalBuildSession
}

func NewSurfaceWebDevBuildSession(inputPath, outputPath string, opt BuildOptions) (
	session *SurfaceWebDevBuildSession, stats *BuildStats, err error,
) {
	op, err := beginCompilerOperation("compiler.web-dev.start")
	if err != nil {
		return nil, nil, err
	}
	defer op.Finish(&err)
	entryledger.Unrecordable("NewSurfaceWebDevBuildSession", "session state is not replayable")
	compilerSession := NewIncrementalBuildSession()
	stats, err = op.buildIncremental(compilerSession, inputPath, outputPath, "wasm32-web", opt)
	if err != nil {
		return nil, nil, err
	}
	session = &SurfaceWebDevBuildSession{
		inputPath: inputPath, opt: opt, compilerSession: compilerSession,
	}
	if err := session.refresh(outputPath, stats); err != nil {
		return nil, nil, err
	}
	return session, stats, nil
}

func (s *SurfaceWebDevBuildSession) Rebuild(outputPath string) (stats *BuildStats, err error) {
	op, err := beginCompilerOperation("compiler.web-dev.rebuild")
	if err != nil {
		return nil, err
	}
	defer op.Finish(&err)
	entryledger.Unrecordable("SurfaceWebDevBuildSession.Rebuild", "session state is not replayable")
	if s == nil || s.inputPath == "" || len(s.previousSource) == 0 || len(s.previousApp) == 0 {
		return nil, fmt.Errorf("surface Web dev session is not initialized")
	}
	started := time.Now()
	nextSource, err := os.ReadFile(s.inputPath)
	if err != nil {
		return nil, err
	}
	oldLiteral, newLiteral, ok, err := sameShapeSingleStringEdit(s.previousSource, nextSource, s.inputPath)
	if err != nil {
		return nil, fmt.Errorf("classify string edit: %w", err)
	}
	var patched []byte
	if ok {
		patched, err = wasm32_web.PatchSingleDataLiteral(s.previousApp, oldLiteral, newLiteral)
		if err != nil {
			return nil, err
		}
	} else {
		function, oldValue, newValue, scalarOK, scalarErr := sameShapeSingleNumberEdit(s.previousSource, nextSource, s.inputPath)
		if scalarErr != nil {
			return nil, fmt.Errorf("classify scalar edit: %w", scalarErr)
		}
		if scalarOK {
			patched, err = wasm32_web.PatchSingleCodeI32Literal(s.previousApp, function, oldValue, newValue)
			if err != nil {
				return nil, err
			}
			ok = true
		}
	}
	if !ok {
		if s.compilerSession == nil {
			return nil, fmt.Errorf("surface Web dev session has no incremental compiler")
		}
		stats, err := op.buildIncremental(s.compilerSession, s.inputPath, outputPath, "wasm32-web", s.opt)
		if err != nil {
			return nil, err
		}
		if err := s.refresh(outputPath, stats); err != nil {
			return nil, err
		}
		return stats, nil
	}
	parseDone := time.Now()
	patchDone := time.Now()
	loader := wasm32_web.LoaderModule(filepath.Base(outputPath))
	page := wasm32_web.SurfaceHTMLPage(filepath.Base(outputPath), filepath.Base(wasmWebLoaderPath(outputPath)))
	if err := publishWASMWebArtifactSetWithRename(wasmWebArtifactSet{
		OutputPath: outputPath, App: patched, Loader: loader,
		TextRuntime: s.textRuntime, HasTextRuntime: s.hasTextRuntime,
		SurfacePage: page, HasSurfacePage: true,
		StateSlots: s.stateSlots, StateSchema: s.stateSchema,
		ActionCount: s.actionCount, ActionSchema: s.actionSchema,
	}, os.Rename); err != nil {
		return nil, err
	}
	stats = &BuildStats{
		CacheHits:         append([]string(nil), s.previousModules...),
		SurfaceStateSlots: s.stateSlots, SurfaceStateSchemaSHA256: s.stateSchema,
		SurfaceActionCount: s.actionCount, SurfaceActionSchemaSHA256: s.actionSchema,
		PhaseDurationsMS: map[string]int64{
			"incremental_parse": parseDone.Sub(started).Milliseconds(),
			"incremental_patch": patchDone.Sub(parseDone).Milliseconds(),
			"publish":           time.Since(patchDone).Milliseconds(),
		},
	}
	s.previousSource = append(s.previousSource[:0], nextSource...)
	s.previousApp = patched
	return stats, nil
}

func (s *SurfaceWebDevBuildSession) refresh(outputPath string, stats *BuildStats) error {
	source, err := os.ReadFile(s.inputPath)
	if err != nil {
		return err
	}
	app, err := os.ReadFile(outputPath)
	if err != nil {
		return err
	}
	manifestRaw, err := os.ReadFile(wasmWebGenerationManifestPath(outputPath))
	if err != nil {
		return err
	}
	var manifest wasmWebGenerationManifest
	if err := strictjson.DecodeExtensible(
		manifestRaw,
		&manifest,
		strictjson.DefaultLimits(),
	); err != nil {
		return err
	}
	s.previousSource = append([]byte(nil), source...)
	s.previousApp = append([]byte(nil), app...)
	s.stateSlots, s.stateSchema = manifest.StateSlots, manifest.StateSchema
	s.actionCount, s.actionSchema = manifest.ActionCount, manifest.ActionSchema
	s.previousModules = append([]string(nil), stats.CompiledModules...)
	if len(stats.CacheHits) > 0 {
		s.previousModules = append(s.previousModules, stats.CacheHits...)
	}
	s.hasTextRuntime = manifest.TextRuntime != nil
	s.textRuntime = nil
	if s.hasTextRuntime {
		s.textRuntime, err = os.ReadFile(wasm32_web.TextRuntimeSidecarPath(outputPath))
		if err != nil {
			return err
		}
	}
	return nil
}

type sourceStringToken struct {
	start int
	end   int
	value []byte
}

type sourceNumberToken struct {
	start int
	end   int
	value int32
}

func sameShapeSingleNumberEdit(oldSource, newSource []byte, filename string) (string, int32, int32, bool, error) {
	oldTokens, ok := scanPlainSourceNumbers(oldSource)
	if !ok {
		return "", 0, 0, false, nil
	}
	newTokens, ok := scanPlainSourceNumbers(newSource)
	if !ok || len(oldTokens) != len(newTokens) {
		return "", 0, 0, false, nil
	}
	oldShape := normalizedNumberSourceShape(oldSource, oldTokens)
	newShape := normalizedNumberSourceShape(newSource, newTokens)
	changed := -1
	for index := range oldTokens {
		if oldTokens[index].value == newTokens[index].value {
			continue
		}
		if changed >= 0 {
			return "", 0, 0, false, nil
		}
		changed = index
	}
	if changed < 0 || !bytes.Equal(oldShape, newShape) {
		return "", 0, 0, false, nil
	}
	oldAST, err := frontend.ParseFile(oldSource, filename)
	if err != nil {
		return "", 0, 0, false, err
	}
	newAST, err := frontend.ParseFile(newSource, filename)
	if err != nil {
		return "", 0, 0, false, err
	}
	if oldAST.Module != newAST.Module || len(oldAST.Funcs) != len(newAST.Funcs) {
		return "", 0, 0, false, nil
	}
	oldValue, newValue := oldTokens[changed].value, newTokens[changed].value
	function := ""
	for index, oldFunction := range oldAST.Funcs {
		newFunction := newAST.Funcs[index]
		if oldFunction == nil || newFunction == nil || oldFunction.Name != newFunction.Name {
			return "", 0, 0, false, nil
		}
		if oldFunction.Shader.Stage != "" || newFunction.Shader.Stage != "" {
			return "", 0, 0, false, nil
		}
		if countASTNumberLiteral(oldFunction.Body, oldValue) == 1 && countASTNumberLiteral(newFunction.Body, newValue) == 1 {
			if function != "" {
				return "", 0, 0, false, nil
			}
			function = oldAST.Module + "." + oldFunction.Name
		}
	}
	if function == "" {
		return "", 0, 0, false, nil
	}
	return function, oldValue, newValue, true, nil
}

func scanPlainSourceNumbers(source []byte) ([]sourceNumberToken, bool) {
	if !utf8.Valid(source) {
		return nil, false
	}
	var out []sourceNumberToken
	for offset := 0; offset < len(source); {
		if source[offset] == '/' && offset+1 < len(source) && source[offset+1] == '/' {
			for offset < len(source) && source[offset] != '\n' {
				offset++
			}
			continue
		}
		if source[offset] == '/' && offset+1 < len(source) && source[offset+1] == '*' {
			return nil, false
		}
		if source[offset] == '"' {
			offset++
			for offset < len(source) && source[offset] != '"' {
				if source[offset] == '\n' || source[offset] == '\r' {
					return nil, false
				}
				if source[offset] == '\\' {
					offset += 2
				} else {
					offset++
				}
			}
			if offset >= len(source) {
				return nil, false
			}
			offset++
			continue
		}
		start := offset
		if source[offset] == '-' && offset+1 < len(source) && source[offset+1] >= '0' && source[offset+1] <= '9' {
			offset++
		}
		if source[offset] < '0' || source[offset] > '9' || start > 0 && sourceIdentifierByte(source[start-1]) {
			offset = start + 1
			continue
		}
		for offset < len(source) && source[offset] >= '0' && source[offset] <= '9' {
			offset++
		}
		if offset < len(source) && (sourceIdentifierByte(source[offset]) || source[offset] == '.') {
			offset = start + 1
			continue
		}
		parsed, err := strconv.ParseInt(string(source[start:offset]), 10, 32)
		if err != nil {
			return nil, false
		}
		out = append(out, sourceNumberToken{start: start, end: offset, value: int32(parsed)})
	}
	return out, true
}

func sourceIdentifierByte(value byte) bool {
	return value == '_' || value >= '0' && value <= '9' || value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z' || value >= 0x80
}

func normalizedNumberSourceShape(source []byte, tokens []sourceNumberToken) []byte {
	out := make([]byte, 0, len(source))
	cursor := 0
	for _, token := range tokens {
		out = append(out, source[cursor:token.start]...)
		out = append(out, 0)
		cursor = token.end
	}
	return append(out, source[cursor:]...)
}

func countASTNumberLiteral(root any, literal int32) int {
	count := 0
	seen := map[uintptr]bool{}
	var visit func(reflect.Value)
	visit = func(value reflect.Value) {
		if !value.IsValid() {
			return
		}
		if value.Kind() == reflect.Interface {
			if !value.IsNil() {
				visit(value.Elem())
			}
			return
		}
		if value.Kind() == reflect.Ptr {
			if value.IsNil() {
				return
			}
			pointer := value.Pointer()
			if seen[pointer] {
				return
			}
			seen[pointer] = true
			if expr, ok := value.Interface().(*frontend.NumberExpr); ok {
				if exact, ok := expr.Int32Value(); ok && exact == literal {
					count++
				}
				return
			}
			visit(value.Elem())
			return
		}
		switch value.Kind() {
		case reflect.Struct:
			for index := 0; index < value.NumField(); index++ {
				visit(value.Field(index))
			}
		case reflect.Slice, reflect.Array:
			for index := 0; index < value.Len(); index++ {
				visit(value.Index(index))
			}
		}
	}
	visit(reflect.ValueOf(root))
	return count
}

func sameShapeSingleStringEdit(oldSource, newSource []byte, filename string) ([]byte, []byte, bool, error) {
	oldTokens, ok := scanPlainSourceStrings(oldSource)
	if !ok {
		return nil, nil, false, nil
	}
	newTokens, ok := scanPlainSourceStrings(newSource)
	if !ok || len(oldTokens) != len(newTokens) {
		return nil, nil, false, nil
	}
	oldShape, ok := normalizedStringSourceShape(oldSource, oldTokens)
	if !ok {
		return nil, nil, false, nil
	}
	newShape, ok := normalizedStringSourceShape(newSource, newTokens)
	if !ok {
		return nil, nil, false, nil
	}
	changed := -1
	for index := range oldTokens {
		oldToken, newToken := oldTokens[index], newTokens[index]
		if !bytes.Equal(oldToken.value, newToken.value) {
			if changed >= 0 || len(oldToken.value) == 0 || len(newToken.value) == 0 ||
				bytes.ContainsAny(oldToken.value, "\\\"") || bytes.ContainsAny(newToken.value, "\\\"") {
				return nil, nil, false, nil
			}
			changed = index
		}
	}
	if changed < 0 || !bytes.Equal(oldShape, newShape) {
		return nil, nil, false, nil
	}
	oldAST, err := frontend.ParseFile(oldSource, filename)
	if err != nil {
		return nil, nil, false, err
	}
	newAST, err := frontend.ParseFile(newSource, filename)
	if err != nil {
		return nil, nil, false, err
	}
	// A capability string can change the whole WGSL section. Let the compiler rebuild it.
	for _, file := range []*frontend.FileAST{oldAST, newAST} {
		for _, fn := range file.Funcs {
			if fn.Shader.Stage != "" {
				return nil, nil, false, nil
			}
		}
	}
	oldLiteral, newLiteral := oldTokens[changed].value, newTokens[changed].value
	if countASTStringLiteral(oldAST, oldLiteral) != 1 || countASTStringLiteral(newAST, newLiteral) != 1 {
		return nil, nil, false, nil
	}
	return append([]byte(nil), oldLiteral...), append([]byte(nil), newLiteral...), true, nil
}

func normalizedStringSourceShape(source []byte, tokens []sourceStringToken) ([]byte, bool) {
	out := make([]byte, 0, len(source))
	cursor := 0
	for _, token := range tokens {
		if token.start < cursor || token.start < 0 || token.end > len(source) || token.end-token.start < 2 {
			return nil, false
		}
		out = append(out, source[cursor:token.start+1]...)
		out = append(out, 0)
		out = append(out, source[token.end-1])
		cursor = token.end
	}
	out = append(out, source[cursor:]...)
	return out, true
}

func scanPlainSourceStrings(source []byte) ([]sourceStringToken, bool) {
	if !utf8.Valid(source) {
		return nil, false
	}
	var out []sourceStringToken
	for offset := 0; offset < len(source); {
		if source[offset] == '/' && offset+1 < len(source) && source[offset+1] == '/' {
			for offset < len(source) && source[offset] != '\n' {
				offset++
			}
			continue
		}
		if source[offset] == '/' && offset+1 < len(source) && source[offset+1] == '*' {
			return nil, false
		}
		if source[offset] != '"' {
			offset++
			continue
		}
		start := offset
		offset++
		for offset < len(source) && source[offset] != '"' {
			if source[offset] == '\n' || source[offset] == '\r' {
				return nil, false
			}
			if source[offset] == '\\' {
				offset += 2
				continue
			}
			offset++
		}
		if offset >= len(source) {
			return nil, false
		}
		offset++
		out = append(out, sourceStringToken{start: start, end: offset, value: append([]byte(nil), source[start+1:offset-1]...)})
	}
	return out, true
}

func countASTStringLiteral(ast *frontend.FileAST, literal []byte) int {
	count := 0
	seen := map[uintptr]bool{}
	var visit func(reflect.Value)
	visit = func(value reflect.Value) {
		if !value.IsValid() {
			return
		}
		if value.Kind() == reflect.Interface {
			if !value.IsNil() {
				visit(value.Elem())
			}
			return
		}
		if value.Kind() == reflect.Ptr {
			if value.IsNil() {
				return
			}
			pointer := value.Pointer()
			if seen[pointer] {
				return
			}
			seen[pointer] = true
			if expr, ok := value.Interface().(*frontend.StringLitExpr); ok {
				if bytes.Equal(expr.Value, literal) {
					count++
				}
				return
			}
			visit(value.Elem())
			return
		}
		switch value.Kind() {
		case reflect.Struct:
			for index := 0; index < value.NumField(); index++ {
				visit(value.Field(index))
			}
		case reflect.Slice, reflect.Array:
			for index := 0; index < value.Len(); index++ {
				visit(value.Index(index))
			}
		case reflect.Map:
			for _, key := range value.MapKeys() {
				visit(value.MapIndex(key))
			}
		}
	}
	visit(reflect.ValueOf(ast))
	return count
}
