//go:build !windows

package metadata

import (
	"path/filepath"
	"syscall"
)

func collectStorage(root string) StorageInfo {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return StorageInfo{}
	}
	var stats syscall.Statfs_t
	if err := syscall.Statfs(absolute, &stats); err != nil {
		return StorageInfo{ModelPath: &absolute}
	}
	free := int64(stats.Bavail) * int64(stats.Bsize)
	total := int64(stats.Blocks) * int64(stats.Bsize)
	return StorageInfo{
		ModelPath:  &absolute,
		FreeBytes:  &free,
		TotalBytes: &total,
	}
}
