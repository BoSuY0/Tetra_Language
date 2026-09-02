//go:build !linux || !amd64

package controlseal

func ObserveControlChannelBindingV1(
	int,
	[32]byte,
	[32]byte,
	uint32,
	[32]byte,
	[32]byte,
) (ControlChannelBindingV1, error) {
	return ControlChannelBindingV1{}, failure(
		"CSE3002",
		"control-channel binding requires linux-x64",
	)
}
