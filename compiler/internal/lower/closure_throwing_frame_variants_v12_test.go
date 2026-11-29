package lower

import "testing"

const closureThrowingMultiFieldSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
    marker: Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback, marker: 1)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingOwnerInputSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(data: consume []u8, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let holder: Holder = try make(data, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingSecondObservationSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    let first: Int = holder.cb()
    let second: Int = holder.cb()
    return first + second
func main() -> Int:
    return 0
`

const closureThrowingGenericSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(0, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func TestThrowingClosureFrameMultiFieldLowerV12(t *testing.T) {
	lowerThrowingClosureFrameSourceV12(t, closureThrowingMultiFieldSourceV12)
}

func TestThrowingClosureFrameOwnerInputLowerV12(t *testing.T) {
	lowerThrowingClosureFrameSourceV12(t, closureThrowingOwnerInputSourceV12)
}

func TestThrowingClosureFrameSecondObservationLowerV12(t *testing.T) {
	lowerThrowingClosureFrameSourceV12(t, closureThrowingSecondObservationSourceV12)
}

func TestThrowingClosureFrameGenericInstanceLowerV12(t *testing.T) {
	lowerThrowingClosureFrameSourceV12(t, closureThrowingGenericSourceV12)
}
