//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// The live-only leg tests the checkout itself; every other job stays in the image.
func TestFullModuleCacheAdmitsOnlyTheLiveOnlyLegInTheLiveTree(t *testing.T) {
	live, image := "/work/tree", "/work/tree/.cache/v/1"
	module := filepath.Join(image, ".cache", "gomodcache")
	goRoot := filepath.Join(module, ".verify-toolchain")
	sealed := []string{"GOMODCACHE=" + module, "GOROOT=" + goRoot,
		"PATH=" + filepath.Join(goRoot, "bin") + string(os.PathListSeparator) + "/usr/bin"}
	cache := &fullModuleCache{image: image, module: module, live: live}
	job := func(name, dir string, env []string) verifyexec.Job {
		return verifyexec.Job{Name: name, Dir: dir, Env: env, Argv: []string{"true"},
			CompilerWeight: 1}
	}
	for name, tc := range map[string]struct {
		cache *fullModuleCache
		job   verifyexec.Job
		ok    bool
	}{
		"image job":              {cache, job("merge.go", image, sealed), true},
		"image subdirectory":     {cache, job("merge.go", filepath.Join(image, "tools"), sealed), true},
		"live-only in live tree": {cache, job(liveOnlyLeg, live, sealed), true},
		"other leg in live tree": {cache, job("merge.go", live, sealed), false},
		"live-only below live":   {cache, job(liveOnlyLeg, filepath.Join(live, "tools"), sealed), false},
		"live-only elsewhere":    {cache, job(liveOnlyLeg, "/work", sealed), false},
		"live-only, unsealed Go": {cache, job(liveOnlyLeg, live, []string{"GOMODCACHE=/other"}), false},
		"no live tree known": {&fullModuleCache{image: image, module: module},
			job(liveOnlyLeg, live, sealed), false},
	} {
		if err := tc.cache.validate(tc.job); (err == nil) != tc.ok {
			t.Errorf("%s: error=%v, want accepted=%t", name, err, tc.ok)
		}
	}
}
