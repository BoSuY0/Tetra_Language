package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"tetra_language/compiler"
	"tetra_language/internal/strictjson"
)

// ---- lsp_protocol.go ----

type lspRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *lspID          `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type lspID struct {
	value any
}

func (id *lspID) UnmarshalJSON(raw []byte) error {
	var s string
	if err := strictjson.Decode(raw, &s, strictjson.DefaultLimits()); err == nil {
		id.value = s
		return nil
	}
	var n json.Number
	if err := strictjson.Decode(raw, &n, strictjson.DefaultLimits()); err == nil {
		i, err := n.Int64()
		if err != nil {
			return fmt.Errorf("invalid JSON-RPC id: %w", err)
		}
		id.value = i
		return nil
	}
	return fmt.Errorf("invalid JSON-RPC id")
}

func (id lspID) JSONValue() any {
	return id.value
}

type lspTextDocumentIdentifier struct {
	URI string `json:"uri"`
}

type lspDidOpenParams struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Text    string `json:"text"`
		Version *int   `json:"version"`
	} `json:"textDocument"`
}

type lspDidChangeParams struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Version *int   `json:"version"`
	} `json:"textDocument"`
	ContentChanges []TextChange `json:"contentChanges"`
}

type lspTextDocumentParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
}

type lspDidCloseParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
}

type lspHoverParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Position     struct {
		Line      int `json:"line"`
		Character int `json:"character"`
	} `json:"position"`
}

type lspDefinitionParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Position     struct {
		Line      int `json:"line"`
		Character int `json:"character"`
	} `json:"position"`
}

type lspReferencesParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Position     struct {
		Line      int `json:"line"`
		Character int `json:"character"`
	} `json:"position"`
	Context struct {
		IncludeDeclaration bool `json:"includeDeclaration"`
	} `json:"context"`
}

type lspRenameParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Position     struct {
		Line      int `json:"line"`
		Character int `json:"character"`
	} `json:"position"`
	NewName string `json:"newName"`
}

type lspCodeActionParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Context      struct {
		Diagnostics []lspCodeActionDiagnostic `json:"diagnostics"`
	} `json:"context"`
}

type lspCodeActionDiagnostic struct {
	Code    json.RawMessage `json:"code,omitempty"`
	Message string          `json:"message"`
	Range   Range           `json:"range"`
}

type lspOpenDocument struct {
	Text     string
	Analysis compiler.LSPAnalysis
	Version  *int
}

type lspReference struct {
	Line   int
	Column int
}

var lspMissingEffectDiagnosticRE = regexp.MustCompile(
	`^function '([^']+)' uses effect '([^']+)' but does not declare it$`,
)

// ---- lsp_wire.go ----

const MaxContentLength = 16 * 1024 * 1024

func ReadMessage(reader *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("invalid LSP header %q", line)
		}
		if strings.EqualFold(strings.TrimSpace(key), "Content-Length") {
			parsed, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, fmt.Errorf("invalid Content-Length")
			}
			if parsed > MaxContentLength {
				return nil, fmt.Errorf(
					"Content-Length too large: %d exceeds max %d",
					parsed,
					MaxContentLength,
				)
			}
			length = parsed
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}
	return body, nil
}

func writeLSPResponse(w io.Writer, id any, result any) error {
	return WriteMessage(
		w,
		map[string]any{"jsonrpc": "2.0", "id": id, "result": result},
	)
}

func writeLSPNotification(w io.Writer, method string, params any) error {
	return WriteMessage(
		w,
		map[string]any{"jsonrpc": "2.0", "method": method, "params": params},
	)
}

func WriteMessage(w io.Writer, msg any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(msg); err != nil {
		return err
	}
	raw := bytes.TrimRight(b.Bytes(), "\n")
	_, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(raw), raw)
	return err
}
