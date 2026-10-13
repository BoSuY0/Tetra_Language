package lower

import (
	"fmt"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/semantics"
)

// CheckedSendTypedOwnedMailboxNeedV2 excludes the automatic memory route and
// owner-free calls. A receive-only image still needs the authenticated birth
// helpers, even when its sender is not in the image's reachable functions.
func CheckedSendTypedOwnedMailboxNeedV2(checked *semantics.CheckedProgram) bool {
	if checked == nil {
		return false
	}
	for _, fn := range checked.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		for _, fact := range fn.SendTypedOwnedV2 {
			if fact.Kind == "send_typed owned payload" || fact.Kind == "recv_typed owned birth" {
				return true
			}
		}
	}
	return false
}

// Only the native builtin Actor object carries the authenticated private
// mailbox protocol. Auto selection must follow that proven implementation
// when checked explicit-V2 calls require it. Other lanes retain their mode.
func SelectSendTypedOwnedActorRuntimeV2(checked *semantics.CheckedProgram,
	target string, options buildapi.BuildOptions,
) (buildapi.BuildOptions, error) {
	if options.InterfaceOnly || options.Emit != buildapi.EmitExe ||
		!CheckedSendTypedOwnedMailboxNeedV2(checked) {
		return options, nil
	}
	if target != "linux-x64" || !options.MemoryRuntimeV2 || options.RuntimeObjectPath != "" ||
		options.Runtime != buildapi.RuntimeAuto && options.Runtime != buildapi.RuntimeBuiltin {
		return options, fmt.Errorf(
			"compiler: explicit-v2 owned typed mailboxes require the native builtin " +
				"linux-x64 Actor runtime and Memory provider",
		)
	}
	if options.SurfaceHostRequired {
		return options, fmt.Errorf(
			"compiler: explicit-v2 owned typed mailboxes have no checked " +
				"Surface host runtime factory",
		)
	}
	options.Runtime = buildapi.RuntimeBuiltin
	return options, nil
}
