package main

import (
	"io"
	"tetra_language/cli/internal/cmd/lsp"
)

func runLSPStdio(in io.Reader, stdout, stderr io.Writer) int {
	return lsp.RunStdio(in, stdout, stderr, resolveLSPWorkspace)
}

const maxLSPContentLength = lsp.MaxContentLength

var readLSPMessage = lsp.ReadMessage
var writeLSPMessage = lsp.WriteMessage
var lspByteOffsetToUTF16Character = lsp.ByteOffsetToUTF16Character
var lspByteRangeToUTF16Range = lsp.ByteRangeToUTF16Range
var lspDocumentCodeLines = lsp.DocumentCodeLines
var lspDocumentSymbols = lsp.DocumentSymbols
var lspSymbolKind = lsp.SymbolKind
var lspTextLines = lsp.TextLines
var lspTextualDocumentCodeMasks = lsp.DocumentCodeMasks
var lspUTF16CharacterToByteOffset = lsp.UTF16CharacterToByteOffset
var lspUTF16DocumentEnd = lsp.UTF16DocumentEnd

type lspPosition = lsp.Position
type lspRange = lsp.Range
type lspTextChange = lsp.TextChange
