package runtimeobjecttrust

// InventoryGeneratorCommandV1 identifies the command that emits the inventory.
const InventoryGeneratorCommandV1 = "go run -buildvcs=false " +
	"./compiler/cmd/generate-runtime-object-trust-manifest-internal " +
	"--target linux-x64 --out-go compiler/runtime/runtimeobjecttrust/generated_linux_x64.go " +
	"--inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json"

const InventoryValidatorCommandV1 = "go run -buildvcs=false " +
	"./compiler/cmd/validate-runtime-object-trust-manifest-internal"
