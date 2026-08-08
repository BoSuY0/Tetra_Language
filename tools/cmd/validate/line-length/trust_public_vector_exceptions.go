package main

const (
	trustPublicVectorPath = "docs/contracts/security/" +
		"node-tls-credential-public-vector.v1.json"
	trustPublicVectorSHA = "bc9891b73157da48ad8418fed727dd1fb" +
		"415aac31f74ad9b57b9f8adb9095982"
	trustPublicVectorContextPath = "docs/contracts/security/" +
		"node-tls-credential-public-vector-context.v1.json"
	trustPublicVectorContextSHA = "97104c07d92cec60317801b04abc48fb" +
		"3b1b358ba90befc1a3cfd0944eb973f6"
)

func init() {
	appendFileExceptionOnce(digestBoundFileException{
		Path:   trustPublicVectorPath,
		SHA256: trustPublicVectorSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   trustPublicVectorContextPath,
		SHA256: trustPublicVectorContextSHA,
	})
}
