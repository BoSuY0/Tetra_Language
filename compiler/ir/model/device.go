package ir

type DeviceOp uint8

const (
	DeviceVolatileRead DeviceOp = iota + 1
	DeviceVolatileWrite
	DeviceFenceRead
	DeviceFenceWrite
	DeviceFenceFull
	DeviceFenceCompiler
	DeviceRelax
	DevicePortIn
	DevicePortOut
)

func DeviceOperation(op DeviceOp) (pop, push int, ok bool) {
	switch op {
	case DeviceVolatileRead, DevicePortIn:
		return 1, 1, true
	case DeviceVolatileWrite, DevicePortOut:
		return 2, 0, true
	case DeviceFenceRead, DeviceFenceWrite, DeviceFenceFull, DeviceFenceCompiler, DeviceRelax:
		return 0, 0, true
	default:
		return 0, 0, false
	}
}

func (i *IRInstr) OrderedDeviceEffect() bool {
	return i.Volatile || i.Kind == IRDeviceOperation ||
		i.Kind == IRMmioReadI32 || i.Kind == IRMmioWriteI32
}
