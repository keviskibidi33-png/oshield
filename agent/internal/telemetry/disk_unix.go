//go:build !windows

package telemetry

import "syscall"

func osStatFS(path string) (diskSample, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return diskSample{}, err
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	return diskSample{TotalBytes: total, FreeBytes: free}, nil
}
