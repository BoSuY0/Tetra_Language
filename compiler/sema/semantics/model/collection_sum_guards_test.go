package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCollectionEnumLegacyWireV10(t *testing.T) {
	for _, value := range []any{
		CollectionEnumElementV7{}, CollectionEnumLeafV7{},
	} {
		body, err := json.Marshal(value)
		if err != nil || strings.Contains(string(body), "V10") {
			t.Fatalf("legacy enum wire changed: %s, %v", body, err)
		}
	}
}
