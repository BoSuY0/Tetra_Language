//go:build !linux

package memory_test

// Soak slots pin their native runs only on Linux.
func soakSlotCPUsV15(count int) []int {
	slots := make([]int, count)
	for index := range slots {
		slots[index] = -1
	}
	return slots
}

func pinSoakThreadV15(int) func() bool { return func() bool { return true } }

func currentSoakThreadCPUsV15() []int { return nil }

func soakMemAvailableV15() uint64 { return 0 }
