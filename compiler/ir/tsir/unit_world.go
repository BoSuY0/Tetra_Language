package tsir

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"tetra_language/compiler/frontend/module"
	f "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/sema/semantics"
	"tetra_language/lib"
	"tetra_language/packages"
)

// SurfaceProgram produces a closed set of application units and content
// identities for the bundled library modules they use. No linkable object
// or foreign declaration from the application is admitted.
func SurfaceProgram(w *module.World, allow Effects) (Program, error) {
	if allow&ServiceLibrary != 0 {
		return Program{}, fmt.Errorf("TSIR: mixed service and Surface grants")
	}
	return structuredProgram(w, allow)
}

func ServiceProgram(w *module.World, allow Effects) (Program, error) {
	return structuredProgram(w, allow|ServiceLibrary)
}

func structuredProgram(w *module.World, allow Effects) (Program, error) {
	p := Program{Main: w.EntryModule + ".main", Allow: allow, LibraryDigest: libraryID(w)}
	for _, file := range w.Files {
		if strings.HasPrefix(file.Module, "lib.") {
			continue
		}
		u, err := CompileUnit(file)
		if err != nil {
			return Program{}, fmt.Errorf("TSIR: %s: %w", file.Module, err)
		}
		p.Units = append(p.Units, u)
	}
	slices.SortFunc(p.Units, func(a, b Unit) int { return strings.Compare(a.Name, b.Name) })
	render, err := p.checkUnits(true)
	if err != nil {
		return Program{}, err
	}
	p.Render = render
	return p, verifyRender(p.Render, p.TargetCaps)
}

// Bind the transitive library closure without putting platform module names
// in the portable graph. The same providers serve every target.
func libraryID(w *module.World) string {
	var names []string
	for name := range w.ByModule {
		if strings.HasPrefix(name, "lib.") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%s:%x\n", name, sha256.Sum256(w.ByModule[name].Src))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func provider(root, name string) (*f.FileAST, error) {
	var files fs.FS
	var err error
	switch {
	case strings.HasPrefix(name, "lib.engine."), strings.HasPrefix(name, "lib.platform."):
		files, err = fs.Sub(providers.Sources(), "tetra-surface/lib")
	case strings.HasPrefix(name, "lib.ui."), strings.HasPrefix(name, "lib.support."):
		files, err = fs.Sub(providers.Sources(), "tetra-ui/lib")
	case strings.HasPrefix(name, "lib.core."), strings.HasPrefix(name, "lib.sys."):
		files = lib.BundledSources()
	default:
		return nil, fmt.Errorf("TSIR: unknown library binding %q", name)
	}
	if err != nil {
		return nil, err
	}
	return module.LoadBundled(files, filepath.Join(root, "lib"), name)
}

func unitPath(root, name string) string {
	return filepath.Join(root, strings.ReplaceAll(name, ".", "/")+".tdxu")
}

func (p Program) UnitEntry(root string) string {
	return unitPath(root, strings.TrimSuffix(p.Main, ".main"))
}

// BindUnits makes a fresh world. The ordinary compiler owns the annotations
// it adds during target specialization. It never consults the original project.
func (p Program) BindUnits(root string) (*module.World, error) {
	entry, ok := strings.CutSuffix(p.Main, ".main")
	if !ok || !validName(entry) || strings.HasPrefix(entry, "lib.") ||
		len(p.Units) == 0 || len(p.Units) > maxUnits {
		return nil, fmt.Errorf("TSIR: invalid portable entry point")
	}
	units := map[string]Unit{}
	for i, u := range p.Units {
		if !validName(u.Name) || i > 0 && u.Name <= p.Units[i-1].Name ||
			strings.HasPrefix(u.Name, "lib.") {
			return nil, fmt.Errorf("TSIR: invalid or unordered module %q", u.Name)
		}
		units[u.Name] = u
	}
	w := &module.World{Root: root, EntryModule: entry, ByModule: map[string]*f.FileAST{},
		InterfaceModules: map[string]bool{}, InterfaceHashes: map[string]string{}}
	active := map[string]bool{}
	var visit func(string) error
	visit = func(name string) error {
		if active[name] {
			return fmt.Errorf("TSIR: cyclic import %q", name)
		}
		if w.ByModule[name] != nil {
			return nil
		}
		u, ok := units[name]
		bundled := strings.HasPrefix(name, "lib.")
		if bundled && p.Allow&ServiceLibrary != 0 {
			return fmt.Errorf("TSIR: services cannot import provider %q", name)
		}
		if !ok && !bundled {
			return fmt.Errorf("TSIR: missing module %q", name)
		}
		var file *f.FileAST
		var err error
		if bundled {
			file, err = provider(root, name)
		} else {
			delete(units, name)
			path := unitPath(root, name)
			file, err = u.bind(path)
			if err == nil {
				// Cache identity is the actual unit, never an empty virtual file.
				e := encoder{}
				e.unit(u)
				if e.err != nil {
					return e.err
				}
				file.UnitDigest = sha256.Sum256(e.buf)
			}
		}
		if err != nil {
			return err
		}
		w.ByModule[name] = file
		w.Files = append(w.Files, file)
		active[name] = true
		for _, imp := range file.Imports {
			if !bundled && strings.HasPrefix(imp.Path, "lib.") &&
				!strings.HasPrefix(imp.Path, "lib.ui.") &&
				!strings.HasPrefix(imp.Path, "lib.engine.") &&
				!strings.HasPrefix(imp.Path, "lib.core.math.") {
				return fmt.Errorf("TSIR: application may not import %q", imp.Path)
			}
			if bundled && !strings.HasPrefix(imp.Path, "lib.") {
				return fmt.Errorf("TSIR: unresolved provider import %q", imp.Path)
			}
			if err := visit(imp.Path); err != nil {
				return err
			}
		}
		delete(active, name)
		return nil
	}
	if err := visit(entry); err != nil {
		return nil, err
	}
	if p.Allow&ServiceLibrary != 0 {
		if len(units) != 0 {
			return nil, fmt.Errorf("TSIR: unreachable service module")
		}
		for _, file := range w.Files {
			service := ""
			for _, fn := range file.Funcs {
				if fn.Service == "" {
					continue
				}
				if service != "" && service != fn.Service {
					return nil, fmt.Errorf("TSIR: multiple services in %s", file.Module)
				}
				service = fn.Service
			}
			if service == "" {
				return nil, fmt.Errorf("TSIR: missing service declaration in %s", file.Module)
			}
		}
	} else if len(units) != 0 || w.ByModule["lib.engine.host"] == nil {
		return nil, fmt.Errorf("TSIR: expected exactly the reachable Surface module closure")
	}
	if libraryID(w) != p.LibraryDigest {
		return nil, fmt.Errorf("TSIR: provider content mismatch; rebuild with matching libraries")
	}
	w.EntryPath = w.ByModule[entry].Path
	return w, nil
}

func (p Program) checkUnits(seal bool) (renderir.Module, error) {
	var render renderir.Module
	grants := p.Allow &^ IO
	if grants != ServiceLibrary && grants != Surface|SurfaceLibrary ||
		len(p.Functions)+len(p.Memory) != 0 || p.TargetCaps != (renderir.TargetCaps{}) {
		return render, fmt.Errorf("TSIR: invalid Surface library grants or mixed program")
	}
	w, err := p.BindUnits("todex")
	if err != nil {
		return render, err
	}
	checked, err := semantics.CheckWorldOpt(w, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		return render, fmt.Errorf("TSIR: %w", err)
	}
	if checked.MainName != p.Main {
		return render, fmt.Errorf("TSIR: wrong checked entry point")
	}
	for _, fn := range checked.Funcs {
		if strings.HasPrefix(fn.Module, "lib.") {
			continue
		}
		for _, effect := range fn.Effects {
			switch effect {
			case "surface":
				if grants == ServiceLibrary {
					return render, fmt.Errorf("TSIR: service requests Surface")
				}
			case "alloc", "mem", "link", "budget":
			case "io":
				if p.Allow&IO == 0 {
					return render, fmt.Errorf("TSIR: io missing from allow")
				}
			default:
				return render, fmt.Errorf("TSIR: unsupported application effect %q", effect)
			}
		}
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		return render, fmt.Errorf("TSIR: memory plan: %w", err)
	}
	names := make([]string, len(p.Units))
	for i, u := range p.Units {
		names[i] = u.Name
	}
	plans, err := state.ModulePlanDigests(names)
	if err != nil {
		return render, fmt.Errorf("TSIR: memory identities: %w", err)
	}
	if checked.RenderIR != nil {
		render = *checked.RenderIR
		slices.SortFunc(render.Kernels, func(a, b renderir.Kernel) int {
			return strings.Compare(a.Name, b.Name)
		})
		slices.SortFunc(render.Passes, func(a, b renderir.PassSignature) int {
			return strings.Compare(a.Name, b.Name)
		})
	}
	// A single plan scheme covers the entire closure. Retain verification of
	// previously signed legacy bundles against the original pipeline digests.
	expected := 64
	if seal || strings.HasPrefix(p.Units[0].MemoryPlan, planPrefix) {
		p.Render = render
		plans, err = portablePlans(p)
		if err != nil {
			return render, err
		}
		expected += len(planPrefix)
	}
	for i, u := range p.Units {
		digest := strings.TrimPrefix(plans[u.Name], "memory-plan:sha256:")
		if seal {
			p.Units[i].MemoryPlan = digest
		}
		if len(digest) != expected || p.Units[i].MemoryPlan != digest {
			return render, fmt.Errorf("TSIR: memory plan differs for %q", u.Name)
		}
	}
	return render, nil
}

func verifyUnits(p Program) error {
	checked, err := p.checkUnits(false)
	if err != nil {
		return err
	}
	var got, want encoder
	got.render(p.Render)
	want.render(checked)
	if got.err != nil || want.err != nil || !bytes.Equal(got.buf, want.buf) {
		return fmt.Errorf("TSIR: RenderIR differs from the bound module graph")
	}
	return verifyRender(p.Render, p.TargetCaps)
}
