package roadmapschemastore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

const (
	currentManifestTestPath    = "docs/contracts/release/v1-roadmap-current-schema-store.v1.json"
	historicalManifestTestPath = "docs/contracts/release/archive/" +
		"v1-roadmap-historical-schema-store.v5.json"
)

func manifestAt(t *testing.T, root, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func currentAuthorityFor(raw []byte) CurrentV2Authority {
	digest := sha256.Sum256(raw)
	return CurrentV2Authority{
		ManifestSHA256: hex.EncodeToString(digest[:]),
		StoreID:        "f96246c658109a00a08ccd3b613d11e90b5454b88000565f8c37bc1c2121d56b",
	}
}

func historicalAuthorityFor(raw []byte) HistoricalV1Authority {
	digest := sha256.Sum256(raw)
	return HistoricalV1Authority{
		ManifestSHA256:        hex.EncodeToString(digest[:]),
		StoreID:               "4a82ab250300192196681efeef374a9a7f93759dcf47514af691904922fd5e2b",
		ControllerSourceSetID: "d3cce29219032dcfefe1812d8079121ee98270440c4ee29ab69116b90dba8bf6",
		EntrypointSHA256:      "ae3b4df53a7ab3a4ff6ce1cff34316a4816f1772099b05ebac95d562838dd646",
	}
}

type constructorResult struct {
	current    *CurrentV2
	historical *HistoricalV1
	err        error
}

func replaceCallerDescriptor(
	t *testing.T,
	caller *os.File,
	foreign *os.File,
) int {
	t.Helper()
	callerFD := int(caller.Fd())
	if err := caller.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Dup2(int(foreign.Fd()), callerFD); err != nil {
		t.Fatalf("reuse caller descriptor: %v", err)
	}
	return callerFD
}

func descriptorCount(t *testing.T) int {
	t.Helper()
	rows, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func TestConstructorsRetainRootBeforeCallerCloseAndFDReuse(t *testing.T) {
	rootPath, historicalRaw := releasefixture.RoadmapStore(t)
	currentRaw := manifestAt(t, rootPath, currentManifestTestPath)
	var binding struct {
		StoreID               string `json:"store_id"`
		ControllerSourceSetID string `json:"controller_source_set_id"`
		EntrypointSHA256      string `json:"entrypoint_authority_sha256"`
	}
	if err := json.Unmarshal(historicalRaw, &binding); err != nil {
		t.Fatal(err)
	}
	authority := historicalAuthorityFor(historicalRaw)
	authority.StoreID = binding.StoreID
	authority.ControllerSourceSetID = binding.ControllerSourceSetID
	authority.EntrypointSHA256 = binding.EntrypointSHA256

	for _, test := range []struct {
		name string

		run func(*os.File, func(*os.File)) constructorResult
	}{
		{
			name: "CurrentV2",
			run: func(root *os.File, afterRetain func(*os.File)) constructorResult {
				store, err := newCurrentV2(
					root, currentRaw, currentAuthorityFor(currentRaw), afterRetain,
				)
				return constructorResult{current: store, err: err}
			},
		},
		{
			name: "HistoricalV1",

			run: func(root *os.File, afterRetain func(*os.File)) constructorResult {
				store, err := newHistoricalV1(
					root, historicalRaw, authority,
					afterRetain,
				)
				return constructorResult{historical: store, err: err}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller, err := os.Open(rootPath)
			if err != nil {
				t.Fatal(err)
			}
			foreign, err := os.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer foreign.Close()

			var original syscall.Stat_t
			if err := syscall.Fstat(int(caller.Fd()), &original); err != nil {
				t.Fatal(err)
			}
			retained := make(chan struct{})
			resume := make(chan struct{})
			retainedIdentity := make(chan bool, 1)
			afterRetain := func(retainedRoot *os.File) {
				close(retained)
				<-resume
				var current syscall.Stat_t
				err := syscall.Fstat(int(retainedRoot.Fd()), &current)
				retainedIdentity <- err == nil && current.Dev == original.Dev &&
					current.Ino == original.Ino
			}

			result := make(chan constructorResult, 1)
			go func() { result <- test.run(caller, afterRetain) }()
			<-retained
			reusedFD := replaceCallerDescriptor(t, caller, foreign)
			close(resume)
			constructed := <-result
			if err := syscall.Close(reusedFD); err != nil {
				t.Fatal(err)
			}
			if !<-retainedIdentity {
				t.Fatal("constructor did not retain the original root descriptor")
			}
			if constructed.err != nil {
				t.Fatalf("constructor followed reused caller descriptor: %v", constructed.err)
			}
			if constructed.current != nil {
				if err := constructed.current.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if constructed.historical != nil {
				if err := constructed.historical.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestConstructorsCloseRetainedRootOnAuthorityFailureAfterFDReuse(t *testing.T) {
	rootPath := releasefixture.Root(t, "roadmap")
	currentRaw := manifestAt(t, rootPath, currentManifestTestPath)
	historicalRaw := manifestAt(t, rootPath, historicalManifestTestPath)

	for _, test := range []struct {
		name string
		run  func(*os.File, func(*os.File)) error
	}{
		{
			name: "CurrentV2",
			run: func(root *os.File, afterRetain func(*os.File)) error {
				authority := currentAuthorityFor(currentRaw)
				authority.StoreID = "0" + authority.StoreID[1:]
				_, err := newCurrentV2(root, currentRaw, authority, afterRetain)
				return err
			},
		},
		{
			name: "HistoricalV1",
			run: func(root *os.File, afterRetain func(*os.File)) error {
				authority := historicalAuthorityFor(historicalRaw)
				authority.StoreID = "0" + authority.StoreID[1:]
				_, err := newHistoricalV1(root, historicalRaw, authority, afterRetain)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller, err := os.Open(rootPath)
			if err != nil {
				t.Fatal(err)
			}
			foreign, err := os.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer foreign.Close()
			before := descriptorCount(t)

			retained := make(chan struct{})
			resume := make(chan struct{})
			afterRetain := func(_ *os.File) {
				close(retained)
				<-resume
			}

			result := make(chan error, 1)
			go func() { result <- test.run(caller, afterRetain) }()
			<-retained
			reusedFD := replaceCallerDescriptor(t, caller, foreign)
			close(resume)
			if err := <-result; err == nil {
				t.Fatal("invalid external authority accepted")
			}
			if after := descriptorCount(t); after != before {
				t.Fatalf("descriptor count after rejection = %d, want %d", after, before)
			}
			if err := syscall.Close(reusedFD); err != nil {
				t.Fatal(err)
			}
		})
	}
}
