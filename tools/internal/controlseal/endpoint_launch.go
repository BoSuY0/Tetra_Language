package controlseal

import "os"

const endpointExecHelperArgumentV1 = "__tetra_controlseal_execfd_v1"

// ProtectedEndpointV1 is one descriptor-launched protected process and the
// controller-owned endpoint of its distinct fd3 control channel.
type ProtectedEndpointV1 struct {
	Process   *os.Process
	PIDFD     int
	ControlFD int
}
