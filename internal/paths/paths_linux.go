//go:build linux

package paths

func platformize(d PlatformDirs) (PlatformDirs, error) {
	return d, nil
}
