package main

import "testing"

func TestRuntimeObjectManifestV1ValidatorArgumentsAreClosed(t *testing.T) {
	config, err := parseArgumentsV1([]string{
		"--inventory", "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		"--binary", "/tmp/standalone",
		"--target", "linux-x64",
		"--profile", "standalone",
		"--evidence", "docs/contracts/runtime/rtm-link-standalone-v1.json",
	})
	if err != nil {
		t.Fatalf("parse exact arguments: %v", err)
	}
	if config.Profile != "standalone" || config.BinaryPath != "/tmp/standalone" {
		t.Fatalf("parsed config = %#v", config)
	}
	for _, arguments := range [][]string{
		{
			"--inventory", "wrong.json", "--binary", "/tmp/standalone",
			"--target", "linux-x64", "--profile", "standalone",
			"--evidence", "docs/contracts/runtime/rtm-link-standalone-v1.json",
		},
		{
			"--inventory", "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
			"--binary", "/tmp/standalone", "--target", "linux-x64",
			"--profile", "combined", "--evidence", "docs/contracts/runtime/rtm-link-combined-v1.json",
		},
		{
			"--inventory", "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
			"--binary", "/tmp/standalone", "--target", "linux-x64",
			"--profile", "standalone", "--evidence", "docs/contracts/runtime/rtm-link-standalone-v1.json",
			"surplus",
		},
	} {
		if _, err := parseArgumentsV1(arguments); err == nil {
			t.Fatalf("accepted noncanonical arguments %#v", arguments)
		}
	}
}
