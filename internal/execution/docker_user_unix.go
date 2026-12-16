//go:build unix

package execution

import (
	"fmt"
	"os"
)

func dockerUser() string {
	if os.Getuid() == 0 {
		return ""
	}
	return fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
}
