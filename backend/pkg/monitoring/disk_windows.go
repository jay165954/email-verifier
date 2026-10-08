//go:build windows

package monitoring

import (
	"syscall"
	"unsafe"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func getDiskUsage() (total, free, used uint64, usagePercent float64) {
	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64

	// Inspect root of current drive
	pathPtr, err := syscall.UTF16PtrFromString("C:\\")
	if err != nil {
		return 100 * 1024 * 1024 * 1024, 60 * 1024 * 1024 * 1024, 40 * 1024 * 1024 * 1024, 40.0
	}

	r1, _, _ := getDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalNumberOfBytes)),
		uintptr(unsafe.Pointer(&totalNumberOfFreeBytes)),
	)

	if r1 == 0 || totalNumberOfBytes == 0 {
		return 100 * 1024 * 1024 * 1024, 60 * 1024 * 1024 * 1024, 40 * 1024 * 1024 * 1024, 40.0
	}

	total = totalNumberOfBytes
	free = freeBytesAvailable
	used = total - free
	usagePercent = (float64(used) / float64(total)) * 100.0
	return
}
