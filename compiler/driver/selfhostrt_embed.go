package driver

import (
	surfacev2runtime "tetra_language/compiler/runtime/surface_v2"
	selfhostrt "tetra_language/runtime/selfhost"
)

// Embedded self-host runtime sources.
//
// These are compiled into TOBJ objects on demand and linked when actors are used.

var embeddedPrivacyTokenLinuxX64 = selfhostrt.PrivacyTokenLinuxX64()

var embeddedSurfaceV2LinuxX64 = selfhostrt.SurfaceV2LinuxX64()

var embeddedSurfaceV2TrustedNativeInputs = surfacev2runtime.TrustedNativeInputs()
