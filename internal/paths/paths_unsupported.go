//go:build !darwin && !linux

package paths

import (
	"fmt"
	"runtime"
)

func platformize(PlatformDirs) (PlatformDirs, error) {
	return PlatformDirs{}, fmt.Errorf("paths: %s is not supported yet; only darwin and linux are", runtime.GOOS)
}
