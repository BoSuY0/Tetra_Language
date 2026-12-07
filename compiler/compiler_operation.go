package compiler

import (
	"context"
	"fmt"

	"tetra_language/internal/compilergate"
)

type compilerOperation struct {
	*compilergate.Lease
}

func beginCompilerOperation(hook string) (compilerOperation, error) {
	return beginCompilerOperationContext(context.Background(), hook)
}

func beginCompilerOperationContext(ctx context.Context, hook string) (compilerOperation, error) {
	lease, err := compilergate.Enter(ctx, hook)
	return compilerOperation{lease}, err
}

func ReplayBuildFileWithAdmission(input, output, target string, opt BuildOptions, hook string) (
	err error,
) {
	if hook != "compiler.build" && hook != "compiler.incremental" {
		return fmt.Errorf("%w: unsupported replay compiler entry", compilergate.ErrAdmission)
	}
	lease, err := compilergate.EnterReplay(hook)
	if err != nil {
		return err
	}
	op := compilerOperation{lease}
	defer op.Finish(&err)
	if hook == "compiler.incremental" {
		_, err = op.buildIncremental(NewIncrementalBuildSession(), input, output, target, opt)
	} else {
		_, err = op.buildFile(input, output, target, opt, nil)
	}
	return err
}
