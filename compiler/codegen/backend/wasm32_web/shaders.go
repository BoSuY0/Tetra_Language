package wasm32_web

import (
	"bytes"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/codegen/backend/wasmcore"
	"tetra_language/compiler/codegen/wgsl"
	"tetra_language/compiler/ir/renderir"
)

const shaderSection = "tetra.wgsl.v1"

// ShaderTargetCaps describes the build-time WebGPU profile. The browser checks
// the device at runtime; an app can present its linear framebuffer if it has no GPU.
func ShaderTargetCaps() renderir.TargetCaps {
	return renderir.TargetCaps{HasGPU: true, HasCompute: true, PixelFormat: renderir.RGBA8Unorm}
}

// LinkObjectWithShaders keeps shaders in the same verified artifact as the executable.
// A shader-only edit changes the Wasm digest and requires no extra fetch or sidecar.
func LinkObjectWithShaders(obj *Object, shaders *renderir.Module) ([]byte, error) {
	app, err := LinkObject(obj)
	if err != nil || shaders == nil || len(shaders.Kernels) == 0 {
		return app, err
	}
	compiled, err := wgsl.Compile(*shaders)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(compiled)
	if err != nil {
		return nil, err
	}
	if len(raw) > 16<<20 {
		return nil, fmt.Errorf("wasm32-web: compiled WGSL bundle exceeds 16 MiB")
	}
	module := bytes.NewBuffer(app)
	wasmcore.WriteSection(module, 0, func(sec *bytes.Buffer) {
		wasmcore.WriteName(sec, shaderSection)
		sec.Write(raw)
	})
	return module.Bytes(), nil
}
