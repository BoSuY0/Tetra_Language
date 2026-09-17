package semantics

import (
	"strings"
	"testing"
)

const actorPartialPayloadV1 = `
struct Pair:
    first: []u8
    second: []u8
func transmit(target: ActorRef<Pair>, value: consume Pair) -> SendResult<Pair> uses actors:
    return send_typed(target, value)
func sender(target: ActorRef<Pair>, value: consume Pair) -> Int uses actors, mem:
    drop(value.first)
    BODY
func main() -> Int:
    return 0
`

func TestActorPartialPayloadRetainsSiblingAuthority(t *testing.T) {
	source := strings.Replace(actorPartialPayloadV1, "BODY", "drop(value.second)\n    return 0", 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorPartialPayloadCannotEscapeOrDropTwice(t *testing.T) {
	for _, body := range []string{
		"drop(value.first)\n    return 0",
		"let result = send_typed(target, value)\n    return 0",
		"let result = transmit(target, value)\n    return 0",
	} {
		t.Run(strings.Split(body, "\n")[0], func(t *testing.T) {
			source := strings.Replace(actorPartialPayloadV1, "BODY", body, 1)
			_, err := checkActorStaticABISource(t, source)
			if err == nil {
				t.Fatal("partially consumed actor payload escaped or released its dead leaf again")
			}
			if !strings.Contains(err.Error(), "consumed") {
				t.Fatalf("rejection did not establish consumed-leaf safety: %v", err)
			}
		})
	}
}
