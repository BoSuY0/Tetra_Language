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
	exactFixtureV4PredecessorPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v4.json"
	exactFixtureV4PredecessorSHA256 = "8fa42542c620678fa00c4298077329e8ba" +
		"3d0f368d5109c1fafd8eb9fa4b57b2"
	exactFixtureV4SchemaPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v4.schema.json"
	exactFixtureV4SchemaSHA256 = "5cf01c0ee8a47a490fce0b8d84c8b90b" +
		"87757b080f6cb4cb8e109eb2cfbf0828"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path: exactFixtureV3PredecessorPath, SHA256: exactFixtureV3PredecessorSHA256,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path: exactFixtureV4PredecessorPath, SHA256: exactFixtureV4PredecessorSHA256,
	})
}
