package semantics

import (
	"maps"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/target"
)

func selectTargetDeclarations(world *module.World, opt CheckOptions) (*module.World, error) {
	var out *module.World
	for index, file := range world.Files {
		if len(file.TargetGuards) == 0 {
			continue
		}
		tgt, err := semanticTarget(opt)
		if err != nil {
			return nil, err
		}
		if out == nil {
			clone := *world
			clone.Files = slices.Clone(world.Files)
			clone.ByModule = maps.Clone(world.ByModule)
			out = &clone
		}
		// A closure expression and its synthetic function share one declaration.
		// Preserve that identity as target filtering makes the file private.
		active := cloneClosureASTValueV7(
			reflect.ValueOf(file), make(map[uintptr]reflect.Value),
		).Interface().(*frontend.FileAST)
		filterTargetFile(active, tgt, opt.CanonicalAggregateReleaseV1)
		out.Files[index] = active
		for name, original := range out.ByModule {
			if original == file {
				out.ByModule[name] = active
			}
		}
	}
	if out == nil {
		return world, nil
	}
	return out, nil
}

func filterTargetFile(file *frontend.FileAST, tgt target.Target, memoryV2 bool) {
	arch := tgt.Arch.String()
	if tgt.Arch == target.ArchX64 {
		arch = "x86_64"
	}
	freestanding := tgt.OS == target.OSWeb
	var disabled []frontend.TargetGuard
	for _, guard := range file.TargetGuards {
		if (guard.OS != "" && guard.OS != tgt.OS.String()) ||
			(guard.Arch != "" && guard.Arch != arch && guard.Arch != tgt.Arch.String()) ||
			(guard.ABI != "" && guard.ABI != tgt.ABI.String()) ||
			guard.Freestanding && !freestanding || guard.MemoryV2 && !memoryV2 {
			disabled = append(disabled, guard)
		}
	}
	file.TargetGuards = nil
	inactive := func(pos frontend.Position) bool {
		for _, g := range disabled {
			if pos.File == g.At.File && positionBefore(g.At, pos) && positionBefore(pos, g.End) {
				return true
			}
		}
		return false
	}
	file.Funcs = slices.DeleteFunc(file.Funcs, func(d *frontend.FuncDecl) bool {
		return inactive(d.Pos)
	})
	file.Globals = slices.DeleteFunc(file.Globals, func(d *frontend.GlobalDecl) bool {
		return inactive(d.At)
	})
	file.Structs = slices.DeleteFunc(file.Structs, func(d *frontend.StructDecl) bool {
		return inactive(d.At)
	})
	file.Enums = slices.DeleteFunc(file.Enums, func(d *frontend.EnumDecl) bool {
		return inactive(d.At)
	})
	file.TypeAliases = slices.DeleteFunc(file.TypeAliases, func(d *frontend.TypeAliasDecl) bool {
		return inactive(d.At)
	})
	file.Protocols = slices.DeleteFunc(file.Protocols, func(d *frontend.ProtocolDecl) bool {
		return inactive(d.At)
	})
	file.Extensions = slices.DeleteFunc(file.Extensions, func(d *frontend.ExtensionDecl) bool {
		return inactive(d.At)
	})
	file.Impls = slices.DeleteFunc(file.Impls, func(d *frontend.ImplDecl) bool {
		return inactive(d.At)
	})
	file.Capsules = slices.DeleteFunc(file.Capsules, func(d *frontend.CapsuleDecl) bool {
		return inactive(d.At)
	})
	file.States = slices.DeleteFunc(file.States, func(d *frontend.StateDecl) bool {
		return inactive(d.At)
	})
	file.Views = slices.DeleteFunc(file.Views, func(d *frontend.ViewDecl) bool {
		return inactive(d.At)
	})
	file.Actors = slices.DeleteFunc(file.Actors, func(d *frontend.ActorDecl) bool {
		return inactive(d.At)
	})
	file.Tests = slices.DeleteFunc(file.Tests, func(d *frontend.TestDecl) bool {
		return inactive(d.At)
	})
}

func positionBefore(a, b frontend.Position) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}
