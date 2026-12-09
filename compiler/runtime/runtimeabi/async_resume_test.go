package runtimeabi

import (
	"reflect"
	"strings"
	"testing"
)

func TestAsyncSuspendResumeReacquiresExactOwnerBindingBeforeUserCode(t *testing.T) {
	runtime, _, owner, binding := newAllocatorV2InternalDomainForTest(t)
	logicalDigest := "sha256:" + strings.Repeat("1", 64)
	physicalDigest := "sha256:" + strings.Repeat("2", 64)
	frame, err := SuspendAsyncFrameV1(AsyncSuspendRequestV1{
		Owner:                 owner,
		State:                 7,
		Locals:                []byte{1, 2, 3, 4},
		LogicalCallABIDigest:  logicalDigest,
		PhysicalCallABIDigest: physicalDigest,
	})
	if err != nil {
		t.Fatalf("SuspendAsyncFrameV1: %v", err)
	}
	frameType := reflect.TypeOf(frame)
	for index := 0; index < frameType.NumField(); index++ {
		name := strings.ToLower(frameType.Field(index).Name)
		if strings.Contains(name, "binding") || strings.Contains(name, "authority") ||
			strings.Contains(name, "domainhandle") {
			t.Fatalf("async frame serializes forgeable binding field %q", name)
		}
	}
	called := false
	err = ResumeAsyncFrameV1(runtime, AsyncResumeRequestV1{
		ExpectedOwner:         owner,
		LogicalCallABIDigest:  logicalDigest,
		PhysicalCallABIDigest: physicalDigest,
	}, frame, func(got MemoryDomainBindingV1) error {
		called = true
		if got != binding {
			t.Fatalf("resume binding = %#v, want %#v", got, binding)
		}
		return nil
	})
	if err != nil || !called {
		t.Fatalf("ResumeAsyncFrameV1 = called:%v err:%v", called, err)
	}
}

func TestAsyncResumeRejectsSubstitutionsBeforeUserCode(t *testing.T) {
	runtime, _, owner, _ := newAllocatorV2InternalDomainForTest(t)
	logicalDigest := "sha256:" + strings.Repeat("3", 64)
	physicalDigest := "sha256:" + strings.Repeat("4", 64)
	newFrame := func(frameOwner MemoryDomainOwnerIdentityV1) AsyncFrameV1 {
		frame, err := SuspendAsyncFrameV1(AsyncSuspendRequestV1{
			Owner:                 frameOwner,
			State:                 1,
			LogicalCallABIDigest:  logicalDigest,
			PhysicalCallABIDigest: physicalDigest,
		})
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	tests := []struct {
		name    string
		request AsyncResumeRequestV1
		frame   AsyncFrameV1
	}{
		{
			name: "stale generation",
			request: AsyncResumeRequestV1{
				ExpectedOwner: MemoryDomainOwnerIdentityV1{
					Kind: owner.Kind, Handle: owner.Handle, Generation: owner.Generation + 1,
				},
				LogicalCallABIDigest:  logicalDigest,
				PhysicalCallABIDigest: physicalDigest,
			},
			frame: newFrame(MemoryDomainOwnerIdentityV1{
				Kind: owner.Kind, Handle: owner.Handle, Generation: owner.Generation + 1,
			}),
		},
		{
			name: "process root substitution",
			request: AsyncResumeRequestV1{
				ExpectedOwner:         owner,
				LogicalCallABIDigest:  logicalDigest,
				PhysicalCallABIDigest: physicalDigest,
			},
			frame: newFrame(MemoryDomainOwnerIdentityV1{
				Kind: MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
			}),
		},
	}
	provider := newFrame(owner)
	provider.MemoryProviderDigest[0] ^= 0xff
	provider.Seal = sealAsyncFrameV1(provider)
	logical := newFrame(owner)
	logical.LogicalCallABIDigest = "sha256:" + strings.Repeat("5", 64)
	logical.Seal = sealAsyncFrameV1(logical)
	physical := newFrame(owner)
	physical.PhysicalCallABIDigest = "sha256:" + strings.Repeat("6", 64)
	physical.Seal = sealAsyncFrameV1(physical)
	seal := newFrame(owner)
	seal.Locals = append(seal.Locals, 0xff)
	request := AsyncResumeRequestV1{
		ExpectedOwner:         owner,
		LogicalCallABIDigest:  logicalDigest,
		PhysicalCallABIDigest: physicalDigest,
	}
	tests = append(tests,
		struct {
			name    string
			request AsyncResumeRequestV1
			frame   AsyncFrameV1
		}{name: "provider digest", request: request, frame: provider},
		struct {
			name    string
			request AsyncResumeRequestV1
			frame   AsyncFrameV1
		}{name: "logical CallABI digest", request: request, frame: logical},
		struct {
			name    string
			request AsyncResumeRequestV1
			frame   AsyncFrameV1
		}{name: "physical CallABI digest", request: request, frame: physical},
		struct {
			name    string
			request AsyncResumeRequestV1
			frame   AsyncFrameV1
		}{name: "frame seal", request: request, frame: seal},
	)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			err := ResumeAsyncFrameV1(runtime, tc.request, tc.frame, func(MemoryDomainBindingV1) error {
				called = true
				return nil
			})
			if err == nil || called {
				t.Fatalf("resume = called:%v err:%v", called, err)
			}
		})
	}
}

func TestAsyncSuspendRejectsNonExecutionMemoryOwners(t *testing.T) {
	for _, kind := range []MemoryDomainOwnerKindV2{
		MemoryDomainOwnerRequestV2,
		MemoryDomainOwnerIslandV2,
		MemoryDomainOwnerRuntimeV2,
	} {
		_, err := SuspendAsyncFrameV1(AsyncSuspendRequestV1{
			Owner: MemoryDomainOwnerIdentityV1{
				Kind: kind, Handle: 1, Generation: 1,
			},
			State:                 1,
			LogicalCallABIDigest:  "sha256:" + strings.Repeat("7", 64),
			PhysicalCallABIDigest: "sha256:" + strings.Repeat("8", 64),
		})
		if err == nil {
			t.Fatalf("owner kind %d became an async execution owner", kind)
		}
	}
}
