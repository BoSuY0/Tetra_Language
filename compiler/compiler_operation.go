package compiler

import (
	"context"

	"tetra_language/internal/compilergate"
)

type compilerOperation struct {
	*compilergate.Lease
}

func beginCompilerOperation(hook string) (compilerOperation, error) {
	lease, err := compilergate.Enter(context.Background(), hook)
	return compilerOperation{lease}, err
}
