//go:build !linux || !amd64

package controlseal

func RunControllerReceiptReadbackBarrierV1(
	ControllerReceiptReadbackBarrierInputV1,
) (ControllerReceiptReadbackBarrierResultV1, error) {
	return ControllerReceiptReadbackBarrierResultV1{}, failure(
		"CSE3004",
		"controller receipt barrier is available only on linux-x64",
	)
}
