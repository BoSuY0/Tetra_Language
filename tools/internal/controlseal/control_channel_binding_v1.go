package controlseal

import "encoding/binary"

// ControlChannelBindingV1 is the exact controller-observed identity of one
// candidate or worker fd3 bootstrap channel.
type ControlChannelBindingV1 struct {
	AttemptBindingSHA256     [32]byte
	ExecutionGenerationID    [32]byte
	Role                     uint32
	ChildIdentitySHA256      [32]byte
	ControllerIdentitySHA256 [32]byte
	SocketCookie             uint64
	StDev                    uint64
	StIno                    uint64
	Passcred                 uint32
}

// DigestV1 returns the exact control-channel binding digest.
func (binding ControlChannelBindingV1) DigestV1() ([32]byte, error) {
	if binding.Role != TraceRoleCandidate && binding.Role != TraceRoleWorker {
		return [32]byte{}, failure("CSE3002", "control-channel role is invalid")
	}
	if binding.SocketCookie == 0 || binding.StDev == 0 || binding.StIno == 0 ||
		binding.Passcred != 1 {
		return [32]byte{}, failure("CSE3002", "control-channel kernel identity is invalid")
	}
	if err := requireControlSealDigestsV3(
		"CSE3002",
		binding.AttemptBindingSHA256,
		binding.ExecutionGenerationID,
		binding.ChildIdentitySHA256,
		binding.ControllerIdentitySHA256,
	); err != nil {
		return [32]byte{}, err
	}
	var role [4]byte
	var kernel [28]byte
	binary.LittleEndian.PutUint32(role[:], binding.Role)
	binary.LittleEndian.PutUint64(kernel[0:8], binding.SocketCookie)
	binary.LittleEndian.PutUint64(kernel[8:16], binding.StDev)
	binary.LittleEndian.PutUint64(kernel[16:24], binding.StIno)
	binary.LittleEndian.PutUint32(kernel[24:28], binding.Passcred)
	return controlSealDigestV3(
		"tetra.control-seal.control-channel-binding.v1\x00",
		binding.AttemptBindingSHA256[:],
		binding.ExecutionGenerationID[:],
		role[:],
		binding.ChildIdentitySHA256[:],
		binding.ControllerIdentitySHA256[:],
		kernel[:],
	), nil
}
