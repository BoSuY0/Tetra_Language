package skips

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApproveRequiresTheObservedReasonAndCondition(t *testing.T) {
	entries := []Entry{{Package: "./p", Test: "TestA/sub", Reason: "fixture unavailable",
		When: Condition{Kind: "env_unset", Names: []string{"FIXTURE"}}}}
	for _, tc := range []struct {
		name, pkg, test, reason string
		env                     []string
		want                    bool
	}{
		{"matching", "./p", "TestA/sub", "fixture unavailable", nil, true},
		{"other package", "./q", "TestA/sub", "fixture unavailable", nil, false},
		{"other test", "./p", "TestOther", "fixture unavailable", nil, false},
		{"other reason", "./p", "TestA/sub", "failed to initialize", nil, false},
		{"condition false", "./p", "TestA/sub", "fixture unavailable",
			[]string{"FIXTURE=ready"}, false},
		{"last value", "./p", "TestA/sub", "fixture unavailable",
			[]string{"FIXTURE=ready", "FIXTURE="}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			detail := Approve(entries, tc.pkg, tc.test, tc.reason, tc.env, CurrentHost())
			if (detail != "") != tc.want || tc.want &&
				detail != "fixture unavailable (env_unset: FIXTURE empty)" {
				t.Fatalf("approval = %q, want approved=%t", detail, tc.want)
			}
		})
	}
}

func TestEvaluateConditions(t *testing.T) {
	for _, tc := range []struct {
		name string
		when Condition
		env  map[string]string
		host Host
		want bool
		fact string
	}{
		{"unset", Condition{Kind: "env_unset", Names: []string{"A", "B"}}, nil, Host{}, true, "A empty"},
		{"one set", Condition{Kind: "env_unset", Names: []string{"A", "B"}},
			map[string]string{"A": "1"}, Host{}, false, ""},
		{"not value", Condition{Kind: "env_not_value", Names: []string{"A"}, Value: "1"},
			map[string]string{"A": "2"}, Host{}, true, "A != 1"},
		{"equal", Condition{Kind: "env_not_value", Names: []string{"A"}, Value: "1"},
			map[string]string{"A": "1"}, Host{}, false, ""},
		{"no wayland", Condition{Kind: "no_wayland"}, map[string]string{"XDG_RUNTIME_DIR": "/x"},
			Host{}, true, "WAYLAND_DISPLAY empty"},
		{"wayland", Condition{Kind: "no_wayland"},
			map[string]string{"WAYLAND_DISPLAY": "x", "XDG_RUNTIME_DIR": "/x"}, Host{}, false, ""},
		{"dbus", Condition{Kind: "no_session_dbus"}, nil, Host{}, true,
			"DBUS_SESSION_BUS_ADDRESS empty"},
		{"os", Condition{Kind: "host_os_not", OS: []string{"darwin"}}, nil,
			Host{OS: "linux"}, true, "GOOS=linux"},
		{"arch", Condition{Kind: "host_arch_not", Arch: []string{"amd64"}}, nil,
			Host{Arch: "arm64"}, true, "GOARCH=arm64"},
		{"unknown host", Condition{Kind: "host_arch_not", Arch: []string{"amd64"}}, nil,
			Host{Arch: "unknown"}, false, ""},
		{"decision", Condition{Kind: "owner_decision", Decision: "Accept this limit.", Ref: "brief"},
			nil, Host{}, true, "Accept this limit."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, fact := Evaluate(Entry{When: tc.when}, tc.env, tc.host)
			if got != tc.want || !strings.Contains(fact, tc.fact) {
				t.Fatalf("got %t, %q", got, fact)
			}
		})
	}
}

func TestValidateAndMatch(t *testing.T) {
	base := Entry{Package: "./p", Test: "TestA/sub", Reason: "missing",
		When: Condition{Kind: "env_unset", Names: []string{"A"}}}
	second := base
	second.When.Names = []string{"B"}
	if err := Validate([]Entry{base, second}); err != nil {
		t.Fatal(err)
	}
	if err := Validate([]Entry{base, base}); err == nil {
		t.Fatal("accepted duplicate")
	}
	if len(Match([]Entry{base, second}, "./p", "TestA/sub", "missing")) != 2 ||
		len(Match([]Entry{base}, "./p", "TestA", "missing")) != 0 ||
		len(Match([]Entry{base}, "./p", "TestA/sub", "missing something")) != 0 {
		t.Fatal("name or reason did not match exactly")
	}
	for _, when := range []Condition{
		{Kind: "host_os_not", OS: []string{"made-up"}},
		{Kind: "host_arch_not", Arch: []string{"made-up"}},
		{Kind: "unknown"}, {Kind: "env_unset", Names: []string{"BAD=NAME"}},
	} {
		entry := base
		entry.When = when
		if err := Validate([]Entry{entry}); err == nil {
			t.Fatalf("accepted %+v", when)
		}
	}
	prefix := base
	prefix.Reason, prefix.ReasonPrefix = "", "host cannot execute target binary "
	if len(Match([]Entry{prefix}, "./p", "TestA/sub", prefix.ReasonPrefix+"/tmp/a")) != 1 {
		t.Fatal("reason prefix did not match")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	file := filepath.Join(t.TempDir(), "tiers.json")
	valid := `{"other":true,"approved_skips":[{"package":"./p","test":"TestA",` +
		`"reason":"x","when":{"kind":"no_wayland"}}]}`
	if err := os.WriteFile(file, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	if entries, err := Load(file); err != nil || len(entries) != 1 {
		t.Fatalf("valid extensible inventory: entries=%v err=%v", entries, err)
	}
	data := `{"other":true,"approved_skips":[{"package":"./p","test":"TestA",` +
		`"reason":"x","when":{"kind":"no_wayland","unknown":true}}]}`
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(file); err == nil {
		t.Fatal("unknown condition field was accepted")
	}
}
