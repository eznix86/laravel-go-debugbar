//go:build unix

package debugbar

import (
	"runtime"
	"syscall"
)

func peakMemory() *uint64 {
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) != nil {
		return nil
	}
	peak := uint64(usage.Maxrss)
	if runtime.GOOS != "darwin" {
		peak *= 1024
	}

	return &peak
}
