package semantics

import (
	"fmt"
	"strings"

	frontend "tetra_language/compiler/frontend/syntax"
)

// A secret has the payload's physical slots, but no fields or constructors
// visible to source code. Drop owns a separate copy of each byte extent.
const SecretDrop = "<secret.drop>"

func IsSecretOperation(name string) bool {
	return name == "secret.seal" || name == "declassify"
}

func installSecret(
	name string, types map[string]*TypeInfo, build func(string) (*TypeInfo, error),
) (*TypeInfo, error) {
	payload := strings.TrimPrefix(name, "secret.")
	if strings.HasPrefix(payload, "secret.") {
		return nil, fmt.Errorf("nested secret payload")
	}
	t, err := build(payload)
	if err != nil {
		return nil, err
	}
	if _, err := SecretByteSlots(payload, types); err != nil {
		return nil, err
	}
	info := &TypeInfo{
		Name: name, Kind: TypeOpaque, SlotCount: t.SlotCount, Public: t.Public,
		CompilerOwned: true, Opaque: true, Affine: true, DropMethod: SecretDrop,
	}
	types[name] = info
	return info, nil
}

// SecretByteSlots enumerates pointer/length pairs in value-slot order. A raw
// pointer or foreign handle cannot be copied and wiped as an owned value.
func SecretByteSlots(name string, types map[string]*TypeInfo) ([]int, error) {
	var slots []int
	var visit func(string, int) error
	visit = func(name string, base int) error {
		t := types[name]
		if t == nil || t.DropMethod != "" || t.SlotCount <= 0 {
			return fmt.Errorf("unsupported secret payload %q", name)
		}
		if name == "str" || name == "[]u8" {
			slots = append(slots, base)
			return nil
		}
		if k := ScalarKind(name, types); k.Integer() || k.Float() || name == "bool" || name == "char" {
			return nil
		}
		if t.Kind != TypeStruct || len(t.Fields) == 0 || t.CompilerOwned {
			return fmt.Errorf("secret payload %q must have a known value layout", name)
		}
		for _, f := range t.Fields {
			if err := visit(f.TypeName, base+f.Offset); err != nil {
				return err
			}
		}
		return nil
	}
	err := visit(name, 0)
	return slots, err
}

func secretResult(
	e *frontend.CallExpr, types map[string]*TypeInfo, infer func(frontend.Expr) (string, error),
) (string, error) {
	if e.Name == "secret.seal" && len(e.Args) != 1 {
		return "", privacyDiagnosticf(e.At, "expected secret.seal(value)")
	}
	if e.Name == "declassify" && len(e.Args) != 2 {
		return "", privacyDiagnosticf(e.At, "expected declassify(value, consent_token)")
	}
	name, err := infer(e.Args[0])
	if err != nil {
		return "", err
	}
	if e.Name == "secret.seal" {
		name = "secret." + name
		if _, err := ensureTypeInfo(name, types); err != nil {
			return "", privacyDiagnosticf(e.At, "%v", err)
		}
		return name, nil
	}
	payload, ok := strings.CutPrefix(name, "secret.")
	if !ok {
		return "", privacyDiagnosticf(e.At, "declassify requires a secret value")
	}
	return payload, nil
}

func checkSecretOperation(
	e *frontend.CallExpr, types map[string]*TypeInfo, locals map[string]LocalInfo,
	effects *effectContext, analysis *functionAnalysisState,
	check func(frontend.Expr) (string, error),
) (string, error) {
	if err := effects.require(e.At, "privacy"); err != nil {
		return "", err
	}
	if e.Name == "declassify" && analysis != nil && len(e.Args) == 2 {
		previous := analysis.secretRead
		analysis.secretRead = e.Args[0]
		defer func() { analysis.secretRead = previous }()
	}
	result, err := secretResult(e, types, check)
	if err != nil {
		return "", err
	}
	if e.Name == "declassify" {
		token, ok := e.Args[1].(*frontend.IdentExpr)
		if !ok || analysis == nil || analysis.consentParameter == "" ||
			token.Name != analysis.consentParameter || locals[token.Name].TypeName != "consent.token" {
			return "", privacyDiagnosticf(e.At, "declassify requires the consent(token) parameter")
		}
		if _, err := check(token); err != nil {
			return "", err
		}
		if _, ok := e.Args[0].(*frontend.IdentExpr); !ok {
			return "", privacyDiagnosticf(e.At, "bind the secret to a local before declassifying")
		}
	}
	slots, err := SecretByteSlots(strings.TrimPrefix(result, "secret."), types)
	if err != nil {
		return "", privacyDiagnosticf(e.At, "%v", err)
	}
	immediate := e.Name == "declassify" && analysis != nil && analysis.secretPrint == e
	if !immediate && (e.Name == "secret.seal" || len(slots) != 0) {
		if analysis == nil || analysis.secretBinding != e {
			return "", privacyDiagnosticf(e.At, "bind %s to an immutable local with let", e.Name)
		}
		if len(slots) != 0 {
			if _, err := ensureTypeInfo("[]u8", types); err != nil {
				return "", err
			}
			if err := effects.require(e.At, "alloc"); err != nil {
				return "", err
			}
		}
	}
	e.ResolvedType = result
	return result, nil
}
