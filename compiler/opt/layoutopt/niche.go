package layoutopt

// BoolSumStorage uses one byte for a sum with an empty arm and a Bool arm.
// Byte zero still represents the first arm's zero value.
type BoolSumStorage uint8

const (
	BoolSumUnpacked BoolSumStorage = iota
	BoolSumEmptyFirst
	BoolSumValueFirst
)

// StorageForBoolSum leaves explicit representations unchanged.
func StorageForBoolSum(locked bool, empty, value int32) BoolSumStorage {
	if !locked {
		switch {
		case empty == 0 && value == 1:
			return BoolSumEmptyFirst
		case value == 0 && empty == 1:
			return BoolSumValueFirst
		}
	}
	return BoolSumUnpacked
}
