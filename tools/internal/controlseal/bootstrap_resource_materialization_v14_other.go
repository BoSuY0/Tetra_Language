//go:build !linux || !amd64

package controlseal

func MaterializeBootstrapResourcesV14(
	BootstrapResourceMaterializationInputV14,
) (BootstrapResourceMaterializationResultV14, error) {
	return BootstrapResourceMaterializationResultV14{},
		failure("CSE3002", "C14 bootstrap resource materialization requires Linux amd64")
}

func closeBootstrapResourceFDV14(int) error { return nil }
