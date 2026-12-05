package buildnative

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/tobj"
	ctarget "tetra_language/compiler/target"
)

type selfHostObjectKey struct {
	target, file, options string
	source                [sha256.Size]byte
}

var selfHostObjects = tobj.NewObjectCache[selfHostObjectKey](32)

// BuildCachedSelfHostRuntimeObject reuses the final object for fixed compiler
// inputs. Resolve codegen from the selection so the key also fixes the backend.
func BuildCachedSelfHostRuntimeObject(
	selection CodegenSelection, src []byte, filename string,
) (*tobj.Object, error) {
	target, err := ctarget.Parse(selection.TargetTriple())
	if err != nil {
		return nil, err
	}
	backend, ok := ExecutableBackendForTarget(target)
	if !ok {
		return nil, fmt.Errorf("unsupported runtime target %s", target.Triple)
	}
	if err := selection.ValidateForTarget(target); err != nil {
		return nil, err
	}
	opts := selection.Options()
	build := func() (*tobj.Object, error) {
		return buildruntime.BuildEmbeddedSelfHostRuntimeObject(
			target.Triple, src, filename, backend.Codegen(opts),
		)
	}
	// Heap telemetry can contain program-specific settings or paths.
	if opts.EmitRuntimeHeapTelemetry || opts.RuntimeHeapTelemetryDir != "" ||
		opts.RuntimeHeapTelemetryProgram != "" || opts.RuntimeHeapTelemetryMain != "" {
		return build()
	}
	wire, err := json.Marshal(opts)
	if err != nil {
		return nil, err
	}
	return selfHostObjects.Build(
		selfHostObjectKey{target.Triple, filename, string(wire), sha256.Sum256(src)}, build,
	)
}
