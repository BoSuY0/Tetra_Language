package driver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

type LSPSymbol struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Detail string `json:"detail,omitempty"`
}

type LSPHover struct {
	Name     string `json:"name"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Contents string `json:"contents"`
}

type LSPAnalysis struct {
	URI           string        `json:"uri"`
	Diagnostics   []Diagnostic  `json:"diagnostics"`
	Symbols       []LSPSymbol   `json:"symbols"`
	Hovers        []LSPHover    `json:"hovers"`
	LocalTypes    LSPLocalTypes `json:"-"`
	ImportedFiles []string      `json:"-"`
}

type LSPLocalScope struct {
	File string
	Line int
}

type LSPLocalTypes map[LSPLocalScope]map[string]string

func AnalyzeLSPFile(path string) (result LSPAnalysis, err error) {
	op, err := beginCompilerOperation("compiler.lsp.file")
	if err != nil {
		return LSPAnalysis{}, err
	}
	defer op.Finish(&err)
	entryledger.Unrecordable("AnalyzeLSPFile", "entry replay is not implemented")
	raw, err := os.ReadFile(path)
	if err != nil {
		return LSPAnalysis{}, err
	}
	return op.analyzeLSPSource(raw, path, WorldOptions{}, false), nil
}

func AnalyzeLSPSource(src []byte, filename string) LSPAnalysis {
	analysis, err := AnalyzeLSPDocument(src, filename)
	if err != nil {
		return LSPAnalysis{
			URI: filename, Diagnostics: []Diagnostic{DiagnosticFromError(err)},
			Symbols: []LSPSymbol{}, Hovers: []LSPHover{},
		}
	}
	return analysis
}

func AnalyzeLSPDocument(src []byte, filename string) (result LSPAnalysis, err error) {
	return analyzeLSPDocument(src, filename, WorldOptions{}, true)
}

func AnalyzeLSPOverlay(
	src []byte, filename string, opt WorldOptions,
) (LSPAnalysis, error) {
	return analyzeLSPDocument(src, filename, opt, false)
}

func analyzeLSPDocument(
	src []byte, filename string, opt WorldOptions, detached bool,
) (result LSPAnalysis, err error) {
	ctx := opt.Context
	if ctx == nil {
		ctx = context.Background()
	}
	op, err := beginCompilerOperationContext(ctx, "compiler.lsp.document")
	if err != nil {
		return LSPAnalysis{}, err
	}
	defer op.Finish(&err)
	return op.analyzeLSPSource(src, filename, opt, detached), nil
}

func (compilerOperation) analyzeLSPSource(
	src []byte, filename string, opt WorldOptions, detached bool,
) LSPAnalysis {
	entryledger.Unrecordable("AnalyzeLSPSource", "entry replay is not implemented")
	out := LSPAnalysis{
		URI:         filename,
		Diagnostics: []Diagnostic{},
		Symbols:     []LSPSymbol{},
		Hovers:      []LSPHover{},
	}
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		out.Diagnostics = append(out.Diagnostics, DiagnosticFromError(err))
		return out
	}
	out.Symbols = collectLSPSymbols(file)
	out.Hovers = collectLSPHovers(file)
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	if len(file.Imports) != 0 || opt.Capsule != nil {
		path, err := filepath.Abs(filename)
		if err == nil {
			overlay := make(map[string][]byte, len(opt.Overlay)+1)
			for key, value := range opt.Overlay {
				overlay[key] = value
			}
			overlay[path] = src
			opt.Overlay = overlay
			world, err = module.LoadWorldOpt(path, opt)
		}
		if err != nil {
			// A stand-alone buffer with no disk file has no declared workspace. Keep its
			// symbols without judging whether the missing module belongs to that workspace.
			if _, diskErr := os.Stat(filename); detached && os.IsNotExist(diskErr) {
				return out
			}
			out.Diagnostics = append(out.Diagnostics, DiagnosticFromError(err))
			return out
		}
		for _, dep := range world.Files[1:] {
			if dep.Path != "" {
				out.ImportedFiles = append(out.ImportedFiles, dep.Path)
			}
		}
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{Context: opt.Context})
	if err != nil {
		out.Diagnostics = append(out.Diagnostics, DiagnosticFromError(err))
	} else {
		out.LocalTypes = lspCheckedLocalTypes(checked)
	}
	return out
}

func lspCheckedLocalTypes(checked *CheckedProgram) LSPLocalTypes {
	out := LSPLocalTypes{}
	for _, fn := range checked.Funcs {
		if fn.Decl == nil || fn.Decl.Synthetic || fn.Decl.Pos.Line < 1 {
			continue
		}
		scope := LSPLocalScope{File: fn.Decl.Pos.File, Line: fn.Decl.Pos.Line}
		locals := make(map[string]string, len(fn.Locals))
		for name, info := range fn.Locals {
			locals[name] = info.TypeName
		}
		out[scope] = locals
	}
	return out
}

func collectLSPSymbols(file *frontend.FileAST) []LSPSymbol {
	var symbols []LSPSymbol
	for _, st := range file.Structs {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   st.Name,
				Kind:   "struct",
				Line:   st.At.Line,
				Column: st.At.Col,
			},
		)
	}
	for _, st := range file.States {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   st.Name,
				Kind:   "state",
				Line:   st.At.Line,
				Column: st.At.Col,
				Detail: "state " + st.Name,
			},
		)
	}
	for _, view := range file.Views {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   view.Name,
				Kind:   "view",
				Line:   view.At.Line,
				Column: view.At.Col,
				Detail: "view " + view.Name,
			},
		)
	}
	for _, en := range file.Enums {
		symbols = append(
			symbols,
			LSPSymbol{Name: en.Name, Kind: "enum", Line: en.At.Line, Column: en.At.Col},
		)
	}
	for _, proto := range file.Protocols {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   proto.Name,
				Kind:   "protocol",
				Line:   proto.At.Line,
				Column: proto.At.Col,
				Detail: "protocol " + proto.Name,
			},
		)
	}
	for _, glob := range file.Globals {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   glob.Name,
				Kind:   globalSymbolKind(glob),
				Line:   glob.At.Line,
				Column: glob.At.Col,
				Detail: formatLSPGlobalDetail(glob),
			},
		)
	}
	for _, impl := range file.Impls {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   formatLSPImplName(impl),
				Kind:   "impl",
				Line:   impl.At.Line,
				Column: impl.At.Col,
				Detail: formatLSPImplDetail(impl),
			},
		)
	}
	for _, fn := range file.Funcs {
		if fn.ExtensionOf != "" || fn.Synthetic {
			continue
		}
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   fn.Name,
				Kind:   "function",
				Line:   fn.Pos.Line,
				Column: fn.Pos.Col,
				Detail: formatLSPFuncDetail(fn),
			},
		)
	}
	for _, ext := range file.Extensions {
		for _, fn := range ext.Methods {
			symbols = append(
				symbols,
				LSPSymbol{
					Name:   fn.Name,
					Kind:   "extension-method",
					Line:   fn.Pos.Line,
					Column: fn.Pos.Col,
					Detail: formatLSPFuncDetail(fn),
				},
			)
		}
	}
	for _, test := range file.Tests {
		symbols = append(
			symbols,
			LSPSymbol{
				Name:   test.Name,
				Kind:   "test",
				Line:   test.At.Line,
				Column: test.At.Col,
			},
		)
	}
	return symbols
}

func collectLSPHovers(file *frontend.FileAST) []LSPHover {
	var hovers []LSPHover
	for _, fn := range file.Funcs {
		if fn.ExtensionOf != "" || fn.Synthetic {
			continue
		}
		hovers = append(hovers, LSPHover{
			Name:     fn.Name,
			Line:     fn.Pos.Line,
			Column:   fn.Pos.Col,
			Contents: formatLSPFuncDetail(fn),
		})
	}
	for _, ext := range file.Extensions {
		for _, fn := range ext.Methods {
			hovers = append(
				hovers,
				LSPHover{
					Name:     fn.Name,
					Line:     fn.Pos.Line,
					Column:   fn.Pos.Col,
					Contents: formatLSPFuncDetail(fn),
				},
			)
		}
	}
	for _, st := range file.Structs {
		hovers = append(
			hovers,
			LSPHover{
				Name:     st.Name,
				Line:     st.At.Line,
				Column:   st.At.Col,
				Contents: "struct " + st.Name,
			},
		)
	}
	for _, st := range file.States {
		hovers = append(
			hovers,
			LSPHover{
				Name:     st.Name,
				Line:     st.At.Line,
				Column:   st.At.Col,
				Contents: "state " + st.Name,
			},
		)
	}
	for _, view := range file.Views {
		hovers = append(
			hovers,
			LSPHover{
				Name:     view.Name,
				Line:     view.At.Line,
				Column:   view.At.Col,
				Contents: "view " + view.Name,
			},
		)
	}
	for _, en := range file.Enums {
		hovers = append(
			hovers,
			LSPHover{
				Name:     en.Name,
				Line:     en.At.Line,
				Column:   en.At.Col,
				Contents: "enum " + en.Name,
			},
		)
	}
	for _, proto := range file.Protocols {
		hovers = append(
			hovers,
			LSPHover{
				Name:     proto.Name,
				Line:     proto.At.Line,
				Column:   proto.At.Col,
				Contents: "protocol " + proto.Name,
			},
		)
	}
	for _, glob := range file.Globals {
		hovers = append(
			hovers,
			LSPHover{
				Name:     glob.Name,
				Line:     glob.At.Line,
				Column:   glob.At.Col,
				Contents: formatLSPGlobalDetail(glob),
			},
		)
	}
	for _, impl := range file.Impls {
		hovers = append(
			hovers,
			LSPHover{
				Name:     formatLSPImplName(impl),
				Line:     impl.At.Line,
				Column:   impl.At.Col,
				Contents: formatLSPImplDetail(impl),
			},
		)
	}
	return hovers
}

func globalSymbolKind(glob *frontend.GlobalDecl) string {
	if glob.Mutable {
		return "var"
	}
	if glob.Const {
		return "const"
	}
	return "val"
}

func formatLSPGlobalDetail(glob *frontend.GlobalDecl) string {
	out := globalSymbolKind(glob) + " " + glob.Name
	if glob.Type.Name != "" || glob.Type.Elem != nil {
		out += ": " + formatLSPTypeRef(glob.Type)
	}
	return out
}

func formatLSPImplName(impl *frontend.ImplDecl) string {
	return formatLSPTypeRef(impl.Type) + ": " + formatLSPTypeRef(impl.Protocol)
}

func formatLSPImplDetail(impl *frontend.ImplDecl) string {
	return "impl " + formatLSPImplName(impl)
}

func formatLSPFuncDetail(fn *frontend.FuncDecl) string {
	params := make([]string, 0, len(fn.Params))
	for _, param := range fn.Params {
		typ := formatLSPTypeRef(param.Type) + formatWhere(param.Type, param.Name)
		if param.Ownership != "" {
			typ = param.Ownership + " " + typ
		}
		params = append(params, param.Name+": "+typ)
	}
	prefix := "func"
	if fn.Async {
		prefix = "async func"
	}
	typeParams := formatLSPTypeParams(fn.TypeParams, fn.TypeParamBounds)
	returnType := formatLSPTypeRef(fn.ReturnType)
	if fn.ReturnOwnership != "" {
		returnType = fn.ReturnOwnership + " " + returnType
	}
	detail := fmt.Sprintf(
		"%s %s%s(%s) -> %s",
		prefix,
		fn.Name,
		typeParams,
		strings.Join(params, ", "),
		returnType,
	)
	if fn.HasThrows {
		detail += " throws " + formatLSPTypeRef(fn.Throws)
	}
	if len(fn.Uses) > 0 {
		uses := append([]string(nil), fn.Uses...)
		sort.Strings(uses)
		detail += " uses " + strings.Join(uses, ", ")
	}
	return detail
}

func formatLSPTypeParams(names []string, bounds []frontend.TypeParamBound) string {
	if len(names) == 0 {
		return ""
	}
	byName := make(map[string]frontend.TypeRef, len(bounds))
	for _, bound := range bounds {
		byName[bound.Name] = bound.Bound
	}
	formatted := make([]string, 0, len(names))
	for _, name := range names {
		if bound, ok := byName[name]; ok {
			formatted = append(formatted, name+": "+formatLSPTypeRef(bound))
			continue
		}
		formatted = append(formatted, name)
	}
	return "<" + strings.Join(formatted, ", ") + ">"
}

func formatLSPFuncSigDecl(sig frontend.FuncSigDecl) string {
	params := make([]string, 0, len(sig.Params))
	for _, param := range sig.Params {
		typ := formatLSPTypeRef(param.Type) + formatWhere(param.Type, param.Name)
		if param.Ownership != "" {
			typ = param.Ownership + " " + typ
		}
		params = append(params, param.Name+": "+typ)
	}
	prefix := "func"
	if sig.Async {
		prefix = "async func"
	}
	typeParams := formatLSPTypeParams(sig.TypeParams, nil)
	returnType := formatLSPTypeRef(sig.ReturnType)
	if sig.ReturnOwnership != "" {
		returnType = sig.ReturnOwnership + " " + returnType
	}
	detail := fmt.Sprintf(
		"%s %s%s(%s) -> %s",
		prefix,
		sig.Name,
		typeParams,
		strings.Join(params, ", "),
		returnType,
	)
	if sig.HasThrows {
		detail += " throws " + formatLSPTypeRef(sig.Throws)
	}
	if len(sig.Uses) > 0 {
		uses := append([]string(nil), sig.Uses...)
		sort.Strings(uses)
		detail += " uses " + strings.Join(uses, ", ")
	}
	return detail
}

func formatLSPTypeRef(ref frontend.TypeRef) string {
	if name, vector := frontend.FormatVectorType(ref, formatLSPTypeRef); vector {
		return name
	}
	if name, grouped := frontend.FormatGroupedCollectionTypeV4(ref, formatLSPTypeRef); grouped {
		return name
	}
	switch ref.Kind {
	case frontend.TypeRefSlice:
		return "[]" + formatLSPTypeRef(*ref.Elem)
	case frontend.TypeRefArray:
		return fmt.Sprintf("[%d]%s", ref.Len, formatLSPTypeRef(*ref.Elem))
	case frontend.TypeRefOptional:
		return formatLSPTypeRef(*ref.Elem) + "?"
	case frontend.TypeRefRawPointer:
		return frontend.RawPointerTypeName(ref, formatLSPTypeRef(*ref.Elem))
	case frontend.TypeRefTuple:
		items := make([]string, len(ref.TypeArgs))
		for i, item := range ref.TypeArgs {
			items[i] = formatLSPTypeRef(item)
		}
		return formatTuple(items)
	case frontend.TypeRefFunction:
		params := make([]string, 0, len(ref.Params))
		for i, param := range ref.Params {
			formatted := formatLSPTypeRef(param)
			if i < len(ref.ParamOwnership) && ref.ParamOwnership[i] != "" {
				formatted = ref.ParamOwnership[i] + " " + formatted
			}
			params = append(params, formatted)
		}
		ret := "?"
		if ref.Return != nil {
			ret = formatLSPTypeRef(*ref.Return)
			if ref.ReturnOwnership != "" {
				ret = ref.ReturnOwnership + " " + ret
			}
		}
		out := "fn(" + strings.Join(params, ", ") + ") -> " + ret
		if ref.Throws != nil {
			out += " throws " + formatLSPTypeRef(*ref.Throws)
		}
		if len(ref.Uses) > 0 {
			uses := append([]string(nil), ref.Uses...)
			sort.Strings(uses)
			out += " uses " + strings.Join(uses, ", ")
		}
		return out
	default:
		name := canonicalLSPTypeName(ref.Name)
		if len(ref.TypeArgs) == 0 {
			return name
		}
		args := make([]string, 0, len(ref.TypeArgs))
		for _, arg := range ref.TypeArgs {
			args = append(args, formatLSPTypeRef(arg))
		}
		return name + "<" + strings.Join(args, ", ") + ">"
	}
}

func canonicalLSPTypeName(name string) string {
	switch name {
	case "Int", "i32":
		return "i32"
	case "UInt8", "Byte", "u8":
		return "u8"
	case "Bool", "bool":
		return "bool"
	case "String", "str":
		return "str"
	case "ConsentToken", "consent.token":
		return "consent.token"
	case "SecretInt", "secret.i32":
		return "secret.i32"
	default:
		return name
	}
}
