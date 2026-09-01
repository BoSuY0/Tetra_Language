package main

const (
	v110AuthorityPlanPath = "docs/plans/2026-08-25-tetra-v1-product-" +
		"orchestration-v110-surface-host-authority-successor.md"
	v110AuthorityPlanSHA  = "fd8df2ea98f499320caced146ea001db2eb647c548d15cdb7723f0ffc4588cb0"
	v111AuthorityPlanPath = "docs/plans/2026-08-26-tetra-v1-product-" +
		"orchestration-v111-surface-release-gate-command-authority-successor.md"
	v111AuthorityPlanSHA  = "8148f0db4718950ecd3f1c8013466f7a474a48b3425638ce5c0ce817271b553f"
	v112AuthorityPlanPath = "docs/plans/2026-08-26-tetra-v1-product-" +
		"orchestration-v112-native-prefix-readiness-authority-successor.md"
	v112AuthorityPlanSHA = "4b9a81f240d4c198f74d19c0a7da1ca08b05990a0e01535f1cb16e6a30326052"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path: v110AuthorityPlanPath, SHA256: v110AuthorityPlanSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path: v111AuthorityPlanPath, SHA256: v111AuthorityPlanSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path: v112AuthorityPlanPath, SHA256: v112AuthorityPlanSHA,
	})
}
