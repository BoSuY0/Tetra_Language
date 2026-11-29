package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"tetra_language/tools/internal/verify/slot"
)

// Cache only the parsed receipt. Sidecars and proof audit state are validated on every read.
var receiptBodies = struct {
	sync.Mutex
	entries map[string]receiptBody
	hook    func(string)
}{entries: make(map[string]receiptBody)}

type receiptFileIdentity struct {
	device, inode uint64
	size          int64
	mtime, ctime  syscall.Timespec
}

type receiptBody struct {
	identity receiptFileIdentity
	receipt  Receipt
}

func receiptIdentity(info os.FileInfo) (receiptFileIdentity, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() {
		return receiptFileIdentity{}, false
	}
	return receiptFileIdentity{device: uint64(stat.Dev), inode: stat.Ino, size: info.Size(),
		mtime: stat.Mtim, ctime: stat.Ctim}, true
}

func cloneReceiptBody(r Receipt) Receipt {
	r.Results = cloneReceiptSlice(r.Results)
	r.CapturePhases = cloneReceiptSlice(r.CapturePhases)
	r.RunPhases = cloneReceiptSlice(r.RunPhases)
	r.EnforcedRules = cloneReceiptSlice(r.EnforcedRules)
	r.Warnings = cloneReceiptSlice(r.Warnings)
	if r.Exceptions != nil {
		copyOfExceptions := make(map[string]slot.ExceptionState, len(r.Exceptions))
		for key, value := range r.Exceptions {
			copyOfExceptions[key] = value
		}
		r.Exceptions = copyOfExceptions
	}
	return r
}

func cloneReceiptSlice[T any](items []T) []T {
	if items == nil {
		return nil
	}
	result := make([]T, len(items))
	copy(result, items)
	return result
}

// The caller holds receiptBodies throughout validation, so a validated receipt
// is parsed at most once even when several history readers run concurrently.
func readReceiptBody(dir string) (Receipt, string, receiptFileIdentity, bool, error) {
	path, err := filepath.Abs(filepath.Join(dir, "receipt.json"))
	if err != nil {
		return Receipt{}, "", receiptFileIdentity{}, false, err
	}
	before, err := os.Stat(path)
	if err != nil {
		delete(receiptBodies.entries, path)
		return Receipt{}, path, receiptFileIdentity{}, false, err
	}
	id, identifiable := receiptIdentity(before)
	if cached, ok := receiptBodies.entries[path]; ok && identifiable && cached.identity == id {
		return cloneReceiptBody(cached.receipt), path, id, true, nil
	}
	delete(receiptBodies.entries, path)
	if receiptBodies.hook != nil {
		receiptBodies.hook(path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Receipt{}, path, id, false, err
	}
	var r Receipt
	if err := decodeJSON(raw, &r); err != nil {
		return r, path, id, false, fmt.Errorf("partial receipt: %w", err)
	}
	after, statErr := os.Stat(path)
	afterID, afterIdentifiable := receiptFileIdentityIfPresent(after, statErr)
	cacheable := identifiable && afterIdentifiable && id == afterID && r.Sealed &&
		r.Schema == "tetra.verify.receipt.v1" && r.Run != "" &&
		(r.Status == "passed" || r.Status == "failed" || r.Status == "incomplete" ||
			r.Status == "refused" || r.Status == "superseded" || r.Status == "stale")
	return r, path, id, cacheable, nil
}

func cacheReceiptBody(path string, id receiptFileIdentity, r Receipt) {
	info, err := os.Stat(path)
	after, ok := receiptFileIdentityIfPresent(info, err)
	if !ok || after != id {
		delete(receiptBodies.entries, path)
		return
	}
	r.QuickCandidates = nil
	receiptBodies.entries[path] = receiptBody{identity: id, receipt: cloneReceiptBody(r)}
}

func receiptFileIdentityIfPresent(info os.FileInfo, err error) (receiptFileIdentity, bool) {
	if err != nil {
		return receiptFileIdentity{}, false
	}
	return receiptIdentity(info)
}
