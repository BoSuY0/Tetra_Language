//go:build !linux || !amd64

package controlseal

func MaterializeBootstrapResourcesV15(
	BootstrapResourceMaterializationInputV15,
) (BootstrapResourceMaterializationResultV15, error) {
	return BootstrapResourceMaterializationResultV15{},
		failure("CSE3002", "C15 bootstrap resource materialization requires Linux amd64")
}
