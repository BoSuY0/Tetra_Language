//go:build !linux || !amd64

package controlseal

func MaterializeBootstrapResourcesV11(
	BootstrapResourceMaterializationInputV11,
) (BootstrapResourceMaterializationResultV11, error) {
	return BootstrapResourceMaterializationResultV11{},
		failure("CSE3002", "C11 bootstrap resource materialization requires Linux amd64")
}

func closeBootstrapResourceFDV11(int) error { return nil }
