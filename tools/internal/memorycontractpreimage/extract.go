package memorycontractpreimage

import (
	"bytes"
	"fmt"
)

const MaxSourceLines = MaxDocumentBytes

// VerifiedPreimage is a validated normative text leaf without its enclosing
// authority comment. SourceLines retain every preimage line in source order.
type VerifiedPreimage struct {
	Document      string
	Identity      string
	EntryID       string
	PayloadSHA256 string
	SourceLines   []string
}

// VerifyAndExtract validates both architecture documents and returns the
// validated preimage lines needed by a pure projection generator.
func VerifyAndExtract(
	memoryLanguage,
	executionKernel []byte,
) (Report, []VerifiedPreimage, error) {
	report, records, err := verifyDocumentsWithRecords(memoryLanguage, executionKernel)
	if err != nil {
		return Report{}, nil, err
	}
	preimages := make([]VerifiedPreimage, 0, len(records))
	for _, record := range records {
		lines, err := sourceLines(record.body)
		if err != nil {
			return Report{}, nil, fmt.Errorf("%s: %w", record.Identity, err)
		}
		preimages = append(preimages, VerifiedPreimage{
			Document:      record.Document,
			Identity:      record.Identity,
			EntryID:       record.EntryID,
			PayloadSHA256: record.PayloadSHA256,
			SourceLines:   lines,
		})
	}
	return report, preimages, nil
}

func sourceLines(body []byte) ([]string, error) {
	if len(body) == 0 || !bytes.HasSuffix(body, []byte{'\n'}) {
		return nil, fmt.Errorf("preimage must end with LF")
	}
	parts := bytes.Split(body, []byte{'\n'})
	if len(parts) < 2 || len(parts)-1 > MaxSourceLines {
		return nil, fmt.Errorf("preimage line count exceeds %d", MaxSourceLines)
	}
	lines := make([]string, len(parts)-1)
	for index, part := range parts[:len(parts)-1] {
		lines[index] = string(part)
	}
	return lines, nil
}
