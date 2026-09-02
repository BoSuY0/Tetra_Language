package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const surfaceTextEditorModuleV1 = "lib.core.widgets.text_editor"

var surfaceTextOpaqueTypeNamesV1 = [...]string{
	"text.editor",
	"text.layout_job",
	"text.input_event",
	"surface.user_gesture",
}

func installSurfaceTextOpaqueTypesV1(
	world *module.World,
	types map[string]*TypeInfo,
) {
	if !worldHasVerifiedSurfaceTextModuleV1(world) {
		return
	}
	for _, name := range surfaceTextOpaqueTypeNamesV1 {
		types[name] = &TypeInfo{
			Name:                name,
			Kind:                TypeOpaque,
			Public:              true,
			SlotCount:           1,
			RuntimeOwned:        true,
			UserConstructible:   false,
			UserAssignable:      false,
			ActorSendable:       false,
			Opaque:              true,
			CompilerOwned:       true,
			Affine:              true,
			VisibleOnlyInModule: surfaceTextEditorModuleV1,
		}
	}
}

func worldHasVerifiedSurfaceTextModuleV1(world *module.World) bool {
	if world == nil {
		return false
	}
	for _, file := range world.Files {
		if frontend.IsVerifiedSurfaceTextIntrinsicModuleV1(file) {
			return true
		}
	}
	return false
}

func isSurfaceTextOpaqueTypeNameV1(name string) bool {
	for _, candidate := range surfaceTextOpaqueTypeNamesV1 {
		if name == candidate {
			return true
		}
	}
	return false
}
