package main

import (
	"fmt"
	"math/bits"
	"strings"
)

func cpuMasks(cores []uintptr) (all, physical uintptr) {
	for _, m := range cores {
		all |= m
		physical |= m & -m
	}
	return
}
func selectMask(cores []uintptr, option string) (uintptr, error) {
	if option != "16" && option != "cores" {
		return 0, nil
	}
	all, physical := cpuMasks(cores)
	if len(cores) != 8 || bits.OnesCount(uint(all)) != 16 || bits.OnesCount(uint(physical)) != 8 {
		return 0, fmt.Errorf("Expected 8 physical cores and 16 logical processors. Use parallel+8 without affinity instead")
	}
	if option == "cores" {
		return physical, nil
	}
	return all, nil
}
func cpuHeader(cores []uintptr) string {
	names := []string{"elapsed_s"}
	for i, m := range cores {
		for m != 0 {
			n := bits.TrailingZeros(uint(m))
			names = append(names, fmt.Sprintf("core%d_CPU%d_pct", i, n))
			m &= m - 1
		}
	}
	return strings.Join(names, ",")
}
