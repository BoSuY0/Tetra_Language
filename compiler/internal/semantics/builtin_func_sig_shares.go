package semantics

import (
	"sync"

	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

// builtinFuncSigShares returns the shares that carry the contract digests and
// the canonical privacy summaries of the builtin functions from one check to the
// next. The builtins are the same in every check of a process and outnumber the
// functions of most programs, so without the shares each check spends most of
// this work on them.
//
// The shares only name the builtins to bound their size. Each answers for a
// signature deeply equal to one it keeps and computes every other request, so a
// program that changes or shadows a builtin still gets its own results.
var builtinFuncSigShares = sync.OnceValues(func() (
	*semanticsmodel.FunctionContractDigestShare,
	*semanticsmodel.FunctionPrivacySummaryShare,
) {
	sigs, err := builtinFuncSigs(baseTypes())
	if err != nil {
		return nil, nil
	}
	names := make([]string, 0, len(sigs))
	for name := range sigs {
		names = append(names, name)
	}
	return semanticsmodel.NewFunctionContractDigestShare(names),
		semanticsmodel.NewFunctionPrivacySummaryShare(names)
})
