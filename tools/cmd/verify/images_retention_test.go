//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type retainedFixture struct {
	root   string
	images []imageRecord
}

func newRetainedFixture(t *testing.T) retainedFixture {
	t.Helper()
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR for the Btrfs retention fixture")
	}
	root, err := os.MkdirTemp(base, "retention-")
	if err != nil {
		t.Fatal(err)
	}
	var created []string
	t.Cleanup(func() {
		if _, err := drainRetiredSlots(context.Background(), root); err != nil {
			t.Error(err)
		}
		for _, path := range created {
			if _, err := os.Lstat(path); err == nil {
				if err := slot.Cleanup(context.Background(), path,
					[]string{".cache", ".tetra_cache"}); err != nil {
					t.Error(err)
				}
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	baseImages := filepath.Join(root, ".cache/verify/images")
	if err := os.MkdirAll(baseImages, 0o700); err != nil {
		t.Fatal(err)
	}
	owners := []string{"alice", "alice", "alice", "bob", "bob", "bob", "charlie"}
	var images []imageRecord
	for i, owner := range owners {
		id := fmt.Sprintf("20261108T%06d-%016x", 120000+i, i+1)
		image := filepath.Join(baseImages, id)
		btrfsFixtureCommand(t, "subvolume", "create", image)
		created = append(created, image)
		for _, name := range []string{".cache", ".tetra_cache"} {
			btrfsFixtureCommand(t, "subvolume", "create", filepath.Join(image, name))
		}
		if err := os.MkdirAll(filepath.Join(image, "scripts/ci"), 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := `{"schema":"tetra.verify.slot-manifest.v1",` +
			`"scratch":[".cache",".tetra_cache"]}`
		if err := os.WriteFile(filepath.Join(image, "scripts/ci/verify-slot-manifest.json"),
			[]byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(image, "payload"),
			[]byte(strings.Repeat("fixture-data", 512)), 0o600); err != nil {
			t.Fatal(err)
		}
		btrfsFixtureCommand(t, "property", "set", "-ts", image, "ro", "true")
		dir, err := runDir(root, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		status, action := "passed", "pass"
		if i == len(owners)-1 {
			status, action = "failed", "fail"
		}
		started := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute)
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if err := log.Append(ledger.Event{Time: started, Kind: "end", Status: status}); err != nil {
			t.Fatal(err)
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		result := fmt.Sprintf(`{"Action":%q,"Package":"tetra_language/p","Test":"TestOne"}`+"\n",
			action)
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(result), 0o600); err != nil {
			t.Fatal(err)
		}
		receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: status,
			Owner: owner, Image: "image-" + id, RetainedImage: image, Started: started,
			CaptureLevel: slot.Quick, Results: []ledger.Result{{ID: "./p/TestOne", Status: status}}}
		if err := ledger.WriteReceipt(dir, receipt); err != nil {
			t.Fatal(err)
		}
		if err := addImageToInventory(root, receipt); err != nil {
			t.Fatal(err)
		}
		images = append(images, imageRecord{Run: id, Owner: owner, Image: receipt.Image,
			Path: image, Status: status, Started: started})
	}
	return retainedFixture{root: root, images: images}
}

func btrfsFixtureCommand(t *testing.T, args ...string) {
	t.Helper()
	if output, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
		t.Fatalf("btrfs %v: %v: %s", args, err, output)
	}
}

func pruneFixture(t *testing.T, root string, limits slot.RetentionLimits, cold string) error {
	t.Helper()
	f, err := os.OpenFile(imageInventory(root), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return pruneImageInventory(context.Background(), root, f, limits, cold)
}

func TestImageRetentionBoundsAndProtection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limits slot.RetentionLimits
		over   bool
	}{
		{"count", slot.RetentionLimits{Count: 5, Bytes: 1 << 30}, false},
		{"size", slot.RetentionLimits{Count: 100, Bytes: 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRetainedFixture(t)
			held, err := openImageLease(fixture.root, fixture.images[1].Run)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Close()
			if err := syscall.Flock(int(held.Fd()), syscall.LOCK_SH); err != nil {
				t.Fatal(err)
			}
			anchorDir := filepath.Join(fixture.root, ".cache/verify/anchors")
			if err := os.MkdirAll(anchorDir, 0o700); err != nil {
				t.Fatal(err)
			}
			anchorImage, anchorPath := fixture.images[4].Image, ""
			if tc.name == "size" {
				anchorImage, anchorPath = "different-digest", fixture.images[4].Path
			}
			anchor := fmt.Sprintf(`{"body":{"schema":"tetra.verify.full-anchor.v1",`+
				`"receipt":{"image":%q,"retained_image":%q}}}`, anchorImage, anchorPath)
			if err := os.WriteFile(filepath.Join(anchorDir, "1.json"), []byte(anchor), 0o600); err != nil {
				t.Fatal(err)
			}
			err = pruneFixture(t, fixture.root, tc.limits,
				filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
			if tc.over != (err != nil) || err != nil && !strings.Contains(err.Error(), "bounds exceeded") {
				t.Fatalf("retention error: %v", err)
			}
			// The size bound cannot hold, so the two older owners give up their
			// latest images; the lease, the anchor and the newest owner keep theirs.
			for i, image := range fixture.images {
				_, err := os.Lstat(image.Path)
				if i == 0 || i == 3 || tc.over && (i == 2 || i == 5) {
					if !errors.Is(err, os.ErrNotExist) {
						t.Errorf("old image %d was not removed: %v", i, err)
					}
				} else if err != nil {
					t.Errorf("protected image %d was removed: %v", i, err)
				}
			}
			if tc.over && !strings.Contains(err.Error(),
				"3 kept items (1 anchor, 1 lease, 1 recent owner)") {
				t.Errorf("warning does not name the protectors: %v", err)
			}
			journal, err := os.ReadFile(imageInventory(fixture.root))
			if err != nil {
				t.Fatal(err)
			}
			first := strings.Index(string(journal), `"retired":"`+fixture.images[0].Run+`"`)
			second := strings.Index(string(journal), `"retired":"`+fixture.images[3].Run+`"`)
			if first < 0 || second <= first {
				t.Fatalf("images were not retired oldest first: %d %d", first, second)
			}
			t.Logf("removed fixture images %s, %s first", fixture.images[0].Run,
				fixture.images[3].Run)
		})
	}
}

// Owner protection yields to the bounds, least recently active owner first.
// Without this, images of owners that stopped working stay forever.
func TestImageRetentionReleasesIdleOwnersToFitBounds(t *testing.T) {
	for _, tc := range []struct {
		count int
		kept  []int
	}{{3, []int{2, 5, 6}}, {2, []int{5, 6}}, {1, []int{6}}} {
		t.Run(fmt.Sprintf("count %d", tc.count), func(t *testing.T) {
			fixture := newRetainedFixture(t)
			err := pruneFixture(t, fixture.root,
				slot.RetentionLimits{Count: tc.count, Bytes: 1 << 30},
				filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
			if err != nil {
				t.Fatal(err)
			}
			kept := map[int]bool{}
			for _, i := range tc.kept {
				kept[i] = true
			}
			for i, image := range fixture.images {
				_, err := os.Lstat(image.Path)
				if kept[i] && err != nil {
					t.Errorf("image %d of a recent owner was removed: %v", i, err)
				}
				if !kept[i] && !errors.Is(err, os.ErrNotExist) {
					t.Errorf("image %d was not removed: %v", i, err)
				}
			}
		})
	}
}

func TestImageRetentionRunsWhenReceiptIsRecorded(t *testing.T) {
	oldLimits, oldLock := defaultImageLimits, imageRetentionColdLock
	defaultImageLimits = slot.RetentionLimits{Count: 6, Bytes: 1 << 30}
	imageRetentionColdLock = filepath.Join(t.TempDir(), ".cold.lock")
	t.Cleanup(func() {
		defaultImageLimits, imageRetentionColdLock = oldLimits, oldLock
	})
	fixture := newRetainedFixture(t)
	if _, err := os.Lstat(fixture.images[0].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ordinary receipt did not evict the oldest image: %v", err)
	}
	if _, err := os.Lstat(fixture.images[2].Path); err != nil {
		t.Fatalf("ordinary receipt removed the last green image: %v", err)
	}
}

func TestImageRetentionGroupsTransientOwners(t *testing.T) {
	fixture := newRetainedFixture(t)
	raw, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil {
		t.Fatal(err)
	}
	states, _, err := readImageJournal(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var journal bytes.Buffer
	encoder := json.NewEncoder(&journal)
	if err := encoder.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
		t.Fatal(err)
	}
	for i, state := range states {
		if i < 3 {
			state.record.Owner = state.record.Run
			dir, err := runDir(fixture.root, state.record.Run)
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := ledger.ReadReceipt(dir)
			if err != nil {
				t.Fatal(err)
			}
			receipt.Owner = receipt.Run
			if err := ledger.WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
		}
		if err := encoder.Encode(state.record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(fixture.root), journal.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old transient image was not removed: %v", err)
	}
	if _, err := os.Lstat(fixture.images[2].Path); err != nil {
		t.Fatalf("latest transient green image was removed: %v", err)
	}
}

func TestImageRetentionHonorsProcessLease(t *testing.T) {
	fixture := newRetainedFixture(t)
	owned, err := ownedImages(fixture.root, "alice")
	if err != nil || len(owned) != 3 {
		t.Fatalf("owned images = %v, %v", owned, err)
	}
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); err != nil {
		t.Fatalf("leased image was removed: %v", err)
	}
	if _, err := os.Lstat(fixture.images[3].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("next eligible image was not removed: %v", err)
	}
}

func TestImageRetentionProtectsLegacyReaders(t *testing.T) {
	fixture := newRetainedFixture(t)
	useProcFixture(t, fixture.root, "old")
	raw, err := os.ReadFile(imageInventory(fixture.root))
	if err != nil {
		t.Fatal(err)
	}
	states, _, err := readImageJournal(bytes.NewReader(raw))
	if err != nil || len(states) != len(fixture.images) {
		t.Fatalf("fixture inventory = %v, %v", states, err)
	}
	// Simulate an image created before the lease protocol, even if it has an ID.
	var journal bytes.Buffer
	encoder := json.NewEncoder(&journal)
	if err := encoder.Encode(states[0].record); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Encode(map[string]string{"lease_protocol": imageLeaseProtocol}); err != nil {
		t.Fatal(err)
	}
	for _, state := range states[1:] {
		if err := encoder.Encode(state.record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(imageInventory(fixture.root), journal.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	// The previous reader requires every line to contain these record fields.
	lines := bytes.Split(journal.Bytes(), []byte{'\n'})
	var oldReaderRecord imageRecord
	if err := json.Unmarshal(lines[1], &oldReaderRecord); err != nil || oldReaderRecord.Run != "" ||
		oldReaderRecord.Owner != "" || oldReaderRecord.Image != "" {
		t.Fatalf("legacy reader would not reject the protocol marker: %+v, %v", oldReaderRecord, err)
	}
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err == nil ||
		!strings.Contains(err.Error(), "pre-lease images remain protected") {
		t.Fatalf("legacy reader warning: %v", err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); err != nil {
		t.Fatalf("pre-protocol image was removed: %v", err)
	}
	if _, err := os.Lstat(fixture.images[1].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("next eligible image was not removed: %v", err)
	}
}

func TestImageLeaseSurvivesOwner(t *testing.T) {
	if os.Getenv("TETRA_IMAGE_LEASE_HELPER") == "1" {
		root := os.Getenv("TETRA_IMAGE_LEASE_ROOT")
		if _, err := ownedImages(root, "alice"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		child := exec.Command("/bin/sh", "-c",
			`printf 'descendant %s\n' "$$"; exec /bin/cat "$TETRA_IMAGE_LEASE_FIFO"`)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		_, _ = io.Copy(io.Discard, os.NewFile(3, "owner-pipe"))
		os.Exit(4)
	}
	fixture := newRetainedFixture(t)
	fifo := filepath.Join(fixture.root, ".cache/lease-block")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestImageLeaseSurvivesOwner$")
	cmd.Env = append(os.Environ(), "TETRA_IMAGE_LEASE_HELPER=1",
		"TETRA_IMAGE_LEASE_ROOT="+fixture.root,
		"TETRA_IMAGE_LEASE_FIFO="+fifo)
	cmd.ExtraFiles = []*os.File{read}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line := make(chan string, 1)
	go func() { value, _ := bufio.NewReader(out).ReadString('\n'); line <- value }()
	var pid int
	select {
	case value := <-line:
		text, ok := strings.CutPrefix(strings.TrimSpace(value), "descendant ")
		pid, err = strconv.Atoi(text)
		if !ok || err != nil || pid <= 1 {
			t.Fatalf("lease child did not start: %q", value)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lease child did not start")
	}
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pidfd)
	defer unix.PidfdSendSignal(pidfd, syscall.SIGKILL, nil, 0)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 6, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); err != nil {
		t.Fatalf("orphaned child's image was removed: %v", err)
	}
	if _, err := os.Lstat(fixture.images[3].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("next eligible image was not removed: %v", err)
	}
	t.Log("the child kept its image lease after the owner was killed")
}

func TestImageRetentionRecoversInterruptedRetirement(t *testing.T) {
	fixture := newRetainedFixture(t)
	f, err := os.OpenFile(imageInventory(fixture.root), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	event := struct {
		Retired string   `json:"retired"`
		Scratch []string `json:"scratch"`
	}{fixture.images[0].Run, []string{".cache", ".tetra_cache"}}
	if err := appendImageEvent(f, event); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 100, Bytes: 1 << 30},
		filepath.Join(fixture.root, ".cache/cold/.cold.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted image was not removed: %v", err)
	}
}

func TestImageRetentionDefersForColdRun(t *testing.T) {
	fixture := newRetainedFixture(t)
	coldDir := filepath.Join(fixture.root, ".cache/cold")
	if err := os.MkdirAll(coldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	coldPath := filepath.Join(coldDir, ".cold.lock")
	cold, err := os.OpenFile(coldPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer cold.Close()
	if err := syscall.Flock(int(cold.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	err = pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 1, Bytes: 1}, coldPath)
	if err == nil || !strings.Contains(err.Error(), "cold run") {
		t.Fatalf("cold lock did not defer retention: %v", err)
	}
	if _, err := os.Lstat(fixture.images[0].Path); err != nil {
		t.Fatalf("image changed during cold run: %v", err)
	}
}

func TestImageRetentionRejectsUnsafeScratchAndAnchor(t *testing.T) {
	for _, tc := range []string{"scratch_symlink", "invalid_anchor"} {
		t.Run(tc, func(t *testing.T) {
			fixture := newRetainedFixture(t)
			image := fixture.images[0].Path
			victim := filepath.Join(fixture.root, "outside-image")
			if err := os.Mkdir(victim, 0o700); err != nil {
				t.Fatal(err)
			}
			victimFile := filepath.Join(victim, "keep")
			if err := os.WriteFile(victimFile, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc == "scratch_symlink" {
				btrfsFixtureCommand(t, "property", "set", "-ts", image, "ro", "false")
				if err := os.Remove(filepath.Join(image, ".cache")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(victim, filepath.Join(image, ".cache")); err != nil {
					t.Fatal(err)
				}
				btrfsFixtureCommand(t, "property", "set", "-ts", image, "ro", "true")
				t.Cleanup(func() {
					btrfsFixtureCommand(t, "property", "set", "-ts", image, "ro", "false")
					if err := os.Remove(filepath.Join(image, ".cache")); err != nil {
						t.Error(err)
					}
					btrfsFixtureCommand(t, "subvolume", "create", filepath.Join(image, ".cache"))
				})
			} else {
				dir := filepath.Join(fixture.root, ".cache/verify/anchors")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "1.json"), []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := pruneFixture(t, fixture.root, slot.RetentionLimits{Count: 1, Bytes: 1},
				filepath.Join(fixture.root, ".cache/cold/.cold.lock"))
			if err == nil {
				t.Fatal("unsafe retention was accepted")
			}
			if _, err := os.Stat(victimFile); err != nil {
				t.Fatalf("external file changed: %v", err)
			}
			if _, err := os.Lstat(image); err != nil {
				t.Fatalf("unsafe image changed: %v", err)
			}
		})
	}
}
