//go:build !linux || !amd64

package controlseal

func ObserveControlSealReceiptSealReadbackV2(
	ControlSealReceiptSealReadbackInputV2,
) (ControlSealReceiptSealReadbackV2, error) {
	return ControlSealReceiptSealReadbackV2{}, failure(
		"CSE3004",
		"live receipt readback is available only on linux-x64",
	)
}
