//go:build windows

package telemetry

import (
	"syscall"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func osStatFS(path string) (diskSample, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return diskSample{}, err
	}
	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64
	r1, _, callErr := getDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalNumberOfBytes)),
		uintptr(unsafe.Pointer(&totalNumberOfFreeBytes)),
	)
	if r1 == 0 {
		return diskSample{}, callErr
	}
	return diskSample{TotalBytes: totalNumberOfBytes, FreeBytes: freeBytesAvailable}, nil
}
