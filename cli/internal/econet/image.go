package econet

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"slices"
	"strings"

	"tetra_language/cli/internal/cmd/capsule"
	"tetra_language/compiler"
	native "tetra_language/compiler/driver/materialize"
	f "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/tsir"
)

// Image contains the exact signed bytes that are linked or stored in history.
type Image struct {
	Bundle         *tsir.Bundle
	Raw, Interface []byte
	Contract       Contract
	File           *f.FileAST
	Budgets        map[string]int32
}

// ServiceScope is policy recorded in the signed service contract. Standalone Todex
// programs have no policy envelope, so they cannot carry this metadata.
func ServiceScope(permission string) bool {
	if strings.HasPrefix(permission, "ffi.") {
		return false
	}
	canonical, err := compiler.ScopedPermission(permission)
	return err == nil && canonical == permission
}

func Compile(ctx context.Context, path string, opt native.SourceOptions,
	m capsule.Manifest, key ed25519.PrivateKey) (*Image, error) {
	p, _, err := native.Compile(ctx, path, opt)
	if err != nil {
		return nil, err
	}
	if p.Allow&tsir.ServiceLibrary == 0 && slices.ContainsFunc(m.Permissions, ServiceScope) {
		return nil, fmt.Errorf("EcoNet: scoped permissions require a closed service")
	}
	raw, err := tsir.Sign(p, key)
	if err != nil {
		return nil, err
	}
	b, err := tsir.Open(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var w *compiler.World
	if len(p.Units) > 0 {
		w, err = b.Program().BindUnits("todex")
	} else {
		w, err = compiler.LoadWorldOpt(path, opt.World)
	}
	if err != nil {
		return nil, err
	}
	file := w.ByModule[w.EntryModule]
	contract := Describe(m, file)
	if p.Allow&tsir.ServiceLibrary != 0 {
		if m.ID != "tetra://"+file.Module || strings.Contains(file.Module, ".") {
			return nil, fmt.Errorf("service ID must match its module: %s", file.Module)
		}
		if len(file.Imports) != len(m.Services) {
			return nil, fmt.Errorf("%s: services must match imports", m.ID)
		}
		for _, link := range m.Services {
			module := strings.TrimPrefix(link.ID, "tetra://")
			if !slices.ContainsFunc(file.Imports, func(d f.ImportDecl) bool { return d.Path == module }) {
				return nil, fmt.Errorf("%s: missing import %s", m.ID, module)
			}
		}
	}
	checked, err := compiler.CheckWorldOpt(w, compiler.CheckOptions{Context: ctx, RequireMain: true})
	if err != nil {
		return nil, err
	}
	api, err := compiler.GenerateInterfaceFromCheckedProgram(file, checked)
	if err != nil {
		return nil, err
	}
	// Use pristine bound declarations for the wire plan, never the annotated checker inputs.
	if len(p.Units) > 0 {
		w, err = b.Program().BindUnits("todex")
		if err != nil {
			return nil, err
		}
		file = w.ByModule[w.EntryModule]
	}
	im := &Image{Bundle: b, Raw: raw, Interface: api, Contract: contract, File: file,
		Budgets: map[string]int32{}}
	for _, fn := range file.Funcs {
		sig := checked.FuncSigs[file.Module+"."+fn.Name]
		if fn.Service != "" && sig.HasBudget {
			im.Budgets[fn.Name] = sig.Budget
		}
	}
	return im, nil
}
