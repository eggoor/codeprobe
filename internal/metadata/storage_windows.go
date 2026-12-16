//go:build windows

package metadata

import "path/filepath"

func collectStorage(root string) StorageInfo {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return StorageInfo{}
	}
	return StorageInfo{ModelPath: &absolute}
}
