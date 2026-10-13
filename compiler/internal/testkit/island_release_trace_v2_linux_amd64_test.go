//go:build linux && amd64

package testkit

import "testing"

func TestIslandNativeFatalTraceV2ExactContract(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*islandTraceBirthV2, *islandTraceFatalV2, *int, *[]byte, *[]byte)
		valid  bool
	}{
		{name: "live normal backing", valid: true},
		{name: "live debug backing", valid: true, mutate: func(
			birth *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			birth.debug = true
		}},
		{name: "already released backing", valid: true, mutate: func(
			birth *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			birth.releases = 1
		}},
		{name: "wrong exit", mutate: func(
			_ *islandTraceBirthV2, _ *islandTraceFatalV2, exit *int, _, _ *[]byte,
		) {
			*exit = 71
		}},
		{name: "stdout", mutate: func(
			_ *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, out, _ *[]byte,
		) {
			*out = []byte("unexpected")
		}},
		{name: "wrong diagnostic", mutate: func(
			_ *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, errOut *[]byte,
		) {
			*errOut = []byte("island_make_invalid\n")
		}},
		{name: "missing newline", mutate: func(
			_ *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, errOut *[]byte,
		) {
			*errOut = []byte("island_resource_exhausted")
		}},
		{name: "missing fatal write", mutate: func(
			_ *islandTraceBirthV2, fatal *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			fatal.writes = 0
		}},
		{name: "duplicate fatal write", mutate: func(
			_ *islandTraceBirthV2, fatal *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			fatal.writes = 2
		}},
		{name: "incomplete write", mutate: func(
			_ *islandTraceBirthV2, fatal *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			fatal.writeComplete = false
		}},
		{name: "missing exit_group", mutate: func(
			_ *islandTraceBirthV2, fatal *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			fatal.exitGroup = false
		}},
		{name: "birth after fatal check", mutate: func(
			_ *islandTraceBirthV2, fatal *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			fatal.birthsAfter = 1
		}},
		{name: "duplicate release", mutate: func(
			birth *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			birth.releases = 2
		}},
		{name: "duplicate drain", mutate: func(
			birth *islandTraceBirthV2, _ *islandTraceFatalV2, _ *int, _, _ *[]byte,
		) {
			birth.drains = 2
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			birth := islandTraceBirthV2{}
			fatal := islandTraceFatalV2{writes: 1, writeComplete: true, exitGroup: true}
			exit, out, errOut := 70, []byte(nil), []byte(islandTraceFatalMessageV2)
			if test.mutate != nil {
				test.mutate(&birth, &fatal, &exit, &out, &errOut)
			}
			err := validateIslandNativeTraceV2([]*islandTraceBirthV2{&birth}, exit, out, errOut,
				70, islandTraceFatalMessageV2, &fatal)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%t, validation=%v", test.valid, err)
			}
		})
	}
}

func TestIslandNativeNonFatalTraceV2StillRequiresEveryRelease(t *testing.T) {
	for _, test := range []struct {
		name  string
		birth islandTraceBirthV2
		valid bool
	}{
		{name: "normal released", birth: islandTraceBirthV2{releases: 1}, valid: true},
		{name: "debug released and drained", valid: true,
			birth: islandTraceBirthV2{debug: true, releases: 1, drains: 1}},
		{name: "missing release"},
		{name: "duplicate release", birth: islandTraceBirthV2{releases: 2}},
		{name: "debug missing drain", birth: islandTraceBirthV2{debug: true, releases: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateIslandNativeTraceV2([]*islandTraceBirthV2{&test.birth},
				0, nil, nil, 0, "", nil)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%t, validation=%v", test.valid, err)
			}
		})
	}
}
