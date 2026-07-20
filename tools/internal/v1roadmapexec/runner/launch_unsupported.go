//go:build !linux || !amd64

package runner

func ProbeConfinement(ConfinementSpec) error {
	return &codedError{"CONFINEMENT_UNAVAILABLE", "roadmap execution confinement requires linux-x64"}
}

func Launch(LaunchSpec) (LaunchResult, error) {
	return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", "roadmap execution confinement requires linux-x64"}
}

func InternalLaunchFromFDs() error {
	return &codedError{"CONFINEMENT_UNAVAILABLE", "internal launcher requires linux-x64"}
}
