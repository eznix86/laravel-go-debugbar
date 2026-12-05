//go:build !unix

package debugbar

import "runtime"

func peakMemory() *uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	return &stats.Sys
}
