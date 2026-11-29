package main

const (
	exactFixtureV3PredecessorPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v3.json"
	exactFixtureV3PredecessorSHA256 = "28c70f2ab147497096265523926af754e" +
		"3c59a9a6ecfea7c7db90744a2960fac"
	exactFixtureV3SchemaPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v3.schema.json"
	exactFixtureV3SchemaSHA256 = "16a2783b8b8d8438a2c8a617349ef471" +
		"b0346e6d6b99f3d0c981bd7d7c7ef595"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path: exactFixtureV3PredecessorPath, SHA256: exactFixtureV3PredecessorSHA256,
	})
}
