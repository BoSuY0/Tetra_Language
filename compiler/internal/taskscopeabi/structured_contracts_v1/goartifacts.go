package structuredcontractsv1

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// goFileV1 is the parsed constant and struct surface of one generated file.
type goFileV1 struct {
	constNames []string
	consts     map[string]string
	structs    map[string]*ast.StructType
	arrayLens  []string
}

func parseGoFileV1(source []byte) (goFileV1, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "generated.go", source, 0)
	if err != nil {
		return goFileV1{}, rejectV1("GO_ARTIFACT", "parse: %v", err)
	}
	parsed := goFileV1{consts: map[string]string{}, structs: map[string]*ast.StructType{}}
	for _, decl := range file.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range general.Specs {
			switch typed := spec.(type) {
			case *ast.ValueSpec:
				collectValueSpecV1(&parsed, general.Tok, typed)
			case *ast.TypeSpec:
				if structType, ok := typed.Type.(*ast.StructType); ok {
					parsed.structs[typed.Name.Name] = structType
				}
			}
		}
	}
	return parsed, nil
}

func collectValueSpecV1(parsed *goFileV1, tok token.Token, spec *ast.ValueSpec) {
	if tok == token.CONST {
		for index, name := range spec.Names {
			if index < len(spec.Values) {
				if value, ok := literalV1(spec.Values[index]); ok {
					parsed.constNames = append(parsed.constNames, name.Name)
					parsed.consts[name.Name] = value
				}
			}
		}
		return
	}
	array, ok := spec.Type.(*ast.ArrayType)
	if !ok || len(spec.Names) != 1 || spec.Names[0].Name != "_" {
		return
	}
	binary, ok := array.Len.(*ast.BinaryExpr)
	if !ok || binary.Op != token.SUB {
		return
	}
	left, leftOK := binary.X.(*ast.BasicLit)
	right, rightOK := binary.Y.(*ast.Ident)
	if leftOK && rightOK && left.Kind == token.INT &&
		strings.HasPrefix(right.Name, "_taskScopeBindingActualOffset") {
		parsed.arrayLens = append(parsed.arrayLens, left.Value)
	}
}

// literalV1 evaluates integer literals and concatenated string literals.
func literalV1(expr ast.Expr) (string, bool) {
	switch typed := expr.(type) {
	case *ast.BasicLit:
		if typed.Kind == token.INT {
			return strings.ReplaceAll(typed.Value, "_", ""), true
		}
		if typed.Kind == token.STRING {
			value, err := strconv.Unquote(typed.Value)
			return value, err == nil
		}
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return "", false
		}
		left, leftOK := literalV1(typed.X)
		right, rightOK := literalV1(typed.Y)
		_, leftIsInt := strconv.ParseUint(left, 10, 64)
		if leftOK && rightOK && leftIsInt != nil {
			return left + right, true
		}
	}
	return "", false
}

func (f goFileV1) requireV1(name, want string) error {
	if got, ok := f.consts[name]; !ok || got != want {
		return rejectV1("GO_ARTIFACT", "const %s = %q, derived %q", name, got, want)
	}
	return nil
}

func uintTextV1(value uint64) string { return strconv.FormatUint(value, 10) }

// goTypeSizeV1 sizes the Go field types a generated record may use.
func goTypeSizeV1(expr ast.Expr, scopeRefBytes uint64) (uint64, bool) {
	switch typed := expr.(type) {
	case *ast.Ident:
		sizes := map[string]uint64{
			"uint64": 8, "uint32": 4, "int32": 4, "ScopeRefV1": scopeRefBytes,
		}
		size, ok := sizes[typed.Name]
		return size, ok
	case *ast.SelectorExpr:
		if pkg, ok := typed.X.(*ast.Ident); ok && pkg.Name == "atomic" {
			sizes := map[string]uint64{"Uint64": 8, "Uint32": 4}
			size, ok := sizes[typed.Sel.Name]
			return size, ok
		}
	case *ast.ArrayType:
		length, ok := typed.Len.(*ast.BasicLit)
		if !ok || length.Kind != token.INT {
			return 0, false
		}
		count, err := strconv.ParseUint(length.Value, 10, 64)
		if err != nil {
			return 0, false
		}
		if element, ok := typed.Elt.(*ast.Ident); ok && element.Name == "byte" {
			return count, true
		}
		size, ok := goTypeSizeV1(typed.Elt, scopeRefBytes)
		return size * count, ok
	}
	return 0, false
}

// goFieldNameMatchesV1 binds a Go field to its physical snake_case name.
func goFieldNameMatchesV1(goName, physical string) bool {
	aliases := map[string]string{"prev_handle": "PreviousHandle"}
	if alias, ok := aliases[physical]; ok {
		return goName == alias
	}
	return strings.ToLower(goName) == strings.ReplaceAll(physical, "_", "")
}

// CheckScopeLayoutGoV1 binds task_scope_layout_v1.go to the derived rows.
func CheckScopeLayoutGoV1(source []byte, artifacts ArtifactsV1) error {
	file, err := parseGoFileV1(source)
	if err != nil {
		return err
	}
	d := artifacts.Derived
	top := map[string]string{
		"TaskScopeStructuredMappingBytesV1":  uintTextV1(d.MappingBytes),
		"TaskScopeOwnerCountV1":              uintTextV1(d.Owners),
		"TaskScopeRowsPerOwnerV1":            uintTextV1(d.ScopesPerOwner),
		"TaskScopeRowCountV1":                uintTextV1(d.ScopeRows),
		"TaskScopeCompleteFixedStateBytesV1": uintTextV1(d.CompleteFixedBytes),
		"TaskScopeDynamicStateBytesV1":       uintTextV1(d.DynamicStateBytes),
		"TaskScopePhysicalContractSHA256V1":  artifacts.Pins.StructuredActive,
		"TaskScopeSourceAPISHA256V1":         artifacts.Pins.RuntimeSourceAPI,
	}
	for name, want := range top {
		if err := file.requireV1(name, want); err != nil {
			return err
		}
	}
	for _, record := range d.Records {
		if err := checkGoRecordV1(file, record, d.ScopeRefBytes); err != nil {
			return err
		}
	}
	return nil
}

func checkGoRecordV1(file goFileV1, record RecordV1, scopeRefBytes uint64) error {
	for suffix, want := range map[string]uint64{
		"BytesV1": record.Size, "AlignV1": record.Align, "CountV1": record.Count,
	} {
		if err := file.requireV1(record.GoName+suffix, uintTextV1(want)); err != nil {
			return err
		}
	}
	var offsets []string
	for _, name := range file.constNames {
		if strings.HasPrefix(name, record.GoName) && strings.HasSuffix(name, "OffsetV1") {
			offsets = append(offsets, file.consts[name])
		}
	}
	if len(offsets) != len(record.Fields) {
		return rejectV1("GO_ARTIFACT", "%s has %d offset consts, derived %d fields",
			record.GoName, len(offsets), len(record.Fields))
	}
	structType, ok := file.structs[record.GoName]
	if !ok || len(structType.Fields.List) != len(record.Fields) {
		return rejectV1("GO_ARTIFACT", "%s struct is absent or has a different field count",
			record.GoName)
	}
	for index, field := range record.Fields {
		if offsets[index] != uintTextV1(field.Offset) {
			return rejectV1("GO_ARTIFACT", "%s.%s offset const %s, derived %d",
				record.GoName, field.Name, offsets[index], field.Offset)
		}
		goField := structType.Fields.List[index]
		if len(goField.Names) != 1 || !goFieldNameMatchesV1(goField.Names[0].Name, field.Name) {
			return rejectV1("GO_ARTIFACT", "%s field %d does not bind %s", record.GoName,
				index, field.Name)
		}
		size, ok := goTypeSizeV1(goField.Type, scopeRefBytes)
		if !ok || size != field.Size {
			return rejectV1("GO_ARTIFACT", "%s.%s Go size %d, derived %d", record.GoName,
				field.Name, size, field.Size)
		}
	}
	return nil
}

// CheckIOBindingGoV1 binds task_scope_io_binding_v1.go to the derived rows.
func CheckIOBindingGoV1(source []byte, artifacts ArtifactsV1) error {
	file, err := parseGoFileV1(source)
	if err != nil {
		return err
	}
	d := artifacts.Derived
	consts := map[string]uint64{
		"KernelScopeOperationBindingCountV1":        d.Binding.Count,
		"KernelScopeOperationBindingBytesV1":        d.Binding.Size,
		"KernelScopeOperationBindingMappingBytesV1": d.BindingMappingBytes,
		"KernelDeadlineServiceBytesV1":              d.Deadline.Bytes,
		"KernelScopeBindingReactorRowsV1":           d.ReactorRows,
		"KernelScopeBindingBlockingRowsV1":          d.BlockingRows,
	}
	for name, want := range consts {
		if err := file.requireV1(name, uintTextV1(want)); err != nil {
			return err
		}
	}
	if len(file.arrayLens) != len(d.Binding.Fields) {
		return rejectV1("GO_ARTIFACT", "%d binding offset assertions, derived %d fields",
			len(file.arrayLens), len(d.Binding.Fields))
	}
	for index, field := range d.Binding.Fields {
		if file.arrayLens[index] != uintTextV1(field.Offset) {
			return rejectV1("GO_ARTIFACT", "binding %s offset assertion %s, derived %d",
				field.Name, file.arrayLens[index], field.Offset)
		}
	}
	return nil
}
