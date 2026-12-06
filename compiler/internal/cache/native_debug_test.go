package cache

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/format/tobj"
)

func TestDebugCacheRetainsRecursiveTypesAndMatchesObjectBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unit.tobj")
	link := &debuginfo.Type{Name: "Link", Encoding: debuginfo.Record, Bytes: 8}
	ptr := &debuginfo.Type{Name: "*Link", Encoding: debuginfo.Pointer, Bytes: 8, Element: link}
	link.Fields = []debuginfo.Field{{Name: "next", Type: ptr}}
	code := []byte{0xc3}
	obj := &tobj.Object{Code: code, DebugFunctions: []debuginfo.Function{{
		Name: "next", Size: 1, Source: &debuginfo.Source{Return: ptr},
	}}}
	wire := []byte("exact object")
	if err := storeDebugSidecar(path, wire, obj); err != nil {
		t.Fatal(err)
	}
	restored := &tobj.Object{Code: code}
	if loadDebugSidecar(path, []byte("different object"), restored) {
		t.Fatal("sidecar matched different object bytes")
	}
	if !loadDebugSidecar(path, wire, restored) {
		t.Fatal("missing matching sidecar")
	}
	got := restored.DebugFunctions[0].Source.Return
	if got.Element.Fields[0].Type != got {
		t.Fatal("missing recursive pointer in cached debug type")
	}

	sidecar := path + ".debug.json"
	raw, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := bytes.Replace(raw, []byte(`"Types":`), []byte(`"Types":[],"Types":`), 1)
	if err := os.WriteFile(sidecar, duplicate, 0600); err != nil {
		t.Fatal(err)
	}
	if loadDebugSidecar(path, wire, &tobj.Object{Code: code}) {
		t.Fatal("sidecar accepted duplicate keys")
	}
}
