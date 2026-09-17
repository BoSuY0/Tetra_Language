package lower

import (
	"strings"
	"testing"
)

const inheritedSliceResultSourceV3 = `
func produce() -> []u8 uses alloc, mem:
    let value = make_u8(19)
    return value
func forward() -> []u8 uses alloc, mem:
    return produce()
func exercise() -> Int uses alloc, mem:
    let value = forward()
    return value.len - 19
func main() -> Int:
    return 0
`

func TestInheritedSliceResultV3Source(t *testing.T) {
	variants := map[string]string{
		"named": inheritedSliceResultSourceV3,
		"inline": strings.Replace(inheritedSliceResultSourceV3,
			"    let value = make_u8(19)\n    return value", "    return make_u8(19)", 1),
		"cleanup": strings.Replace(inheritedSliceResultSourceV3, "    let value = make_u8(19)",
			"    let scratch = make_u8(7)\n    let value = make_u8(19)", 1),
		"alias": strings.Replace(inheritedSliceResultSourceV3, "    return value",
			"    let alias = value\n    return alias", 1),
		"replacement": strings.Replace(inheritedSliceResultSourceV3,
			"    let value = forward()", "    var value = forward()\n    value = forward()", 1),
		"argument": strings.Replace(strings.Replace(inheritedSliceResultSourceV3,
			"produce() ->", "produce(size: Int) ->", 1),
			"return produce()", "return produce(31 - 12)", 1),
	}
	for name, source := range variants {
		for _, element := range []string{"u8", "u16", "i32", "bool"} {
			t.Run(name+"/"+element, func(t *testing.T) {
				source := strings.ReplaceAll(strings.ReplaceAll(source,
					"[]u8", "[]"+element), "make_u8", "make_"+element)
				result := inheritedAggregatePipelineV3(t, source)
				assertInheritedAggregateNativeV3(t, result)
			})
		}
	}
}
