package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

const (
	validationSchema = "tetra.surface.text-core-validation.v1"

	textArchitecturePath  = "docs/architecture/surface_text_editing_v1.md"
	textArchitectureBytes = 266907
	textArchitectureSHA   = "ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322"
	textSelector          = "tetra.surface.text-editing.v1"
	textSourceBytes       = 76356
	textSourceSHA         = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"

	digestSuccessorPath  = "docs/architecture/shared_runtime_digest_cascade_authority_successor_v1.md"
	digestSuccessorBytes = 6940
	digestSuccessorSHA   = "11fa7e1efbeaad446d8646474f32cc3a09c7a6c7675c56ff59cb72bafd1c1ebf"

	activeTextProfileSHA256 = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"
	sourceAPIRows           = 29
	sourceAPIBytes          = 5594
	sourceAPISHA256         = "3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda"
)

type digestReplacement struct {
	label       string
	predecessor string
	active      string
}

var digestReplacements = []digestReplacement{
	{
		"surface execution",
		"58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2",
		"5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad",
	},
	{
		"memory domain binding",
		"b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9",
		"6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
	},
	{
		"memory typed-owner directory",
		"b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4",
		"91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
	},
	{
		"memory domain owner",
		"61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49",
		"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	},
}

var validationInputPaths = []string{
	textArchitecturePath,
	digestSuccessorPath,
	"packages/tetra-surface/lib/core/surface/text.tetra",
	"packages/tetra-surface/lib/core/surface/text_document_v1.tetra",
	"packages/tetra-surface/lib/core/surface/text_history_v1.tetra",
	"packages/tetra-surface/lib/core/surface/text_snapshot_v1.tetra",
	"packages/tetra-surface/lib/core/widgets/text_editor.tetra",
	"packages/tetra-surface/lib/core/widgets/widgets.tetra",
	"compiler/internal/surfacetext/document_v1.go",
	"compiler/internal/surfacetext/document_v1_test.go",
	"compiler/internal/surfacetext/rope_cow_v1.go",
	"compiler/internal/surfacetext/text_governor_v1.go",
	"compiler/internal/surfacetext/text_governor_v1_test.go",
	"compiler/internal/surfacetext/unicode17_tables_v1.go",
	"compiler/internal/surfacetext/cmd/generate-unicode17-v1/main.go",
	"compiler/internal/frontend/surface_text_intrinsic_v1_test.go",
	"compiler/tests/frontend/format_test.go",
	"compiler/internal/surfaceplan/surface_domain_owner_v1.go",
	"compiler/internal/surfaceplan/surface_text_memory_v1.go",
	"compiler/internal/surfaceplan/surface_text_memory_v1_test.go",
	"compiler/internal/runtimeabi/memory_allocator_v2.go",
	"compiler/internal/frontend/frontend_core.go",
	"compiler/compiler_facade.go",
	"tools/cmd/validate-surface-text-core/main.go",
	"tools/cmd/validate-surface-text-core/main_test.go",
	"tools/unicodegen/testdata/17.0.0/GraphemeBreakProperty.txt",
	"tools/unicodegen/testdata/17.0.0/emoji-data.txt",
	"tools/unicodegen/testdata/17.0.0/DerivedCoreProperties.txt",
	"tools/unicodegen/testdata/17.0.0/GraphemeBreakTest.txt",
}

var goImplementationPaths = []string{
	"compiler/internal/surfacetext/document_v1.go",
	"compiler/internal/surfacetext/document_v1_test.go",
	"compiler/internal/surfacetext/rope_cow_v1.go",
	"compiler/internal/surfacetext/text_governor_v1.go",
	"compiler/internal/surfacetext/text_governor_v1_test.go",
	"compiler/internal/surfacetext/unicode17_tables_v1.go",
	"compiler/internal/surfacetext/cmd/generate-unicode17-v1/main.go",
	"compiler/internal/frontend/surface_text_intrinsic_v1_test.go",
	"compiler/tests/frontend/format_test.go",
	"compiler/internal/surfaceplan/surface_domain_owner_v1.go",
	"compiler/internal/surfaceplan/surface_text_memory_v1.go",
	"compiler/internal/surfaceplan/surface_text_memory_v1_test.go",
	"compiler/internal/runtimeabi/memory_allocator_v2.go",
	"compiler/internal/frontend/frontend_core.go",
	"compiler/compiler_facade.go",
}

var tetraImplementationPaths = []string{
	"packages/tetra-surface/lib/core/surface/text.tetra",
	"packages/tetra-surface/lib/core/surface/text_document_v1.tetra",
	"packages/tetra-surface/lib/core/surface/text_history_v1.tetra",
	"packages/tetra-surface/lib/core/surface/text_snapshot_v1.tetra",
	"packages/tetra-surface/lib/core/widgets/text_editor.tetra",
	"packages/tetra-surface/lib/core/widgets/widgets.tetra",
}

type Report struct {
	Schema                 string            `json:"schema"`
	TextProfileSHA256      string            `json:"text_profile_sha256"`
	SourceAPISHA256        string            `json:"source_api_sha256"`
	IntrinsicCount         int               `json:"intrinsic_count"`
	TetraTestCount         int               `json:"tetra_test_count"`
	TextArchitectureSHA256 string            `json:"text_architecture_sha256"`
	DigestSuccessorSHA256  string            `json:"digest_successor_sha256"`
	ImplementationSHA256   map[string]string `json:"implementation_sha256"`
}

type intrinsicContract struct {
	registry  string
	function  string
	signature string
	uses      string
	public    bool
}

func main() {
	var root string
	flag.StringVar(&root, "root", "", "Tetra repository root")
	flag.Parse()
	if flag.NArg() != 0 {
		fail(errors.New("positional arguments are not accepted"))
	}
	var err error
	if root == "" {
		root, err = repositoryRoot()
		if err != nil {
			fail(err)
		}
	}
	report, err := validateRepository(root)
	if err != nil {
		fail(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "validate-surface-text-core: %v\n", err)
	os.Exit(1)
}

func repositoryRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		info, statErr := os.Lstat(filepath.Join(current, "go.work"))
		if statErr == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("Tetra repository root was not found")
		}
		current = parent
	}
}

func validateRepository(root string) (Report, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	root = filepath.Clean(absolute)
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Report{}, errors.New("validation root is not a physical directory")
	}

	architecture, err := readInput(root, textArchitecturePath, 1<<20)
	if err != nil {
		return Report{}, err
	}
	if err := verifyIdentity(
		"text architecture", architecture, textArchitectureBytes, textArchitectureSHA,
	); err != nil {
		return Report{}, err
	}
	successor, err := readInput(root, digestSuccessorPath, 64<<10)
	if err != nil {
		return Report{}, err
	}
	if err := verifyIdentity(
		"shared digest successor", successor, digestSuccessorBytes, digestSuccessorSHA,
	); err != nil {
		return Report{}, err
	}
	source, err := extractCanonicalPreimage(architecture)
	if err != nil {
		return Report{}, err
	}
	if err := verifyIdentity(
		"source text preimage", source, textSourceBytes, textSourceSHA,
	); err != nil {
		return Report{}, err
	}
	active, err := projectActiveTextPreimage(source)
	if err != nil {
		return Report{}, err
	}
	sourceAPI, rowCount, err := canonicalSubprofile(active, "source_api")
	if err != nil {
		return Report{}, err
	}
	if rowCount != sourceAPIRows {
		return Report{}, fmt.Errorf(
			"source API row count mismatch: got %d want %d", rowCount, sourceAPIRows,
		)
	}
	if err := verifyIdentity(
		"source API descriptor", sourceAPI, sourceAPIBytes, sourceAPISHA256,
	); err != nil {
		return Report{}, err
	}

	editor, err := readInput(root, "packages/tetra-surface/lib/core/widgets/text_editor.tetra", 64<<10)
	if err != nil {
		return Report{}, err
	}
	intrinsicCount, err := validateTextEditor(editor)
	if err != nil {
		return Report{}, err
	}
	tetraTestCount, err := validateTetraCore(root)
	if err != nil {
		return Report{}, err
	}
	if err := validateLegacyAdapters(root); err != nil {
		return Report{}, err
	}
	implementationDigests, err := validateGoImplementation(root)
	if err != nil {
		return Report{}, err
	}
	for _, path := range tetraImplementationPaths {
		raw, readErr := readInput(root, path, 1<<20)
		if readErr != nil {
			return Report{}, readErr
		}
		implementationDigests[path] = digestHex(raw)
	}

	return Report{
		Schema:                 validationSchema,
		TextProfileSHA256:      activeTextProfileSHA256,
		SourceAPISHA256:        sourceAPISHA256,
		IntrinsicCount:         intrinsicCount,
		TetraTestCount:         tetraTestCount,
		TextArchitectureSHA256: textArchitectureSHA,
		DigestSuccessorSHA256:  digestSuccessorSHA,
		ImplementationSHA256:   implementationDigests,
	}, nil
}

func verifyIdentity(label string, data []byte, wantBytes int, wantSHA string) error {
	if len(data) != wantBytes {
		return fmt.Errorf("%s byte count mismatch: got %d want %d", label, len(data), wantBytes)
	}
	if digestHex(data) != wantSHA {
		return fmt.Errorf("%s SHA-256 mismatch", label)
	}
	return nil
}

func extractCanonicalPreimage(document []byte) ([]byte, error) {
	if len(document) == 0 || bytes.HasPrefix(document, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.IndexByte(document, '\r') >= 0 {
		return nil, errors.New("text authority encoding is invalid")
	}
	opening := []byte("```text\n" + textSelector + "\n")
	first := bytes.Index(document, opening)
	if first < 0 || bytes.Index(document[first+len(opening):], opening) >= 0 {
		return nil, errors.New("text canonical preimage fence is absent or duplicated")
	}
	start := first + len("```text\n")
	closing := []byte("```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n")
	relativeEnd := bytes.Index(document[start:], closing)
	if relativeEnd < 1 {
		return nil, errors.New("text canonical preimage closing tag is absent")
	}
	end := start + relativeEnd
	if document[end-1] != '\n' {
		return nil, errors.New("text canonical preimage is not LF terminated")
	}
	result := append([]byte(nil), document[start:end]...)
	if !bytes.HasPrefix(result, []byte(textSelector+"\n")) {
		return nil, errors.New("text canonical preimage selector mismatch")
	}
	return result, nil
}

func projectActiveTextPreimage(source []byte) ([]byte, error) {
	projected := append([]byte(nil), source...)
	for _, replacement := range digestReplacements {
		before := []byte(replacement.predecessor)
		after := []byte(replacement.active)
		if bytes.Count(projected, before) != 1 || bytes.Count(projected, after) != 0 {
			return nil, fmt.Errorf("%s digest projection is stale or mixed", replacement.label)
		}
		projected = bytes.Replace(projected, before, after, 1)
	}
	if err := verifyIdentity(
		"active text preimage", projected, textSourceBytes, activeTextProfileSHA256,
	); err != nil {
		return nil, err
	}
	return projected, nil
}

func canonicalSubprofile(preimage []byte, kind string) ([]byte, int, error) {
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.IndexByte(preimage, '\r') >= 0 {
		return nil, 0, errors.New("active text preimage encoding mismatch")
	}
	var result bytes.Buffer
	count := 0
	for _, line := range strings.Split(string(preimage[:len(preimage)-1]), "\n") {
		if strings.HasPrefix(line, kind+"|") {
			result.WriteString(line)
			result.WriteByte('\n')
			count++
		}
	}
	if count == 0 {
		return nil, 0, fmt.Errorf("%s subprofile is absent", kind)
	}
	return result.Bytes(), count, nil
}

func validateTextEditor(raw []byte) (int, error) {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || bytes.IndexByte(raw, '\r') >= 0 {
		return 0, errors.New("text editor source must be LF terminated")
	}
	source := string(raw)
	if strings.Count(source, "module lib.core.widgets.text_editor\n") != 1 ||
		strings.Count(source, "import lib.core.surface as surface\n") != 1 {
		return 0, errors.New("text editor module or import identity mismatch")
	}
	lower := strings.ToLower(source)
	for _, forbidden := range []string{
		"builtin ", "opaque ", "extern ", "@export", "u64", "privacy:",
	} {
		if strings.Contains(lower, forbidden) {
			return 0, fmt.Errorf("text editor contains forbidden source authority %q", forbidden)
		}
	}
	if strings.Count(source, "pub enum ") != 14 || strings.Count(source, "pub struct ") != 6 {
		return 0, errors.New("text editor public type closure mismatch")
	}
	for _, required := range []string{
		"pub enum TextAffinity:\n    case upstream\n    case downstream\n",
		"pub enum TextBaseDirection:\n    case automatic\n    case ltr\n    case rtl\n",
		"pub enum TextLanguage:\n" +
			"    case und\n    case en\n    case uk\n    case el\n" +
			"    case hy\n    case he\n    case ar\n    case ka\n",
		"pub struct TextPosition:\n" +
			"    generation: i64\n    grapheme_ordinal: Int\n" +
			"    affinity: TextAffinity\n",
		"pub struct TextSelection:\n" +
			"    generation: i64\n    anchor: TextPosition\n" +
			"    focus: TextPosition\n",
		"pub enum TextReadResult:\n    case copied(Int)\n    case failed(TextFailure)\n",
	} {
		if strings.Count(source, required) != 1 {
			return 0, errors.New("text editor public schema mismatch")
		}
	}

	lines := strings.Split(source[:len(source)-1], "\n")
	contracts := expectedIntrinsics()
	observed := make([]intrinsicContract, 0, len(contracts))
	for index := 0; index < len(lines); index++ {
		if !strings.HasPrefix(lines[index], "@surface_text_intrinsic(") {
			continue
		}
		intrinsic, end, err := parseIntrinsic(lines, index)
		if err != nil {
			return 0, err
		}
		observed = append(observed, intrinsic)
		index = end
	}
	if len(observed) != len(contracts) ||
		strings.Count(source, "@surface_text_intrinsic(") != len(contracts) ||
		strings.Count(source, "\nprivacy\n") != len(contracts) {
		return 0, errors.New("text editor intrinsic declaration count mismatch")
	}
	for index := range contracts {
		if observed[index] != contracts[index] {
			return 0, fmt.Errorf(
				"text editor intrinsic %d mismatch: got %s/%s",
				index+1, observed[index].registry, observed[index].function,
			)
		}
	}
	functions := 0
	publicFunctions := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "func ") || strings.HasPrefix(trimmed, "pub func ") {
			functions++
			if strings.HasPrefix(trimmed, "pub func ") {
				publicFunctions++
			}
		}
	}
	if functions != 20 || publicFunctions != 19 {
		return 0, errors.New("text editor has an extra or missing public function")
	}
	return len(observed), nil
}

func parseIntrinsic(lines []string, start int) (intrinsicContract, int, error) {
	annotation := lines[start]
	const prefix = "@surface_text_intrinsic(\""
	const suffix = "\")"
	if !strings.HasPrefix(annotation, prefix) || !strings.HasSuffix(annotation, suffix) {
		return intrinsicContract{}, start, errors.New("malformed @surface_text_intrinsic annotation")
	}
	registry := strings.TrimSuffix(strings.TrimPrefix(annotation, prefix), suffix)
	if registry == "" || start+3 >= len(lines) {
		return intrinsicContract{}, start, errors.New("incomplete text intrinsic declaration")
	}
	headerEnd := start + 1
	for headerEnd < len(lines) && !strings.Contains(lines[headerEnd], "->") {
		headerEnd++
	}
	if headerEnd >= len(lines) {
		return intrinsicContract{}, start, errors.New("text intrinsic result type is absent")
	}
	header := compactWhitespace(strings.Join(lines[start+1:headerEnd+1], ""))
	public := strings.HasPrefix(header, "pubfunc")
	functionPrefix := "func"
	if public {
		functionPrefix = "pubfunc"
	}
	nameStart := len(functionPrefix)
	nameEnd := strings.IndexByte(header[nameStart:], '(')
	if nameEnd < 1 {
		return intrinsicContract{}, start, errors.New("text intrinsic function header is malformed")
	}
	function := header[nameStart : nameStart+nameEnd]
	if headerEnd+2 >= len(lines) || !strings.HasPrefix(lines[headerEnd+1], "uses ") ||
		lines[headerEnd+2] != "privacy" {
		return intrinsicContract{}, start, fmt.Errorf(
			"text intrinsic %s lacks exact uses/privacy clauses", function,
		)
	}
	if headerEnd+3 < len(lines) && lines[headerEnd+3] != "" {
		return intrinsicContract{}, start, fmt.Errorf(
			"text intrinsic %s has a body or trailing clause", function,
		)
	}
	return intrinsicContract{
		registry: registry, function: function, signature: header,
		uses: lines[headerEnd+1], public: public,
	}, headerEnd + 2, nil
}

func compactWhitespace(value string) string {
	return strings.Map(func(value rune) rune {
		switch value {
		case ' ', '\t', '\n', '\r':
			return -1
		default:
			return value
		}
	}, value)
}

func expectedIntrinsics() []intrinsicContract {
	contract := func(registry, function, signature, uses string, public bool) intrinsicContract {
		return intrinsicContract{registry, function, signature, uses, public}
	}
	return []intrinsicContract{
		contract(
			"core.surface_text_open_v1", "open",
			"pubfuncopen(window:borrowsurface.Surface,initial_utf8:borrow[]u8,"+
				"config:TextEditorConfig,accessibility_name:borrowString)->TextOpenResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_close_v1", "close",
			"pubfuncclose(editor:consumetext.editor)->TextCloseResult",
			"uses effects.memory, capability, io, privacy", true,
		),
		contract(
			"core.surface_text_state_v1", "state",
			"pubfuncstate(editor:borrowtext.editor)->TextStateResult",
			"uses privacy", true,
		),
		contract(
			"core.surface_text_focus_v1", "set_focus",
			"pubfuncset_focus(editor:inouttext.editor,focused:Bool)->TextMutationResult",
			"uses effects.memory, capability, io, privacy", true,
		),
		contract(
			"core.surface_text_selection_v1", "set_selection",
			"pubfuncset_selection(editor:inouttext.editor,"+
				"selection:TextSelection)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_move_v1", "move",
			"pubfuncmove(editor:inouttext.editor,motion:TextMotion,"+
				"extend:Bool)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#INSERT", "insert",
			"pubfuncinsert(editor:inouttext.editor,"+
				"utf8:borrow[]u8)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#REPLACE", "replace",
			"pubfuncreplace(editor:inouttext.editor,selection:TextSelection,"+
				"utf8:borrow[]u8)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#DELETE_BACKWARD", "delete_backward",
			"pubfuncdelete_backward(editor:inouttext.editor)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#DELETE_FORWARD", "delete_forward",
			"pubfuncdelete_forward(editor:inouttext.editor)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#UNDO", "undo",
			"pubfuncundo(editor:inouttext.editor)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_mutate_v1#REDO", "redo",
			"pubfuncredo(editor:inouttext.editor)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_copy_utf8_v1", "copy_utf8",
			"pubfunccopy_utf8(editor:borrowtext.editor,selection:TextSelection,"+
				"out:inout[]u8)->TextReadResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_layout_start_v1", "layout_start",
			"pubfunclayout_start(editor:inouttext.editor,"+
				"spec:TextLayoutSpec)->TextLayoutStartResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_layout_poll_v1", "layout_poll",
			"pubfunclayout_poll(editor:inouttext.editor,"+
				"job:consumetext.layout_job)->TextLayoutPollResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_layout_cancel_v1", "layout_cancel",
			"pubfunclayout_cancel(editor:inouttext.editor,"+
				"job:consumetext.layout_job)->TextMutationResult",
			"uses effects.memory, privacy", true,
		),
		contract(
			"core.surface_text_input_apply_v1", "apply_input",
			"funcapply_input(editor:inouttext.editor,"+
				"event:consumetext.input_event)->TextInputResult",
			"uses effects.memory, capability, io, privacy", false,
		),
		contract(
			"core.surface_text_clipboard_v1#COPY", "clipboard_copy",
			"pubfuncclipboard_copy(editor:inouttext.editor,"+
				"gesture:consumesurface.user_gesture)->TextMutationResult",
			"uses effects.memory, capability, io, privacy", true,
		),
		contract(
			"core.surface_text_clipboard_v1#CUT", "clipboard_cut",
			"pubfuncclipboard_cut(editor:inouttext.editor,"+
				"gesture:consumesurface.user_gesture)->TextMutationResult",
			"uses effects.memory, capability, io, privacy", true,
		),
		contract(
			"core.surface_text_clipboard_v1#PASTE", "clipboard_paste",
			"pubfuncclipboard_paste(editor:inouttext.editor,"+
				"gesture:consumesurface.user_gesture)->TextMutationResult",
			"uses effects.memory, capability, io, privacy", true,
		),
	}
}

func validateTetraCore(root string) (int, error) {
	const source = "packages/tetra-surface/lib/core/surface/"
	const module = "module lib.core.surface."
	specs := []struct {
		path   string
		module string
	}{
		{source + "text_document_v1.tetra", module + "text_document_v1\n"},
		{source + "text_history_v1.tetra", module + "text_history_v1\n"},
		{source + "text_snapshot_v1.tetra", module + "text_snapshot_v1\n"},
	}
	total := 0
	for _, spec := range specs {
		raw, err := readInput(root, spec.path, 128<<10)
		if err != nil {
			return 0, err
		}
		if len(raw) == 0 || raw[len(raw)-1] != '\n' || bytes.IndexByte(raw, '\r') >= 0 ||
			strings.Count(string(raw), spec.module) != 1 {
			return 0, fmt.Errorf("%s module or encoding mismatch", spec.path)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "test \"") && strings.HasSuffix(trimmed, "\":") {
				total++
			}
		}
	}
	if total < 7 {
		return 0, fmt.Errorf("text core Tetra negative/boundary test count is %d; need at least 7", total)
	}
	return total, nil
}

func validateLegacyAdapters(root string) error {
	specs := []struct {
		path string
		name string
		body string
	}{
		{
			"packages/tetra-surface/lib/core/surface/text.tetra",
			"legacy_flat_buffer_adapter_claim_v1",
			"func legacy_flat_buffer_adapter_claim_v1(state: inout Int) -> Bool:\n" +
				"    if state != 0:\n        return false\n" +
				"    state = 1\n    return true\n",
		},
		{
			"packages/tetra-surface/lib/core/widgets/widgets.tetra",
			"legacy_textbox_adapter_claim_v1",
			"func legacy_textbox_adapter_claim_v1(state: inout Int) -> Bool:\n" +
				"    if state != 0:\n        return false\n" +
				"    state = 1\n    return true\n",
		},
	}
	for _, spec := range specs {
		raw, err := readInput(root, spec.path, 1<<20)
		if err != nil {
			return err
		}
		if strings.Count(string(raw), spec.name) != 1 || strings.Count(string(raw), spec.body) != 1 {
			return fmt.Errorf("%s one-time adapter mismatch", spec.path)
		}
	}
	return nil
}

func validateGoImplementation(root string) (map[string]string, error) {
	sources := make(map[string][]byte, len(goImplementationPaths))
	digests := make(map[string]string, len(goImplementationPaths)+len(tetraImplementationPaths))
	for _, file := range goImplementationPaths {
		raw, err := readInput(root, file, 4<<20)
		if err != nil {
			return nil, err
		}
		if _, err := parser.ParseFile(token.NewFileSet(), file, raw, parser.AllErrors); err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}
		sources[file] = raw
		digests[file] = digestHex(raw)
	}
	document := string(sources["compiler/internal/surfacetext/document_v1.go"])
	documentTests := string(sources["compiler/internal/surfacetext/document_v1_test.go"])
	rope := string(sources["compiler/internal/surfacetext/rope_cow_v1.go"])
	governor := string(sources["compiler/internal/surfacetext/text_governor_v1.go"])
	governorTests := string(sources["compiler/internal/surfacetext/text_governor_v1_test.go"])
	unicodeTables := string(sources["compiler/internal/surfacetext/unicode17_tables_v1.go"])
	unicodeGenerator := string(
		sources["compiler/internal/surfacetext/cmd/generate-unicode17-v1/main.go"],
	)
	facade := string(sources["compiler/internal/surfaceplan/surface_text_memory_v1.go"])
	owner := string(sources["compiler/internal/surfaceplan/surface_domain_owner_v1.go"])
	allocator := string(sources["compiler/internal/runtimeabi/memory_allocator_v2.go"])
	frontend := string(sources["compiler/internal/frontend/frontend_core.go"])
	formatTests := string(sources["compiler/tests/frontend/format_test.go"])
	printer := string(sources["compiler/compiler_facade.go"])

	for _, forbidden := range []string{"callerPair", "mutableRopeBytes"} {
		for file, source := range sources {
			if bytes.Contains(source, []byte(forbidden)) {
				return nil, fmt.Errorf("%s contains forbidden %s authority", file, forbidden)
			}
		}
	}
	if strings.Contains(document, "MemoryDomainBindingV1") ||
		strings.Contains(governor, "MemoryDomainBindingV1") {
		return nil, errors.New("Text core persisted a hidden Memory pair")
	}
	if strings.Count(governor, "atomic.Uint64") != 1 {
		return nil, errors.New("process text_bytes must be the only atomic u64 in the Text governor")
	}
	if strings.Contains(governor, "atomic.Bool") {
		return nil, errors.New("Text governor contains a second mutable atomic")
	}
	if strings.Count(rope, "rebalanceAfterDeleteV1") != 4 {
		return nil, errors.New("rope delete-rebalance closure mismatch")
	}
	if err := validateUnicode17Implementation(root, unicodeGenerator, unicodeTables); err != nil {
		return nil, err
	}
	sourcesByLabel := map[string]string{
		"document":          document,
		"document tests":    documentTests,
		"rope":              rope,
		"governor":          governor,
		"governor tests":    governorTests,
		"Unicode tables":    unicodeTables,
		"Unicode generator": unicodeGenerator,
		"facade":            facade,
		"owner":             owner,
		"allocator":         allocator,
		"frontend":          frontend,
		"format tests":      formatTests,
		"printer":           printer,
	}
	checksByLabel := map[string][]string{
		"document": {
			"TextProfileSHA256V1 = \"" + activeTextProfileSHA256 + "\"",
			"TextDocumentUTF8LimitV1", "1_000_000", "TextParagraphUTF8LimitV1",
			"262_144", "TextGraphemeUTF8LimitV1", "4_096", "TextLeafPayloadBytesV1",
			"TextLeafMinimumBytesV1", "TextLeafCountLimitV1", "TextRopeNodeCountLimitV1",
			"TextRopeEdgeCountLimitV1", "PackGraphemeAtomsV1", "greatest predecessor",
			"TextPublishedGenerationBytesV1", "TextSemanticReservationBytesV1",
			"TextSnapshotReaderCountV1", "SetSelectionV1", "ImportLegacyFlatBufferV1",
			"TextMemoryV1 interface", "SurfaceTextLiveLogicalBytesV1",
			"func (document *DocumentV1) validateStagedPublicationV1(",
			"validateTextRopeRecordsV1",
			"validateDocumentHeaderReadyV1", "validateReaderRegistryV1",
			"validateStagedHistoryEntryV1", "readRootBytesVerifiedV1",
		},
		"document tests": {
			"TestTransactionEveryPhysicalAllocationFailureRollsBackExactly",
			"TestSnapshotAcquireReleasePublicationStressConservesOwnership",
			"TestTransactionResegmentsAcrossReplacementBoundary",
			"TestDocumentIngressExactStorageBoundariesAndPlusOne",
			"TestRopeRecordAndHistoryStorageBoundariesAndPlusOne",
			"TestCorruptPublishedAggregateRejectsBeforePublication",
			"TestCorruptStagedRopeRejectsBeforePublication",
			"TestCorruptStagedHistoryRejectsBeforePublication",
			"TestSnapshotClaimValidatesPublishedAggregateBeforeSlot",
			"TestSnapshotClaimValidatesPhysicalDocumentHeaderBeforeSlot",
			"TestSnapshotReadRejectsCorruptLeafPayload",
			"TestAuthenticatedHistoryReplayCorruptionFailsStop",
		},
		"rope": {
			"type textCowPlanV1", "rebalanceAfterDeleteV1", "rebalanceAfterInsertV1",
			"validateAndChargeV1", "stageTextCowLeavesV1", "finishTextCowRopeV1",
		},
		"governor": {
			"TextProcessGovernorBytesV1 uintptr = 64", "TextDomainGovernorBytesV1  uintptr = 128",
			"TextProcessCapBytesV1 uint64 = 134_217_728", "TextDomainCapBytesV1  uint64 = 100_663_296",
			"TextChargeClassCountV1", "TextChargeTransactionScratchV1", "CompareAndSwap",
			"rollbackCountersLockedV1", "releaseCountersLockedV1",
		},
		"governor tests": {
			"TestTextGovernorUsesOnlyProcessTextBytesAtomic",
			"TestTextGovernorReservationIDExhaustionRollsBackAndClosesAdmission",
		},
		"Unicode tables": {
			"Unicode 17.0.0", "textUnicode17GraphemeRangesV1",
			"textUnicode17ExtendedPictographicRangesV1", "textUnicode17InCBRangesV1",
		},
		"Unicode generator": {
			"GraphemeBreakProperty.txt", "emoji-data.txt", "DerivedCoreProperties.txt",
			"unicode17_tables_v1.go",
		},
		"facade": {
			"resolveTextPairLockedV1", "MemoryDomainSurfaceTextV2",
			"MemoryDomainOwnerSurfaceTextV2", "SurfaceTextBudgetBytesV1",
			"pair = runtimeabi.MemoryDomainBindingV1{}", "alignment != 64",
		},
		"owner":     {"map[surfaceTextAllocationKeyV1]surfaceTextAllocationV1"},
		"allocator": {"WithAllocationBytesV2", "use func([]byte) error"},
		"frontend": {
			"DiagnosticCodeSurfaceTextSealedV1 = \"TETRA2704\"",
			"surface_text_intrinsic", "core.surface_text_open_v1",
			"core.surface_text_clipboard_v1#PASTE",
		},
		"format tests": {
			"TestFormatSourcePreservesSealedSurfaceTextIntrinsicDescriptors",
		},
		"printer": {"@surface_text_intrinsic(", "fn.SurfaceTextIntrinsic"},
	}
	for label, checks := range checksByLabel {
		for _, check := range checks {
			if !strings.Contains(sourcesByLabel[label], check) {
				return nil, fmt.Errorf("%s implementation lacks %q", label, check)
			}
		}
	}
	return digests, nil
}

func validateUnicode17Implementation(root, generator, tables string) error {
	sources := []struct {
		name   string
		digest string
	}{
		{"GraphemeBreakProperty.txt", "d6b51d1d2ae5c33b451b7ed994b48f1f4dc62b2272a5831e7fd418514a6bae89"},
		{"emoji-data.txt", "2cb2bb9455cda83e8481541ecf5b6dfda66a3bb89efa3fa7c5297eccf607b72b"},
		{"DerivedCoreProperties.txt", "24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08"},
	}
	if strings.Count(tables, "Unicode 17.0.0") != 1 {
		return errors.New("generated grapheme tables do not name Unicode 17.0.0 exactly once")
	}
	for _, source := range sources {
		raw, err := readInput(
			root, filepath.Join("tools", "unicodegen", "testdata", "17.0.0", source.name),
			4<<20,
		)
		if err != nil {
			return err
		}
		binding := "// " + source.name + " SHA-256\n// " + source.digest
		if digestHex(raw) != source.digest || strings.Count(generator, source.digest) != 1 ||
			strings.Count(tables, binding) != 1 {
			return fmt.Errorf("Unicode 17 source binding mismatch for %s", source.name)
		}
	}
	return nil
}

func copyValidationInputs(root, target string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	for _, relative := range validationInputPaths {
		raw, err := readInput(rootAbs, relative, 4<<20)
		if err != nil {
			return err
		}
		destination := filepath.Join(targetAbs, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(destination, raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func readInput(root, relative string, limit int64) ([]byte, error) {
	if filepath.IsAbs(relative) || filepath.Clean(relative) != filepath.FromSlash(relative) ||
		relative == "." || strings.HasPrefix(relative, "..") {
		return nil, fmt.Errorf("invalid validation input path %q", relative)
	}
	filename := filepath.Join(root, filepath.FromSlash(relative))
	relativeCheck, err := filepath.Rel(root, filename)
	if err != nil || relativeCheck == ".." ||
		strings.HasPrefix(relativeCheck, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("validation input %q escaped root", relative)
	}
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relative, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Size() < 0 || info.Size() > limit {
		return nil, fmt.Errorf("%s is not a bounded physical regular file", relative)
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relative, err)
	}
	if int64(len(raw)) != info.Size() {
		return nil, fmt.Errorf("%s changed while it was read", relative)
	}
	return raw, nil
}

func digestHex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
