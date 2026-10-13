package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIslandBackingV1FrozenContracts(t *testing.T) {
	doc, err := os.ReadFile(
		filepath.Join("..", "..", "..", "docs", "architecture", "island_runtime_v1.md"),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, preimage, digest string }{
		{
			"open",
			memoryRuntimeIslandBackingOpenContractPreimageV1,
			MemoryRuntimeIslandBackingOpenContractDigestV1Hex,
		},
		{
			"close",
			memoryRuntimeIslandBackingCloseContractPreimageV1,
			MemoryRuntimeIslandBackingCloseContractDigestV1Hex,
		},
		{
			"open-physical",
			memoryRuntimeIslandBackingOpenPhysicalPreimageV1,
			MemoryRuntimeIslandBackingOpenPhysicalDigestV1Hex,
		},
		{
			"close-physical",
			memoryRuntimeIslandBackingClosePhysicalPreimageV1,
			MemoryRuntimeIslandBackingClosePhysicalDigestV1Hex,
		},
		{
			"provider",
			memoryRuntimeIslandBackingProviderPreimageV1,
			MemoryRuntimeIslandBackingProviderDigestV1Hex,
		},
		{
			"consumer",
			memoryRuntimeIslandBackingConsumerPreimageV1,
			MemoryRuntimeIslandBackingConsumerDigestV1Hex,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			sum := sha256.Sum256([]byte(test.preimage))
			if hex.EncodeToString(sum[:]) != test.digest {
				t.Fatalf("compiled contract digest = %x, want %s", sum, test.digest)
			}
			if !strings.Contains(string(doc), "```text\n"+test.preimage+"```") {
				t.Fatal("compiled preimage differs from the frozen architecture block")
			}
		})
	}
	if got := MemoryRuntimeIslandBackingProviderDigestV1(); hex.EncodeToString(
		got[:],
	) != MemoryRuntimeIslandBackingProviderDigestV1Hex {
		t.Fatalf("provider digest = %x", got)
	}
	if got := MemoryRuntimeIslandBackingConsumerDigestV1(); hex.EncodeToString(
		got[:],
	) != MemoryRuntimeIslandBackingConsumerDigestV1Hex {
		t.Fatalf("consumer digest = %x", got)
	}
}

func TestIslandBackingV1ExactSymbolABI(t *testing.T) {
	contracts := MemoryRuntimeIslandBackingSymbolContractsV1()
	if len(contracts) != 2 || contracts[0].ParamSlots != 9 || contracts[1].ParamSlots != 8 ||
		contracts[0].Name != MemoryRuntimeIslandBackingOpenV1Symbol ||
		contracts[1].Name != MemoryRuntimeIslandBackingCloseV1Symbol {
		t.Fatalf("wrong ordered two-symbol ABI: %+v", contracts)
	}
	for _, contract := range contracts {
		if !contract.HasExactABI() || contract.ReturnSlots != 1 {
			t.Fatalf("canonical contract rejected: %+v", contract)
		}
		for _, mutate := range []func(*MemoryRuntimeIslandBackingSymbolContractV1){
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.Target = "linux-x32" },
			func(
				c *MemoryRuntimeIslandBackingSymbolContractV1,
			) {
				c.Module = MemoryRuntimeMaintenanceModuleV1
			},
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.Name += ".other" },
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.ParamSlots-- },
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.ReturnSlots++ },
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.Digest[0] ^= 1 },
			func(c *MemoryRuntimeIslandBackingSymbolContractV1) { c.PhysicalDigest[0] ^= 1 },
		} {
			changed := contract
			mutate(&changed)
			if changed.HasExactABI() {
				t.Fatalf("altered contract accepted: %+v", changed)
			}
		}
	}
	contracts[0].Name = "changed"
	if !MemoryRuntimeIslandBackingSymbolContractsV1()[0].HasExactABI() {
		t.Fatal("caller mutation changed canonical contracts")
	}
}
