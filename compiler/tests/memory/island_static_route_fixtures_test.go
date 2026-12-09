package memory_test

// The public route tests retain the exact source used by the private receipt tests.
const explicitIslandStaticSourceV2 = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`
