package frontend

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

func Parse(src []byte) (*Program, error) {
	file, err := ParseFile(src, "")
	if err != nil {
		return nil, err
	}
	if file.Module != "" || len(file.Imports) > 0 || len(file.Globals) > 0 ||
		len(file.Capsules) > 0 {
		return nil, fmt.Errorf(
			"module/import/global/capsule declarations require ParseFile",
		)
	}
	return &Program{
		Capsules:     file.Capsules,
		Enums:        file.Enums,
		Structs:      file.Structs,
		States:       file.States,
		Views:        file.Views,
		Actors:       file.Actors,
		Protocols:    file.Protocols,
		TypeAliases:  file.TypeAliases,
		TargetGuards: file.TargetGuards,
		Extensions:   file.Extensions,
		Impls:        file.Impls,
		Funcs:        file.Funcs,
		Tests:        file.Tests,
	}, nil
}

func ParseFile(src []byte, filename string) (*FileAST, error) {
	return parseFileWithSourceLayout(src, src, filename)
}

func parseFileWithSourceLayout(src []byte, rawSource []byte, filename string) (*FileAST, error) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	locations := &flowSourceLocations{}
	parseSrc, err := canonicalizeFlowSyntax(masked, rawSource, filename, locations)
	if err != nil {
		return nil, err
	}
	return parsePreparedSource(src, parseSrc, filename, locations)
}

// ParseFileDiagnostics performs limited top-level recovery for independent Flow
// declarations, then parses the remaining source.
func ParseFileDiagnostics(src []byte, filename string) (*FileAST, []Diagnostic) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, []Diagnostic{diagnosticFromError(err)}
	}
	topLevel := sourceTopLevelLines(src)
	recovered, diagnostics := recoverTopLevelPlannedFeatures(masked, filename, topLevel)
	file, recoveredDiagnostics := parseFileDiagnosticsWithTopLevelRecovery(
		recovered,
		filename,
		src,
		topLevel,
	)
	diagnostics = append(diagnostics, recoveredDiagnostics...)
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].Line != diagnostics[j].Line {
			return diagnostics[i].Line < diagnostics[j].Line
		}
		return diagnostics[i].Column < diagnostics[j].Column
	})
	if file != nil {
		file.Src = append([]byte(nil), src...)
	}
	return file, diagnostics
}

func ParseFileWithMigrationNormalization(
	src []byte,
	filename string,
) (*FileAST, error) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	parseSrc, err := normalizeFlowSyntax(masked, src, filename)
	if err != nil {
		return nil, err
	}
	return parsePreparedSource(src, parseSrc, filename, nil)
}

func parsePreparedSource(
	raw []byte,
	parseSrc []byte,
	filename string,
	locations *flowSourceLocations,
) (*FileAST, error) {
	p, err := newParserWithLocations(parseSrc, filename, locations)
	if err != nil {
		return nil, err
	}
	file, err := p.parseFile()
	if err != nil {
		return nil, err
	}
	file.Path = filename
	file.Src = append([]byte(nil), raw...)
	if err := validateSurfaceTextIntrinsicModuleV1(file); err != nil {
		return nil, err
	}
	return file, nil
}

// TODO(Phase 2): Replace the text editor intrinsic registry, signatures, and
// parser annotation with declarations linked through the standard C FFI.
var surfaceTextIntrinsicNamesV1 = map[string]struct{}{
	"core.surface_text_open_v1":                   {},
	"core.surface_text_close_v1":                  {},
	"core.surface_text_state_v1":                  {},
	"core.surface_text_focus_v1":                  {},
	"core.surface_text_selection_v1":              {},
	"core.surface_text_move_v1":                   {},
	"core.surface_text_mutate_v1#INSERT":          {},
	"core.surface_text_mutate_v1#REPLACE":         {},
	"core.surface_text_mutate_v1#DELETE_BACKWARD": {},
	"core.surface_text_mutate_v1#DELETE_FORWARD":  {},
	"core.surface_text_mutate_v1#UNDO":            {},
	"core.surface_text_mutate_v1#REDO":            {},
	"core.surface_text_copy_utf8_v1":              {},
	"core.surface_text_layout_start_v1":           {},
	"core.surface_text_layout_poll_v1":            {},
	"core.surface_text_layout_cancel_v1":          {},
	"core.surface_text_input_apply_v1":            {},
	"core.surface_text_clipboard_v1#COPY":         {},
	"core.surface_text_clipboard_v1#CUT":          {},
	"core.surface_text_clipboard_v1#PASTE":        {},
}

type surfaceTextIntrinsicContractV1 struct {
	registry string
	name     string
	public   bool
	params   []string
	result   string
	uses     []string
}

var surfaceTextIntrinsicContractsV1 = []surfaceTextIntrinsicContractV1{
	{
		"core.surface_text_open_v1", "open", true,
		[]string{
			"window:borrow:surface.Surface", "initial_utf8:borrow:[]u8",
			"config::TextEditorConfig", "accessibility_name:borrow:String",
		},
		"TextOpenResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_close_v1", "close", true,
		[]string{"editor:consume:text.editor"}, "TextCloseResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_state_v1", "state", true,
		[]string{"editor:borrow:text.editor"}, "TextStateResult", []string{"privacy"},
	},
	{
		"core.surface_text_focus_v1", "set_focus", true,
		[]string{"editor:inout:text.editor", "focused::Bool"}, "TextMutationResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_selection_v1", "set_selection", true,
		[]string{"editor:inout:text.editor", "selection::TextSelection"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_move_v1", "move", true,
		[]string{"editor:inout:text.editor", "motion::TextMotion", "extend::Bool"},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#INSERT", "insert", true,
		[]string{"editor:inout:text.editor", "utf8:borrow:[]u8"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#REPLACE", "replace", true,
		[]string{
			"editor:inout:text.editor", "selection::TextSelection", "utf8:borrow:[]u8",
		},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#DELETE_BACKWARD", "delete_backward", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#DELETE_FORWARD", "delete_forward", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#UNDO", "undo", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#REDO", "redo", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_copy_utf8_v1", "copy_utf8", true,
		[]string{
			"editor:borrow:text.editor", "selection::TextSelection", "out:inout:[]u8",
		},
		"TextReadResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_start_v1", "layout_start", true,
		[]string{"editor:inout:text.editor", "spec::TextLayoutSpec"}, "TextLayoutStartResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_poll_v1", "layout_poll", true,
		[]string{"editor:inout:text.editor", "job:consume:text.layout_job"},
		"TextLayoutPollResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_cancel_v1", "layout_cancel", true,
		[]string{"editor:inout:text.editor", "job:consume:text.layout_job"},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_input_apply_v1", "apply_input", false,
		[]string{"editor:inout:text.editor", "event:consume:text.input_event"}, "TextInputResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#COPY", "clipboard_copy", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#CUT", "clipboard_cut", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#PASTE", "clipboard_paste", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
}

func validateSurfaceTextIntrinsicModuleV1(file *FileAST) error {
	if file == nil {
		return nil
	}
	count := 0
	var position Position
	for _, fn := range file.Funcs {
		if fn == nil || fn.SurfaceTextIntrinsic == "" {
			continue
		}
		count++
		if position.Line == 0 {
			position = fn.Pos
		}
	}
	if count == 0 {
		return nil
	}
	canonicalSuffix := filepath.ToSlash(filepath.Join("lib", "core", "widgets", "text_editor.tetra"))
	cleanPath := filepath.ToSlash(filepath.Clean(file.Path))
	pathMatches := cleanPath == canonicalSuffix || strings.HasSuffix(cleanPath, "/"+canonicalSuffix)
	if file.Module != "lib.core.widgets.text_editor" || !pathMatches ||
		count != len(surfaceTextIntrinsicContractsV1) ||
		len(file.Funcs) != len(surfaceTextIntrinsicContractsV1) ||
		len(file.Imports) != 1 || file.Imports[0].Path != "lib.core.surface" ||
		file.Imports[0].Alias != "surface" || file.Imports[0].Public ||
		len(file.Imports[0].Items) != 0 ||
		len(file.Capsules)+len(file.States)+len(file.Views)+len(file.Actors)+
			len(file.Protocols)+len(file.Extensions)+len(file.Impls)+len(file.Globals)+
			len(file.Tests) != 0 {
		return diagnosticCodeErrorf(
			DiagnosticCodeSurfaceTextSealedV1,
			position,
			"sealed Surface Text intrinsic module identity or declaration count mismatch",
		)
	}
	seen := make(map[string]struct{}, len(surfaceTextIntrinsicContractsV1))
	for index, contract := range surfaceTextIntrinsicContractsV1 {
		function := file.Funcs[index]
		if _, duplicate := seen[function.SurfaceTextIntrinsic]; duplicate ||
			!surfaceTextFunctionMatchesContractV1(function, contract) {
			return diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				function.Pos,
				"sealed Surface Text intrinsic descriptor mismatch at declaration %d",
				index+1,
			)
		}
		seen[function.SurfaceTextIntrinsic] = struct{}{}
	}
	if absolute, err := filepath.Abs(file.Path); err == nil {
		if resolved, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil &&
			filepath.Clean(resolved) != filepath.Clean(absolute) {
			return diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				position,
				"sealed Surface Text standard-library path resolves through a symlink",
			)
		}
	}
	return nil
}

// IsVerifiedSurfaceTextIntrinsicModuleV1 reports whether file is the exact
// sealed Surface Text standard-library source accepted by the parser.
func IsVerifiedSurfaceTextIntrinsicModuleV1(file *FileAST) bool {
	if file == nil {
		return false
	}
	for _, function := range file.Funcs {
		if function != nil && function.SurfaceTextIntrinsic != "" {
			return validateSurfaceTextIntrinsicModuleV1(file) == nil
		}
	}
	return false
}

func surfaceTextFunctionMatchesContractV1(
	function *FuncDecl,
	contract surfaceTextIntrinsicContractV1,
) bool {
	if function == nil || function.SurfaceTextIntrinsic != contract.registry ||
		function.Name != contract.name || function.Public != contract.public ||
		function.ExportName != "" || function.Async || function.HasThrows ||
		function.ReturnOwnership != "" || len(function.TypeParams) != 0 ||
		len(function.TypeParamBounds) != 0 || len(function.Body) != 0 ||
		surfaceTextTypeKeyV1(function.ReturnType) != contract.result ||
		len(function.Params) != len(contract.params) || len(function.Uses) != len(contract.uses) ||
		len(function.SemanticClauses) != 1 || function.SemanticClauses[0].Name != "privacy" ||
		function.SemanticClauses[0].Value != nil {
		return false
	}
	for index, parameter := range function.Params {
		got := parameter.Name + ":" + parameter.Ownership + ":" +
			surfaceTextTypeKeyV1(parameter.Type)
		if got != contract.params[index] {
			return false
		}
	}
	for index, use := range function.Uses {
		if use != contract.uses[index] {
			return false
		}
	}
	return true
}

func surfaceTextTypeKeyV1(reference TypeRef) string {
	switch reference.Kind {
	case TypeRefNamed:
		result := reference.Name
		if len(reference.TypeArgs) != 0 {
			arguments := make([]string, len(reference.TypeArgs))
			for index, argument := range reference.TypeArgs {
				arguments[index] = surfaceTextTypeKeyV1(argument)
			}
			result += "<" + strings.Join(arguments, ",") + ">"
		}
		return result
	case TypeRefSlice:
		if reference.Elem == nil {
			return ""
		}
		if HasGroupedCollectionElementV4(reference) {
			return "[](" + surfaceTextTypeKeyV1(*reference.Elem) + ")"
		}
		return "[]" + surfaceTextTypeKeyV1(*reference.Elem)
	case TypeRefArray:
		if reference.Elem == nil {
			return ""
		}
		if HasGroupedCollectionElementV4(reference) {
			return fmt.Sprintf("[%d](%s)", reference.Len, surfaceTextTypeKeyV1(*reference.Elem))
		}
		return fmt.Sprintf("[%d]%s", reference.Len, surfaceTextTypeKeyV1(*reference.Elem))
	case TypeRefOptional:
		if reference.Elem == nil {
			return ""
		}
		return surfaceTextTypeKeyV1(*reference.Elem) + "?"
	default:
		return ""
	}
}

type parser struct {
	allowUnitReturn       bool
	shader                bool
	castType              bool
	l                     *lexer
	prev                  token
	cur                   token
	peek                  token
	suppressStructLiteral bool
	closureSeq            int
	closureDecls          []*FuncDecl
	optionalSeq           int
	interpolation         Position
	interpolationDecls    []*FuncDecl
	formatSurface         *formatSurface
}

func newParser(src []byte, filename string) (*parser, error) {
	return newParserWithLocations(src, filename, nil)
}

func newParserWithLocations(
	src []byte,
	filename string,
	locations *flowSourceLocations,
) (*parser, error) {
	l := newLexer(src, filename)
	l.flowLocations = locations
	p := &parser{l: l}
	tok, err := p.l.nextToken()
	if err != nil {
		return nil, err
	}
	p.cur = tok
	tok, err = p.l.nextToken()
	if err != nil {
		return nil, err
	}
	p.peek = tok
	return p, nil
}

func (p *parser) next() error {
	tok, err := p.l.nextToken()
	if err != nil {
		return err
	}
	p.prev, p.cur = p.cur, p.peek
	p.peek = tok
	return nil
}

func (p *parser) parseFile() (*FileAST, error) {
	file := &FileAST{}
	seenFunc := false
	seenStruct := false
	seenEnum := false
	seenState := false
	seenView := false
	seenActor := false
	seenGlobal := false
	seenCapsule := false
	activeGuard := -1
	for {
		if activeGuard >= 0 {
			file.TargetGuards[activeGuard].End = p.cur.pos
			activeGuard = -1
		}
		if p.cur.typ == TokenEOF {
			break
		}
		if p.cur.typ == TokenAt && p.peek.lit == "cfg" {
			guard, err := p.parseTargetGuard()
			if err != nil {
				return nil, err
			}
			activeGuard = len(file.TargetGuards)
			file.TargetGuards = append(file.TargetGuards, guard)
		}
		public := false
		if p.cur.typ == TokenPub {
			public = true
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		switch p.cur.typ {
		case TokenUnsafe:
			if public || p.peek.typ != TokenIdent || p.peek.lit != "global_asm" {
				return nil, p.unexpected("unsafe global_asm declaration")
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			source, err := p.parseGlobalAssembly()
			if err != nil {
				return nil, err
			}
			file.GlobalAssembly = append(file.GlobalAssembly, source)
			seenGlobal = true
			continue
		case TokenSemicolon:
			if public {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"pub must be followed by a declaration or import",
				)
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		case TokenModule:
			if public {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"pub cannot apply to module declarations",
				)
			}
			if seenFunc || seenStruct || seenEnum || seenState || seenView ||
				seenActor ||
				seenGlobal ||
				seenCapsule {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"module must appear before declarations",
				)
			}
			if file.Module != "" {
				return nil, diagnosticErrorf(p.cur.pos, "duplicate module declaration")
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			path, err := p.parsePath()
			if err != nil {
				return nil, err
			}
			file.Module = path
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		case TokenImport:
			pos := p.cur.pos
			if seenFunc || seenStruct || seenEnum || seenState || seenView ||
				seenActor ||
				seenGlobal ||
				seenCapsule {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"import must appear before declarations",
				)
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			path, items, err := p.parseImportPath()
			if err != nil {
				return nil, err
			}
			alias := ""
			if len(items) > 0 {
				if p.cur.typ == TokenAs {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"selective imports cannot use module alias",
					)
				}
			} else if p.cur.typ == TokenAs {
				if err := p.next(); err != nil {
					return nil, err
				}
				aliasTok, err := p.expect(TokenIdent)
				if err != nil {
					return nil, err
				}
				alias = aliasTok.lit
			} else {
				parts := strings.Split(path, ".")
				alias = parts[len(parts)-1]
			}
			file.Imports = append(
				file.Imports,
				ImportDecl{
					At:     pos,
					Path:   path,
					Alias:  alias,
					Items:  items,
					Public: public,
				},
			)
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		case TokenStruct:
			if seenFunc || seenView || seenActor || seenGlobal {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"struct must appear before globals/functions",
				)
			}
			seenStruct = true
			st, err := p.parseStructDecl(public)
			if err != nil {
				return nil, err
			}
			file.Structs = append(file.Structs, st)
			continue
		case TokenEnum:
			if seenFunc || seenView || seenActor || seenGlobal {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"enum must appear before globals/functions",
				)
			}
			seenEnum = true
			en, err := p.parseEnumDecl(public)
			if err != nil {
				return nil, err
			}
			file.Enums = append(file.Enums, en)
			continue
		case TokenIdent:
			switch p.cur.lit {
			case "extern":
				funcs, globals, err := p.parseExternBlock(public)
				if err != nil {
					return nil, err
				}
				file.Funcs = append(file.Funcs, funcs...)
				file.Globals = append(file.Globals, globals...)
				seenFunc = seenFunc || len(funcs) != 0
				seenGlobal = seenGlobal || len(globals) != 0
				continue
			case "typealias", "type":
				alias, err := p.parseTypeAlias(public)
				if err != nil {
					return nil, err
				}
				file.TypeAliases = append(file.TypeAliases, alias)
				continue
			case "repr", "union":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"struct must appear before globals/functions",
					)
				}
				repr := StructReprDefault
				if p.cur.lit == "repr" {
					var err error
					repr, err = p.parseRepr()
					if err != nil {
						return nil, err
					}
				}
				if p.cur.typ == TokenEnum {
					seenEnum = true
					switch repr {
					case "u8", "u16", "u32", "u64", "i32":
					default:
						return nil, diagnosticErrorf(
							p.cur.pos, "unsupported enum representation '%s'", repr,
						)
					}
					en, err := p.parseEnumDecl(public)
					if err != nil {
						return nil, err
					}
					en.Repr = repr
					file.Enums = append(file.Enums, en)
					continue
				}
				seenStruct = true
				st, err := p.parseStructDeclWithRepr(public, repr)
				if err != nil {
					return nil, err
				}
				file.Structs = append(file.Structs, st)
				continue
			case "state":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"state must appear before views/globals/functions",
					)
				}
				seenState = true
				st, err := p.parseStateDecl(public)
				if err != nil {
					return nil, err
				}
				file.States = append(file.States, st)
				continue
			case "view":
				if seenFunc || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"view must appear before globals/functions",
					)
				}
				seenView = true
				view, err := p.parseViewDecl(public)
				if err != nil {
					return nil, err
				}
				file.Views = append(file.Views, view)
				continue
			case "impl":
				if public {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"pub cannot apply to impl declarations",
					)
				}
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"impl must appear before globals/functions",
					)
				}
				impl, err := p.parseImplDecl()
				if err != nil {
					return nil, err
				}
				file.Impls = append(file.Impls, impl)
				continue
			case "protocol":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"protocol must appear before globals/functions",
					)
				}
				proto, err := p.parseProtocolDecl(public)
				if err != nil {
					return nil, err
				}
				file.Protocols = append(file.Protocols, proto)
				continue
			case "extension":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"extension must appear before globals/functions",
					)
				}
				ext, err := p.parseExtensionDecl(public)
				if err != nil {
					return nil, err
				}
				file.Extensions = append(file.Extensions, ext)
				if len(ext.TypeParams) == 0 && len(ext.Target.TypeArgs) == 0 {
					file.Funcs = append(file.Funcs, ext.Methods...)
				}
				continue
			case "service":
				if !public {
					return nil, diagnosticErrorf(p.cur.pos, "a service must be public")
				}
				for _, prev := range file.Funcs {
					if prev.Service != "" {
						return nil, diagnosticErrorf(p.cur.pos, "only one service per module")
					}
				}
				seenFunc = true
				methods, err := p.parseService()
				if err != nil {
					return nil, err
				}
				file.Funcs = append(file.Funcs, methods...)
				continue
			case "actor":
				if seenFunc || seenView || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"actor must appear before globals/functions",
					)
				}
				seenActor = true
				actor, err := p.parseActorDecl(public)
				if err != nil {
					return nil, err
				}
				file.Actors = append(file.Actors, actor)
				file.Funcs = append(file.Funcs, actor.Methods...)
				continue
			case "closure":
				seenFunc = true
				fn, err := p.parseClosureDecl(public)
				if err != nil {
					return nil, err
				}
				file.Funcs = append(file.Funcs, fn)
				continue
			case "bench":
				if public {
					return nil, diagnosticErrorf(p.cur.pos, "pub cannot apply to benchmarks")
				}
				seenFunc = true
				bench, err := p.parseTestDecl()
				if err != nil {
					return nil, err
				}
				bench.Benchmark = true
				file.Tests = append(file.Tests, bench)
				continue
			case "property":
				if seenFunc || seenActor {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"global must appear before functions",
					)
				}
				seenGlobal = true
				glob, err := p.parsePropertyDecl(public)
				if err != nil {
					return nil, err
				}
				file.Globals = append(file.Globals, glob)
				continue
			case "capsule":
				if seenFunc || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"capsule must appear before globals/functions",
					)
				}
				seenCapsule = true
				capsule, err := p.parseCapsuleDecl(public)
				if err != nil {
					return nil, err
				}
				file.Capsules = append(file.Capsules, capsule)
				continue
			default:
				if feature, ok := plannedFeatureFromToken(p.cur); ok {
					return nil, plannedFeatureError(p.cur.pos, feature)
				}
				return nil, p.unexpected(
					"module/import/capsule/enum/struct/state/view/extension/var/val/const/fn/closure",
				)
			}
		case TokenVar, TokenVal, TokenConst:
			if seenFunc || seenActor {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"global must appear before functions",
				)
			}
			seenGlobal = true
			glob, err := p.parseGlobalDecl(public)
			if err != nil {
				return nil, err
			}
			file.Globals = append(file.Globals, glob)
			continue
		case TokenAt:
			attrs, err := p.parseDeclarationAttributes()
			if err != nil {
				return nil, err
			}
			if p.cur.typ == TokenVar || p.cur.typ == TokenVal || p.cur.typ == TokenConst {
				if seenFunc || seenActor || attrs.export != "" || attrs.surface != "" ||
					attrs.shader != (ShaderAttributes{}) ||
					attrs.driver.Naked || attrs.driver.Interrupt || attrs.driver.Inline != "" ||
					attrs.driver.Cold {
					return nil, diagnosticErrorf(p.cur.pos, "invalid attributes on a global")
				}
				seenGlobal = true
				glob, err := p.parseGlobalDecl(public)
				if err != nil {
					return nil, err
				}
				glob.Driver = attrs.driver
				file.Globals = append(file.Globals, glob)
				continue
			}
			seenFunc = true
			fn, err := p.parseAttributedFunc(public, *attrs)
			if err != nil {
				return nil, err
			}
			file.Funcs = append(file.Funcs, fn)
		case TokenFn, TokenFun, TokenAsync:
			seenFunc = true
			fn, err := p.parseFuncDecl(public)
			if err != nil {
				return nil, err
			}
			file.Funcs = append(file.Funcs, fn)
		case TokenTest:
			if public {
				return nil, diagnosticErrorf(p.cur.pos, "pub cannot apply to tests")
			}
			seenFunc = true
			test, err := p.parseTestDecl()
			if err != nil {
				return nil, err
			}
			file.Tests = append(file.Tests, test)
		default:
			if feature, ok := plannedFeatureFromToken(p.cur); ok {
				return nil, plannedFeatureError(p.cur.pos, feature)
			}
			return nil, p.unexpected(
				"module/import/capsule/enum/struct/state/view/extension/var/val/fn/closure",
			)
		}
	}
	file.Funcs = append(file.Funcs, p.closureDecls...)
	file.Funcs = append(file.Funcs, p.interpolationDecls...)
	file.Interpolation = p.interpolation
	return file, nil
}

func (p *parser) parseImplDecl() (*ImplDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "impl" {
		return nil, p.unexpected("impl")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	params, bounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	typ, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	protoPos := p.cur.pos
	protoParts, err := p.parsePathParts()
	if err != nil {
		return nil, err
	}
	var bindings []AssociatedTypeDecl
	if p.cur.typ == TokenLBrace {
		bindings, err = p.parseAssociatedTypeBindings()
		if err != nil {
			return nil, err
		}
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &ImplDecl{
		At:              pos,
		Type:            typ,
		TypeParams:      params,
		TypeParamBounds: bounds,
		AssociatedTypes: bindings,
		Protocol: TypeRef{
			At:   protoPos,
			Kind: TypeRefNamed,
			Name: strings.Join(protoParts, "."),
		},
	}, nil
}

func (p *parser) parseProtocolDecl(public bool) (*ProtocolDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "protocol" {
		return nil, p.unexpected("protocol")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var requirements []FuncSigDecl
	var associated []AssociatedTypeDecl
	seen := map[string]struct{}{}
	seenTypes := map[string]bool{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ == TokenIdent && p.cur.lit == "type" {
			decl, err := p.parseAssociatedType(false)
			if err != nil {
				return nil, err
			}
			if seenTypes[decl.Name] {
				return nil, diagnosticErrorf(decl.At, "duplicate associated type '%s'", decl.Name)
			}
			seenTypes[decl.Name] = true
			associated = append(associated, decl)
			continue
		}
		req, err := p.parseFuncSignatureDecl()
		if err != nil {
			return nil, err
		}
		if _, exists := seen[req.Name]; exists {
			return nil, diagnosticErrorf(
				req.At,
				"duplicate protocol requirement '%s'",
				req.Name,
			)
		}
		seen[req.Name] = struct{}{}
		requirements = append(requirements, req)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(requirements) == 0 && len(associated) == 0 {
		return nil, diagnosticErrorf(pos, "protocol requires at least one requirement")
	}
	return &ProtocolDecl{
		At:              pos,
		Name:            nameTok.lit,
		Public:          public,
		Requirements:    requirements,
		AssociatedTypes: associated,
	}, nil
}

func (p *parser) parseFuncSignatureDecl() (FuncSigDecl, error) {
	async := false
	if p.cur.typ == TokenAsync {
		async = true
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
	}
	if p.cur.typ != TokenFn && p.cur.typ != TokenFun {
		return FuncSigDecl{}, p.unexpected("fn/fun")
	}
	if err := p.next(); err != nil {
		return FuncSigDecl{}, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return FuncSigDecl{}, err
	}
	typeParams, err := p.parseTypeParams()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return FuncSigDecl{}, err
	}
	params, err := p.parseParams()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return FuncSigDecl{}, err
	}
	retType := TypeRef{At: nameTok.pos, Kind: TypeRefNamed, Name: "void"}
	var returnOwnership string
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
		retType, returnOwnership, err = p.parseReturnTypeRef()
		if err != nil {
			return FuncSigDecl{}, err
		}
	default:
		if p.cur.pos.Line == nameTok.pos.Line && p.cur.typ != TokenRBrace &&
			p.cur.typ != TokenLBrace && p.cur.typ != TokenSemicolon && p.cur.typ != TokenUses {
			return FuncSigDecl{}, p.unexpected("-> or :")
		}
	}
	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return FuncSigDecl{}, err
		}
		throws = parsed
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if len(clauses) > 0 {
		return FuncSigDecl{}, diagnosticErrorf(
			clauses[0].At,
			"semantic clauses are not allowed in protocol requirements",
		)
	}
	hasDefault := p.cur.typ == TokenLBrace
	var body []Stmt
	if hasDefault {
		oldUnit := p.allowUnitReturn
		p.allowUnitReturn = retType.Name == "void" || retType.Name == "Void" || retType.Name == "unit"
		body, err = p.parseBlock()
		p.allowUnitReturn = oldUnit
		if err != nil {
			return FuncSigDecl{}, err
		}
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return FuncSigDecl{}, err
	}
	return FuncSigDecl{
		At:              nameTok.pos,
		Name:            nameTok.lit,
		TypeParams:      typeParams,
		Async:           async,
		ReturnType:      retType,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		HasThrows:       hasThrows,
		Params:          params,
		Uses:            uses,
		HasDefault:      hasDefault,
		DefaultBody:     body,
	}, nil
}

func (p *parser) parseExtensionDecl(public bool) (*ExtensionDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "extension" {
		return nil, p.unexpected("extension")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	params, bounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	target, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var methods []*FuncDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fn, err := p.parseFuncDecl(public)
		if err != nil {
			return nil, err
		}
		fn.ExtensionOf = target.Name
		fn.Name = target.Name + "." + fn.Name
		methods = append(methods, fn)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, diagnosticErrorf(pos, "extension requires at least one method")
	}
	return &ExtensionDecl{
		At:              pos,
		Target:          target,
		Public:          public,
		Methods:         methods,
		TypeParams:      params,
		TypeParamBounds: bounds,
	}, nil
}

func (p *parser) parseActorDecl(public bool) (*ActorDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "actor" {
		return nil, p.unexpected("actor")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []StateFieldDecl
	seenFields := map[string]struct{}{}
	var methods []*FuncDecl
	seenMethods := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		switch p.cur.typ {
		case TokenVar, TokenVal, TokenConst:
			field, err := p.parseActorStateField()
			if err != nil {
				return nil, err
			}
			if _, exists := seenFields[field.Name]; exists {
				return nil, diagnosticErrorf(
					field.At,
					"duplicate actor state field '%s'",
					field.Name,
				)
			}
			seenFields[field.Name] = struct{}{}
			fields = append(fields, field)
			continue
		case TokenAt, TokenFn, TokenFun, TokenAsync:
		default:
			return nil, p.unsupportedActorMemberDiagnostic()
		}
		fn, err := p.parseFuncDecl(public)
		if err != nil {
			return nil, err
		}
		for _, param := range fn.Params {
			if param.Name == "self" {
				return nil, diagnosticErrorf(
					param.At,
					("actor methods do not support explicit self parameters yet; use " +
						"core.self() inside the method body"),
				)
			}
		}
		if _, exists := seenMethods[fn.Name]; exists {
			return nil, diagnosticErrorf(fn.Pos, "duplicate actor method '%s'", fn.Name)
		}
		seenMethods[fn.Name] = struct{}{}
		fn.Name = nameTok.lit + "." + fn.Name
		methods = append(methods, fn)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, diagnosticErrorf(pos, "actor requires at least one method")
	}
	return &ActorDecl{
		At:      pos,
		Name:    nameTok.lit,
		Public:  public,
		Fields:  fields,
		Methods: methods,
	}, nil
}

func (p *parser) parseActorStateField() (StateFieldDecl, error) {
	declTok := p.cur
	fieldPos := declTok.pos
	if err := p.next(); err != nil {
		return StateFieldDecl{}, err
	}
	fieldNameTok, err := p.expect(TokenIdent)
	if err != nil {
		return StateFieldDecl{}, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return StateFieldDecl{}, err
	}
	typeRef, err := p.parseTypeRef()
	if err != nil {
		return StateFieldDecl{}, err
	}
	var init Expr
	if p.cur.typ == TokenAssign {
		if err := p.next(); err != nil {
			return StateFieldDecl{}, err
		}
		initExpr, err := p.parseExpr()
		if err != nil {
			return StateFieldDecl{}, err
		}
		init = initExpr
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return StateFieldDecl{}, err
	}
	return StateFieldDecl{
		At:      fieldPos,
		Name:    fieldNameTok.lit,
		Type:    typeRef,
		Mutable: declTok.typ == TokenVar,
		Const:   declTok.typ == TokenConst,
		Init:    init,
	}, nil
}

func (p *parser) unsupportedActorMemberDiagnostic() error {
	if p.cur.typ == TokenIdent {
		switch p.cur.lit {
		case "state":
			return diagnosticErrorf(
				p.cur.pos,
				"actor declarations do not support nested state blocks yet; define state outside the actor",
			)
		case "self":
			return diagnosticErrorf(
				p.cur.pos,
				"actor declarations do not support self members yet; use core.self() inside a func method",
			)
		default:
			return diagnosticErrorf(
				p.cur.pos,
				"actor state fields must use 'val' or 'const'",
			)
		}
	}
	return diagnosticErrorf(
		p.cur.pos,
		"actor declarations currently support state fields and func methods only",
	)
}

func (p *parser) parseTestDecl() (*TestDecl, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenString)
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &TestDecl{At: pos, Name: string(nameTok.str), Body: body}, nil
}

func (p *parser) parseGlobalDecl(public bool) (*GlobalDecl, error) {
	if p.cur.typ != TokenVar && p.cur.typ != TokenVal && p.cur.typ != TokenConst {
		return nil, p.unexpected("var/val/const")
	}
	pos := p.cur.pos
	declTok := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeRef := TypeRef{At: pos, Kind: TypeRefNamed, Name: ""}
	if p.cur.typ == TokenColon {
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		typeRef = parsed
	} else if declTok.typ == TokenVar {
		return nil, diagnosticErrorf(p.cur.pos, "global var requires an explicit type annotation")
	}

	var init Expr
	switch declTok.typ {
	case TokenVar:
		if p.cur.typ == TokenAssign {
			if err := p.next(); err != nil {
				return nil, err
			}
			expr, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			init = expr
		}
	case TokenVal, TokenConst:
		if _, err := p.expect(TokenAssign); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		init = expr
	default:
		return nil, p.unexpected("var/val/const")
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	mutable := declTok.typ == TokenVar
	return &GlobalDecl{
		At:      pos,
		Name:    nameTok.lit,
		Type:    typeRef,
		Mutable: mutable,
		Const:   declTok.typ == TokenConst,
		Public:  public,
		Init:    init,
	}, nil
}

func (p *parser) parsePropertyDecl(public bool) (*GlobalDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "property" {
		return nil, p.unexpected("property")
	}
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	typeRef, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	var init Expr
	if p.cur.typ == TokenAssign {
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		init = expr
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &GlobalDecl{
		At:     pos,
		Name:   nameTok.lit,
		Type:   typeRef,
		Public: public,
		Init:   init,
	}, nil
}

func (p *parser) parseCapsuleDecl(public bool) (*CapsuleDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "capsule" {
		return nil, p.unexpected("capsule")
	}
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var entries []CapsuleEntryDecl
	seen := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		entryPos := p.cur.pos
		parts, err := p.parsePathParts()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenColon {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		key := strings.Join(parts, ".")
		if _, ok := seen[key]; ok {
			return nil, diagnosticErrorf(
				entryPos,
				"duplicate capsule metadata key '%s'",
				key,
			)
		}
		seen[key] = struct{}{}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		entries = append(entries, CapsuleEntryDecl{
			At:    entryPos,
			Key:   key,
			Value: value,
		})
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, diagnosticErrorf(
			pos,
			"capsule requires at least one metadata entry",
		)
	}
	return &CapsuleDecl{
		At:      pos,
		Name:    nameTok.lit,
		Public:  public,
		Entries: entries,
	}, nil
}

func (p *parser) parseStateDecl(public bool) (*StateDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "state" {
		return nil, p.unexpected("state")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []StateFieldDecl
	seen := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ != TokenVar && p.cur.typ != TokenVal && p.cur.typ != TokenConst {
			return nil, p.unexpected("var/val/const")
		}
		declTok := p.cur
		fieldPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		fieldNameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[fieldNameTok.lit]; exists {
			return nil, diagnosticErrorf(
				fieldNameTok.pos,
				"duplicate state field '%s'",
				fieldNameTok.lit,
			)
		}
		seen[fieldNameTok.lit] = struct{}{}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		typeRef, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenAssign); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		fields = append(fields, StateFieldDecl{
			At:      fieldPos,
			Name:    fieldNameTok.lit,
			Type:    typeRef,
			Mutable: declTok.typ == TokenVar,
			Const:   declTok.typ == TokenConst,
			Init:    value,
		})
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, diagnosticErrorf(pos, "state requires at least one field")
	}
	return &StateDecl{At: pos, Name: nameTok.lit, Public: public, Fields: fields}, nil
}
