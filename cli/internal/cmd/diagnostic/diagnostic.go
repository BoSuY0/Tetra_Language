package diagnostic

import (
	"fmt"
	"io"
	"tetra_language/compiler"
	"tetra_language/internal/outputformat"
)

func Write(w io.Writer, mode string, err error) {
	if outputformat.Structured(mode) {
		Object(w, mode, compiler.DiagnosticFromError(err))
		return
	}
	fmt.Fprintln(w, err)
}

func WithHint(w io.Writer, mode string, message string, hint string) {
	if outputformat.Structured(mode) {
		Object(w, mode, compiler.Diagnostic{
			Code:     compiler.DiagnosticCodeParse,
			Message:  message,
			Severity: "error",
			Hint:     hint,
		})
		return
	}
	fmt.Fprintln(w, message)
}

func TargetRuntime(w io.Writer, mode string, message string) {
	if outputformat.Structured(mode) {
		Object(w, mode, compiler.Diagnostic{
			Code:     compiler.DiagnosticCodeTargetRuntime,
			Message:  message,
			Severity: "error",
		})
		return
	}
	fmt.Fprintln(w, message)
}

func Validation(w io.Writer, mode string, message string) {
	Write(w, mode, fmt.Errorf("%s", message))
}

func ValidateMode(w io.Writer, mode string) bool {
	if mode == "text" || outputformat.Structured(mode) {
		return true
	}
	fmt.Fprintln(w, "unsupported --diagnostics format")
	return false
}

func Object(w io.Writer, mode string, diag compiler.Diagnostic) {
	if err := outputformat.WriteStructured(w, mode, diag); err != nil {
		fmt.Fprintln(w, err)
	}
}
