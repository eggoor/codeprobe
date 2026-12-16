package examiner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// copyDirectory copies the regular files below source into destination. It is
// used to build a disposable execution tree without modifying the submitted
// code artifacts. Symlinks and special files are rejected because a model
// submission is expected to contain only regular source files.
func copyDirectory(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", source)
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return os.MkdirAll(destination, 0o755)
		}
		target := filepath.Join(destination, relative)
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case entryInfo.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("symbolic links are not allowed in a submission: %s", relative)
		case entryInfo.IsDir():
			return os.MkdirAll(target, entryInfo.Mode().Perm())
		case entryInfo.Mode().IsRegular():
			if err := copyFile(path, target, entryInfo.Mode().Perm()); err != nil {
				return fmt.Errorf("copy %s: %w", relative, err)
			}
			return nil
		default:
			return fmt.Errorf("unsupported file type in submission: %s", relative)
		}
	})
}

func copyFile(source, destination string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}
