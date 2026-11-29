package lower

import "testing"

const heapEnumReturnChainLowerV12 = `enum Packet:
    case bytes([]u8)
    case empty
func leaf() -> Packet uses alloc, mem:
    return Packet.bytes(core.make_u8(64))
func relay_one() -> Packet uses alloc, mem:
    return leaf()
func relay_two() -> Packet uses alloc, mem:
    return relay_one()
func relay_three() -> Packet uses alloc, mem:
    return relay_two()
func measure(value: consume Packet) -> Int:
    match value:
    case Packet.bytes(data):
        return data.len
    case Packet.empty:
        return 0
func main() -> Int uses alloc, mem:
    let value: Packet = relay_three()
    return measure(value) - 64
`

func TestHeapEnumReturnChainTokensV12(t *testing.T) {
	for depth, name := range []string{"relay_one", "relay_two", "relay_three"} {
		t.Run(name, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, heapEnumReturnChainLowerV12, name)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			if len(proof.heapEnumReturnChainsV12) != 1 {
				t.Fatalf("return-chain proofs = %d, want 1", len(proof.heapEnumReturnChainsV12))
			}
			for _, chain := range proof.heapEnumReturnChainsV12 {
				if chain.chainCallDepth != depth+1 {
					t.Fatalf("call depth = %d, want %d", chain.chainCallDepth, depth+1)
				}
			}
		})
	}
}

func TestHeapEnumReturnChainRejectsPhysicalLaneMutationsV12(t *testing.T) {
	for _, mutation := range []string{
		"unchanged",
		"call_token_store",
		"return_token_load",
		"call_abi",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(
				t,
				heapEnumReturnChainLowerV12,
				"relay_two",
			)
			chain, binding := heapEnumReturnChainTestBindingV12(t, proof)
			callIndex := -1
			for index := range fn.Instrs {
				if fn.Instrs[index].ReleaseProducePlan.PlanID == chain.callPlanID {
					callIndex = index
					break
				}
			}
			if callIndex < 0 || callIndex+3 >= len(fn.Instrs) {
				t.Fatalf("return-chain call sequence = %#v", fn.Instrs)
			}
			switch mutation {
			case "unchanged":
			case "call_token_store":
				fn.Instrs[callIndex+1].Local = binding.leaves[0].tokenLocal + 1
			case "return_token_load":
				fn.Instrs[callIndex+2].Local = binding.leaves[0].tokenLocal + 1
			case "call_abi":
				fn.Instrs[callIndex].CallABIDigest += ":changed"
			default:
				t.Fatalf("unknown mutation %q", mutation)
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("return-chain validator = %v", err)
			}
		})
	}
}

func heapEnumReturnChainTestBindingV12(
	t *testing.T,
	proof *canonicalReleaseFunction,
) (heapEnumReturnChainProofV12, canonicalReleaseBinding) {
	t.Helper()
	if len(proof.heapEnumReturnChainsV12) != 1 {
		t.Fatalf("return-chain proofs = %#v", proof.heapEnumReturnChainsV12)
	}
	for id, chain := range proof.heapEnumReturnChainsV12 {
		binding, found := proof.bindings[id]
		if !found || len(binding.leaves) != 1 ||
			binding.leaves[0].storage != canonicalReleaseStorageAllocation ||
			binding.leaves[0].local != -1 {
			t.Fatalf("return-chain binding = %#v", binding)
		}
		return chain, binding
	}
	t.Fatal("return-chain proof is missing")
	return heapEnumReturnChainProofV12{}, canonicalReleaseBinding{}
}
