package main

const (
	exactFixtureV2PredecessorPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v2.json"
	exactFixtureV2PredecessorSHA256 = "8dd3112521486f741570a34e12c7a4bc" +
		"7dc49122779525024b82b6150efd173c"
	exactFixtureV2SchemaPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v2.schema.json"
	exactFixtureV2SchemaSHA256 = "a3cfcd8200d186f78177b60f15282f30" +
		"f3dd849915436e6d18ed1d380e9798b6"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path: exactFixtureV2PredecessorPath, SHA256: exactFixtureV2PredecessorSHA256,
	})
}
