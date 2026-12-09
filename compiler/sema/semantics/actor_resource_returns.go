package semantics

func isFreshSystemReceiveResourceReturn(resolved string) bool {
	switch resolved {
	case "core.actor_recv_system",
		"core.actor_recv_system_poll",
		"core.actor_recv_system_until",
		"lib.core.actors.recv_system",
		"lib.core.actors.poll_system",
		"lib.core.actors.recv_system_until":
		return true
	default:
		return false
	}
}

func bindResourceTreeFromPathOrUnknown(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if !typeContainsResourceHandle(typeName, types) {
		state.bindResource(dst, "", false)
		return
	}
	copyResourceTreeFromPath(dst, src, typeName, types, state)
}
