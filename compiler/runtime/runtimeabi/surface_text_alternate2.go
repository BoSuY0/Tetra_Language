package runtimeabi

import "fmt"

const (
	SurfaceV2TextStatusOK                   = 0
	SurfaceV2TextStatusInvalidArgument      = 1
	SurfaceV2TextStatusInvalidUTF8          = 2
	SurfaceV2TextStatusInvalidDirection     = 3
	SurfaceV2TextStatusInsufficientCapacity = 4
	SurfaceV2TextStatusInvalidFontHandle    = 5
	SurfaceV2TextStatusFontLimit            = 6
	SurfaceV2TextStatusBackendFailure       = 7
)

const (
	SurfaceV2TextDirectionAuto = 0
	SurfaceV2TextDirectionLTR  = 1
	SurfaceV2TextDirectionRTL  = 2
)

const (
	surfaceV2TextStyleSizeBits       = 20
	surfaceV2TextStyleSizeMask       = (1 << surfaceV2TextStyleSizeBits) - 1
	surfaceV2TextStyleDirectionShift = surfaceV2TextStyleSizeBits
	surfaceV2TextStyleDirectionMask  = 3 << surfaceV2TextStyleDirectionShift
	surfaceV2TextStyleKnownMask      = surfaceV2TextStyleSizeMask | surfaceV2TextStyleDirectionMask
	surfaceV2TextMaximumSize26_6     = 1024 * 64
)

func PackSurfaceV2TextStyle(size26_6 int, direction int) (int, error) {
	if size26_6 <= 0 || size26_6 > surfaceV2TextMaximumSize26_6 {
		return 0, fmt.Errorf("Surface v2 text size %d is outside 1..%d", size26_6, surfaceV2TextMaximumSize26_6)
	}
	if direction < SurfaceV2TextDirectionAuto || direction > SurfaceV2TextDirectionRTL {
		return 0, fmt.Errorf("Surface v2 text direction %d is invalid", direction)
	}
	return size26_6 | direction<<surfaceV2TextStyleDirectionShift, nil
}

func UnpackSurfaceV2TextStyle(style int) (size26_6 int, direction int, err error) {
	if style < 0 || style&^surfaceV2TextStyleKnownMask != 0 {
		return 0, 0, fmt.Errorf("Surface v2 text style 0x%x has reserved bits", uint32(style))
	}
	size26_6 = style & surfaceV2TextStyleSizeMask
	direction = (style & surfaceV2TextStyleDirectionMask) >> surfaceV2TextStyleDirectionShift
	if size26_6 <= 0 || size26_6 > surfaceV2TextMaximumSize26_6 {
		return 0, 0, fmt.Errorf("Surface v2 text size %d is outside 1..%d", size26_6, surfaceV2TextMaximumSize26_6)
	}
	if direction > SurfaceV2TextDirectionRTL {
		return 0, 0, fmt.Errorf("Surface v2 text direction %d is invalid", direction)
	}
	return size26_6, direction, nil
}
