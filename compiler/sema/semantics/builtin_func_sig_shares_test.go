package semantics

import "testing"

// One check digests the contract and binds the privacy summary of every builtin,
// and the shares keep them for the next check. A share that stays empty would
// mean the builtins arrive under other names than the ones the share was built
// for, and a share that grows with every check would mean their signatures
// differ from check to check, so nothing is reused.
func TestBuiltinFuncSigSharesAreFedByACheck(t *testing.T) {
	builtins, err := builtinFuncSigs(baseTypes())
	if err != nil {
		t.Fatal(err)
	}
	digests, summaries := builtinFuncSigShares()
	if digests == nil || summaries == nil {
		t.Fatal("no shares for the builtin functions")
	}
	requireTetraCheckPass(t, "func main() -> Int:\n    return 0\n")
	keptDigests, keptSummaries := digests.Kept(), summaries.Kept()
	if keptDigests < len(builtins) || keptSummaries < len(builtins) {
		t.Fatalf("after one check the shares keep %d digests and %d summaries for %d builtins",
			keptDigests, keptSummaries, len(builtins))
	}
	requireTetraCheckPass(t, "func main() -> Int:\n    return 1\n")
	if again := digests.Kept(); again != keptDigests {
		t.Fatalf("a second check changed the digest share from %d to %d signatures",
			keptDigests, again)
	}
	if again := summaries.Kept(); again != keptSummaries {
		t.Fatalf("a second check changed the summary share from %d to %d signatures",
			keptSummaries, again)
	}
}
