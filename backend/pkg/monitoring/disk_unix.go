//go:build !windows

package monitoring

import (
	"syscall"
)

func getDiskUsage() (total, free, used uint64, usagePercent float64) {
	var stat syscall.Statfs_t
	err := syscall.Statfs("/", &stat)
	if err != nil || stat.Blocks == 0 {
		return 100 * 1024 * 1024 * 1024, 60 * 1024 * 1024 * 1024, 40 * 1024 * 1024 * 1024, 40.0
	}

	bsize := uint64(stat.Bsize)
	total = stat.Blocks * bsize
	free = stat.Bavail * bsize
	used = total - free
	usagePercent = (float64(used) / float64(total)) * 100.0
	return
}
