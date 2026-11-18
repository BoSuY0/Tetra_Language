package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestReplayEnvironmentSelection(t *testing.T) {
	digest := func(values ...string) string {
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return entryledger.Digest(raw)
	}
	read := func(name, value string, present bool) entryledger.EnvironmentRead {
		return entryledger.EnvironmentRead{
			Name: name, Digest: entryledger.EnvironmentValueDigest(value, present),
		}
	}
	for _, test := range []struct {
		name    string
		values  []string
		digest  string
		reads   []entryledger.EnvironmentRead
		schema  string
		want    []string
		wantErr string
	}{
		{name: "empty", digest: digest()},
		{name: "full snapshot includes unread variable", values: []string{"PATH=bin", "HOME=home"},
			digest: digest("HOME=home", "PATH=bin"), reads: []entryledger.EnvironmentRead{
				read("PATH", "bin", true),
			}, want: []string{"HOME=home", "PATH=bin"}},
		{name: "unset", digest: digest(), reads: []entryledger.EnvironmentRead{
			read("TZ", "", false),
		}},
		{name: "set empty", values: []string{"TZ="}, digest: digest("TZ="),
			reads: []entryledger.EnvironmentRead{read("TZ", "", true)}, want: []string{"TZ="}},
		{name: "read digest changed", values: []string{"PATH=bin"}, digest: digest("PATH=bin"),
			reads:   []entryledger.EnvironmentRead{read("PATH", "other", true)},
			wantErr: "recorded environment value differs"},
		{name: "unrecorded aggregate", digest: digest("PATH=bin"),
			wantErr: "environment snapshot aggregate differs"},
		{name: "missing digest", wantErr: "original environment digest unavailable"},
		{name: "duplicate read", digest: digest(), reads: []entryledger.EnvironmentRead{
			read("TZ", "", false), read("TZ", "", false),
		}, wantErr: "duplicate recorded environment name"},
		{name: "duplicate value", values: []string{"TZ=a", "TZ=b"},
			digest: digest("TZ=a", "TZ=b"), wantErr: "duplicate environment snapshot name"},
		{name: "reserved read", digest: digest(), reads: []entryledger.EnvironmentRead{
			read("TETRA_TEST_ENTRY_LEDGER", "", false),
		}, wantErr: "invalid or reserved recorded environment name"},
		{name: "secret value rejected", values: []string{"ACCESS_TOKEN=secret"},
			digest: digest("ACCESS_TOKEN=secret"), wantErr: "invalid or disallowed"},
		{name: "unknown schema", digest: digest(), schema: "unknown", wantErr: "incomplete"},
	} {
		t.Run(test.name, func(t *testing.T) {
			schema := test.schema
			if schema == "" {
				schema = entryledger.EnvironmentSchema
			}
			entry := entryledger.Entry{EnvDigest: test.digest, Build: &entryledger.BuildInput{
				EnvironmentReads: test.reads,
			}}
			got, err := replayEnvironment(entry, entryledger.EnvironmentSnapshot{
				Schema: schema, Values: test.values,
			})
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) ||
					strings.Contains(err.Error(), "secret") {
					t.Fatalf("error = %v, want %q without a value", err, test.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("environment = %v, error = %v, want %v", got, err, test.want)
			}
		})
	}
}

func TestReplayEnvironmentPreservesFutureRead(t *testing.T) {
	const name = "TETRA_ORACLE_ENV_CONTROL"
	values := []string{name + "=enabled"}
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	entry := entryledger.Entry{EnvDigest: entryledger.Digest(raw), Build: &entryledger.BuildInput{}}
	got, err := replayEnvironment(entry, entryledger.EnvironmentSnapshot{
		Schema: entryledger.EnvironmentSchema, Values: values,
	})
	if err != nil || !reflect.DeepEqual(got, values) {
		t.Fatalf("unread future variable was lost: %v, %v", got, err)
	}
}
