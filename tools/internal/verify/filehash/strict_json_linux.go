//go:build linux

package filehash

import "tetra_language/internal/strictjson"

func decodeJSON(raw []byte, value any) error {
	return strictjson.DecodeExtensible(raw, value, strictjson.UnlimitedLimits())
}
