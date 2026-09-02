package surfaceplan

import (
	"testing"
)

func TestSurfaceTextMemoryPairRevalidatesExactActiveOwnerForEveryCallV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	root, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.ShutdownV1(); err != nil {
			t.Fatal(err)
		}
	}()
	row := root.SnapshotV1().Owners[3]
	pointer, token, usable, err := root.AllocateSurfaceTextV1(
		3, 4, row.Generation, 1, registry.Digests[3], 4224, 64,
	)
	if err != nil || pointer == 0 || token == 0 || usable < 4224 {
		t.Fatalf("allocate = %x %x %d %v", pointer, token, usable, err)
	}
	if err := root.WithSurfaceTextBytesV1(
		3, 4, row.Generation, 1, registry.Digests[3], pointer, token, 4224,
		func(block []byte) error {
			block[128] = 0x54
			return nil
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := root.WithSurfaceTextBytesV1(
		3, 4, row.Generation, 1, registry.Digests[3], pointer, token, 4224,
		func(block []byte) error {
			for index := range block {
				block[index] = 0
			}
			return nil
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := root.DropSurfaceTextV1(
		3, 4, row.Generation, 1, registry.Digests[3], pointer, token, 4224,
	); err != nil {
		t.Fatal(err)
	}
	live, err := root.SurfaceTextLiveLogicalBytesV1(
		3, 4, row.Generation, 1, registry.Digests[3],
	)
	if err != nil || live != 0 {
		t.Fatalf("terminal live bytes = %d, %v", live, err)
	}
}

func TestSurfaceTextMemoryPairRejectsRenderRuntimeCallerAndStaleSubstitutionsV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	root, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.ShutdownV1() }()
	row := root.SnapshotV1().Owners[5]
	for name, call := range map[string]func() error{
		"wrong owner": func() error {
			_, _, _, err := root.AllocateSurfaceTextV1(5, 7, row.Generation, 1, registry.Digests[5], 64, 64)
			return err
		},
		"wrong generation": func() error {
			_, _, _, err := root.AllocateSurfaceTextV1(
				5, 6, row.Generation+1, 1, registry.Digests[5], 64, 64,
			)
			return err
		},
		"wrong root": func() error {
			_, _, _, err := root.AllocateSurfaceTextV1(5, 6, row.Generation, 2, registry.Digests[5], 64, 64)
			return err
		},
		"wrong privacy": func() error {
			_, _, _, err := root.AllocateSurfaceTextV1(5, 6, row.Generation, 1, registry.Digests[6], 64, 64)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil {
				t.Fatal("substituted TEXT identity accepted")
			}
		})
	}
}
