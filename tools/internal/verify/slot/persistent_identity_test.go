package slot

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
)

// A marker on disk must match after a restart, which renumbers Btrfs devices.
func TestIdentityDoesNotDependOnTheMountedDevice(t *testing.T) {
	path, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := IsBtrfs(path); err != nil || !ok {
		t.Skip("the checkout is not on Btrfs")
	}
	identity, err := Identity(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("%08x%08x:", uint32(fs.Fsid.X__val[0]), uint32(fs.Fsid.X__val[1]))
	if !strings.HasPrefix(identity, id) || identity == id {
		t.Fatalf("identity %q does not name filesystem %q and a root", identity, id)
	}
}
