package main

const (
	exactFixturePredecessorPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v1.json"
	exactFixturePredecessorSHA256 = "52dd77804d657b7331c6da3cb6734ae6" +
		"d6d40b70f8f0dc4bbaf1f261e73b8eee"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path: exactFixturePredecessorPath, SHA256: exactFixturePredecessorSHA256,
	})
}
