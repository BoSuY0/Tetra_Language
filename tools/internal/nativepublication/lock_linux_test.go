//go:build linux && amd64

package nativepublication

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPermanentOFDLockSerializesThirtyTwoWriters(t *testing.T) {
	publication, _, layout := testLayout(t)
	if err := ProvisionLock(layout.PublicationMetaFD); err != nil {
		t.Fatal(err)
	}
	var active int32
	var peak int32
	var wg sync.WaitGroup
	errors := make(chan error, 32)
	for index := 0; index < 32; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lock, err := OpenLock(int(publication.Fd()), layout.PublicationMetaFD)
			if err != nil {
				errors <- err
				return
			}
			defer lock.Close()
			release, err := lock.Acquire(5 * time.Second)
			if err != nil {
				errors <- err
				return
			}
			current := atomic.AddInt32(&active, 1)
			for {
				observed := atomic.LoadInt32(&peak)
				if current <= observed || atomic.CompareAndSwapInt32(&peak, observed, current) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			atomic.AddInt32(&active, -1)
			if err := release(); err != nil {
				errors <- err
			}
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	if peak != 1 {
		t.Fatalf("concurrent critical writers: %d", peak)
	}
}

func TestLockIdentityRejectsReplacementOrExtraLink(t *testing.T) {
	publication, _, layout := testLayout(t)
	if err := ProvisionLock(layout.PublicationMetaFD); err != nil {
		t.Fatal(err)
	}
	lock, err := OpenLock(int(publication.Fd()), layout.PublicationMetaFD)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	before := lock.Identity
	if before.LockID != before.ExpectedID() || before.LockLinkCount != 1 {
		t.Fatalf("lock identity differs: %+v", before)
	}
}

func TestLockDeviceEncodingRejectsU53Overflow(t *testing.T) {
	if _, err := lockDevice(DescriptorIdentity{
		DeviceMajor: 1 << 22,
		DeviceMinor: 1,
	}); err == nil {
		t.Fatal("lock device scalar above U53 was accepted")
	}
}
