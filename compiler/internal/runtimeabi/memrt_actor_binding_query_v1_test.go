package runtimeabi

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActorBindingQueryV1Contracts(t *testing.T) {
	path := filepath.Join("..", "..", "..", "docs", "architecture",
		"actor_task_program_dispatch_v2.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, preimage, digest string }{
		{"logical", memoryRuntimeActorBindingQueryContractPreimageV1,
			MemoryRuntimeActorBindingQueryContractDigestV1Hex},
		{"physical", memoryRuntimeActorBindingQueryPhysicalPreimageV1,
			MemoryRuntimeActorBindingQueryPhysicalDigestV1Hex},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(test.preimage))); got != test.digest {
				t.Fatalf("contract digest = %s, want %s", got, test.digest)
			}
			if !strings.Contains(string(doc), "```text\n"+test.preimage+"```") {
				t.Fatal("compiled contract differs from the versioned architecture block")
			}
		})
	}
	contract := MemoryRuntimeActorBindingQuerySymbolContractV1()
	if !contract.HasExactABI() || contract.ParamSlots != 7 || contract.ReturnSlots != 1 {
		t.Fatal("query physical shape changed")
	}
	for index, mutate := range []func(*MemoryRuntimeActorBindingQueryContractV1){
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.Target = "linux-x32" },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.Module += ".other" },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.Name += ".other" },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.ParamSlots-- },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.ReturnSlots++ },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.Digest[0] ^= 1 },
		func(c *MemoryRuntimeActorBindingQueryContractV1) { c.PhysicalDigest[0] ^= 1 },
	} {
		changed := contract
		mutate(&changed)
		if changed.HasExactABI() {
			t.Fatalf("mutation %d accepted", index)
		}
	}
}
