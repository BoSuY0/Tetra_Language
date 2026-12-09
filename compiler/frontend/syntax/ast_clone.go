package frontend

import "slices"

//go:generate go run ./cmd/genastclone

// CloneParsedFile returns a copy that a loader or checker can mutate.
// The parser's syntax types form a closed tree with no cycles.
func CloneParsedFile(file *FileAST) *FileAST {
	return cloneSyntaxPtr(file, cloneFileAST)
}

func cloneSyntaxPtr[T any](value *T, clone func(T) T) *T {
	if value == nil {
		return nil
	}
	copied := clone(*value)
	return &copied
}

func cloneSyntaxSlice[T any](values []T, clone func(T) T) []T {
	if values == nil {
		return nil
	}
	copied := make([]T, len(values))
	for i, value := range values {
		copied[i] = clone(value)
	}
	return copied
}

func cloneSyntaxPointers[T any](values []*T, clone func(T) T) []*T {
	if values == nil {
		return nil
	}
	copied := make([]*T, len(values))
	for i, value := range values {
		copied[i] = cloneSyntaxPtr(value, clone)
	}
	return copied
}

func cloneSyntaxValues[T any](values []T) []T {
	return slices.Clone(values)
}

func syntaxValue[T any](value T) T {
	return value
}
