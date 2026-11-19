package compiler

import "testing"

func beginTestCompilerOperation(t *testing.T, hook string) (compilerOperation, *error) {
	t.Helper()
	op, err := beginCompilerOperation(hook)
	if err != nil {
		t.Fatal(err)
	}
	if op.Lease != nil {
		t.Cleanup(func() {
			if err != nil {
				t.Error(err)
			}
		})
	}
	return op, &err
}
