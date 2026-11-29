// Package compose constructs a sealed image from a green image and owned files.
package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

// VerifyImage checks the Btrfs read-only property and the receipt's identity.
// A quick receipt is checked with the core quick-identity algorithm, not a
// whole-image hash. Writable input exceptions are checked before and after.
// Callers must hold Pin for the entire operation on a managed slot.
func VerifyImage(ctx context.Context, path string, r ledger.Receipt, m slot.Manifest) error {
	if path == "" || r.Image == "" {
		return fmt.Errorf("image identity is unavailable")
	}
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("sealed image unavailable at %s", path)
	}
	cmd := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", path, "ro")
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "ro=true" {
		return fmt.Errorf("image is not a read-only Btrfs subvolume: %s", path)
	}
	if len(r.Exceptions) != len(m.WritableInputExceptions) {
		return fmt.Errorf("writable exception inventory does not match the receipt")
	}
	for _, name := range m.WritableInputExceptions {
		if _, ok := r.Exceptions[name]; !ok {
			return fmt.Errorf("missing writable exception %s", name)
		}
	}
	if err := slot.CheckExceptions(path, r.Exceptions); err != nil {
		return err
	}
	if r.GitTree == "" {
		// CaptureLive only reads the tree. The subvolume is already read-only,
		// so the mutable-tree lock required for a live checkout is unnecessary.
		var image slot.Image
		var err error
		if r.QuickCandidates != nil {
			image, err = slot.IdentifySealedQuick(ctx, path, m, *r.QuickCandidates)
		} else {
			image, err = slot.CaptureLive(ctx, path, m)
		}
		if err != nil {
			return err
		}
		if image.Digest != r.Image {
			return fmt.Errorf("quick image identity mismatch: got %s, want %s", image.Digest, r.Image)
		}
		return slot.CheckExceptions(path, r.Exceptions)
	}
	base, err := slot.Hash(ctx, path, m.Scratch)
	if err != nil {
		return err
	}
	states := r.Exceptions
	if states == nil {
		states = map[string]slot.ExceptionState{}
	}
	data, err := json.Marshal(struct {
		Base       string                         `json:"base"`
		Exceptions map[string]slot.ExceptionState `json:"exceptions"`
	}{base, states})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	actual := "sha256:" + hex.EncodeToString(sum[:])
	if actual != r.Image {
		return fmt.Errorf("image identity mismatch: got %s, want %s", actual, r.Image)
	}
	return slot.CheckExceptions(path, r.Exceptions)
}
