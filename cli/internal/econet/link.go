package econet

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tetra_language/compiler"
	"tetra_language/compiler/driver/buildapi"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/lib"
)

type Plan struct {
	Images         map[string]*Image
	Root, Topology string
	Ports          map[string]int
	Callers        map[string][]string
}

var nodeID = regexp.MustCompile(`^[a-z][a-z0-9]{0,50}$`)

func NewPlan(images map[string]*Image, topology string) (*Plan, error) {
	if topology != "local" && topology != "cluster" {
		return nil, fmt.Errorf("expected --topology=local or --topology=cluster")
	}
	p := &Plan{Images: images, Topology: topology,
		Ports: map[string]int{}, Callers: map[string][]string{}}
	for _, name := range slices.Sorted(maps.Keys(images)) {
		im := images[name]
		if !nodeID.MatchString(name) || name == "control" || im.File.Module != name ||
			im.Bundle.Program().Allow&tsir.ServiceLibrary == 0 {
			return nil, fmt.Errorf("invalid service %q", name)
		}
		if _, err := methods(im.File); err != nil {
			return nil, err
		}
		for _, imp := range im.File.Imports {
			if images[imp.Path] == nil {
				return nil, fmt.Errorf("unlinked service %s", imp.Path)
			}
			p.Callers[imp.Path] = append(p.Callers[imp.Path], name)
		}
	}
	for name := range images {
		if len(p.Callers[name]) == 0 {
			if p.Root != "" {
				return nil, fmt.Errorf("workspace must have one ingress service")
			}
			p.Root = name
		}
	}
	if p.Root == "" || len(images) != len(images[p.Root].Bundle.Program().Units) {
		return nil, fmt.Errorf("workspace is not one closed service graph")
	}
	return p, nil
}

func (p *Plan) Nodes() []string {
	if p.Topology == "local" {
		return []string{p.Root}
	}
	return slices.Sorted(maps.Keys(p.Images))
}

type hostWorld struct {
	entry, stdlib string
	services      map[string]*tsir.Bundle
	cluster       bool
}

// Only host glue and proxy signatures are parsed. Replace linker placeholders
// with fresh verified definitions; never reparse a service from the working tree.
func (hw hostWorld) BindUnits(root string) (*module.World, error) {
	w, err := compiler.LoadWorldOpt(hw.entry, compiler.WorldOptions{
		Root: root, DependencyRoots: []compiler.ModuleRoot{{Root: hw.stdlib, StdlibFallback: true}},
	})
	if err != nil {
		return nil, err
	}
	for i, stub := range w.Files {
		b := hw.services[stub.Module]
		if b == nil {
			continue
		}
		signed, err := b.Program().BindUnits(root)
		if err != nil {
			return nil, err
		}
		file := signed.ByModule[stub.Module]
		file.Path = stub.Path
		// The source version has already passed its effect check. Only generated
		// remote calls require the transport effects in this specialization.
		if hw.cluster && len(file.Imports) > 0 {
			for _, fn := range file.Funcs {
				for _, effect := range []string{"io", "link"} {
					if !slices.Contains(fn.Uses, effect) {
						fn.Uses = append(fn.Uses, effect)
					}
				}
			}
		}
		w.Files[i], w.ByModule[stub.Module] = file, file
	}
	return w, nil
}

func (p *Plan) Build(name, output string) error {
	dir, err := os.MkdirTemp(filepath.Dir(output), ".link-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	stdlib, err := lib.CoreRoot()
	if err != nil {
		return err
	}
	write := func(mod, src string) error {
		return os.WriteFile(filepath.Join(dir, mod+".t4"), []byte(src), 0600)
	}
	host, err := server(p.Images[name], p.Ports[name], p.Callers[name], p.Topology == "local")
	if err != nil {
		return err
	}
	if err := write("mesh_host", host); err != nil {
		return err
	}
	hw := hostWorld{entry: filepath.Join(dir, "mesh_host.t4"), stdlib: stdlib,
		services: map[string]*tsir.Bundle{}, cluster: p.Topology == "cluster"}
	for id, img := range p.Images {
		if hw.cluster && name != id {
			if !slices.Contains(p.Callers[id], name) {
				continue
			}
			stub, err := proxy(img, p.Ports[id])
			if err != nil {
				return err
			}
			if err := write(id, stub); err != nil {
				return err
			}
			continue
		}
		hw.services[id] = img.Bundle
		var stub strings.Builder
		fmt.Fprintf(&stub, "module %s\n", id)
		for _, imp := range img.File.Imports {
			fmt.Fprintf(&stub, "import %s\n", imp.Path)
		}
		if err := write(id, stub.String()); err != nil {
			return err
		}
	}
	opt := compiler.BuildOptions{BoundUnits: hw, ProjectRoot: dir, Jobs: 1}
	if hw.cluster {
		opt.Linker, opt.Libraries = "cc", []string{"ssl", "crypto"}
	} else {
		opt.MemoryRuntimePolicy = buildapi.MemoryRuntimeV2
	}
	_, err = compiler.BuildFileWithStatsOpt(hw.entry, output, "linux-x64", opt)
	return err
}
