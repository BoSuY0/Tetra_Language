package notice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJSONIngressNoticeAndOutbox(t *testing.T) {
	for _, kind := range []string{"notice", "outbox"} {
		for _, tc := range []struct {
			name      string
			change    func(string) string
			wantError bool
		}{
			{"future field", func(s string) string {
				return strings.Replace(s, "{", `{"future":1,`, 1)
			}, false},
			{"torn", func(s string) string { return strings.TrimSpace(s)[:10] }, true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				s := Store{Root: filepath.Join(t.TempDir(), "notices")}
				var path string
				if kind == "notice" {
					n := sample("failure", "alice")
					if err := s.Publish(n); err != nil {
						t.Fatal(err)
					}
					path = filepath.Join(s.subscriberDir("alice"), name(n.ID)+".json")
				} else {
					f := Failure{ID: "failure", Image: "image", Test: "TestOne",
						Evidence: "evidence", Subscribers: []string{"alice"},
						CreatedAt: time.Unix(123, 0).UTC()}
					if err := s.Enqueue(f); err != nil {
						t.Fatal(err)
					}
					path = filepath.Join(s.Root, ".outbox", name(f.ID)+".json")
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.change(string(raw))), 0o600); err != nil {
					t.Fatal(err)
				}
				if kind == "notice" {
					_, err = s.Pending("alice")
				} else {
					err = s.flush(nil)
				}
				if (err != nil) != tc.wantError {
					t.Fatalf("read error = %v, want error %t", err, tc.wantError)
				}
			})
		}
	}
}
