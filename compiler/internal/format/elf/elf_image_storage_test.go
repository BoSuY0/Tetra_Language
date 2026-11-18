package elf

import (
	"bytes"
	"testing"
)

// A megabyte image must be allocated at its final size, with the lifecycle
// metadata inside what was reserved for it. Had the writer grown its storage on
// the way, at least a quarter of the image would be left spare.
func TestRenderELF64LinuxX64StaticV3AllocatesTheImageOnce(t *testing.T) {
	const megabyte = 1 << 20
	lifecycle := func() *Image {
		return &Image{
			Code:        []byte{0xc3},
			RData:       make([]byte, LifecycleProfileBytesV1+LifecycleConfigurationBytesV1),
			Data:        bytes.Repeat([]byte{1}, 4*megabyte),
			LifecycleV1: true,
			Lifecycle: &LifecycleMetadataV1{
				ConfigurationRDataOffset: LifecycleProfileBytesV1,
			},
		}
	}
	actorTask := lifecycle()
	actorTask.ActorTaskNOBITSV2 = &ActorTaskNOBITSRequestV2{}
	for name, img := range map[string]*Image{
		"plain":      {Code: []byte{0xc3}, Data: bytes.Repeat([]byte{1}, 4*megabyte)},
		"lifecycle":  lifecycle(),
		"actor task": actorTask,
	} {
		raw, err := renderELF64LinuxX64StaticV3(img)
		if err != nil {
			t.Fatalf("%s: render: %v", name, err)
		}
		if len(raw) < 4*megabyte {
			t.Fatalf("%s: the image holds %d bytes", name, len(raw))
		}
		if spare := cap(raw) - len(raw); spare > megabyte/16 {
			t.Fatalf("%s: the image holds %d bytes and %d spare ones", name, len(raw), spare)
		}
	}
}
