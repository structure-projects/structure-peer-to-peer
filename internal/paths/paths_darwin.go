//go:build darwin

package paths

func platformize(d PlatformDirs) (PlatformDirs, error) {
	d.StateDir = privatePrefix(d.StateDir)
	d.StateFile = privatePrefix(d.StateFile)
	d.RunDir = privatePrefix(d.RunDir)
	d.Socket = privatePrefix(d.Socket)
	d.PidFile = privatePrefix(d.PidFile)
	d.LogFile = privatePrefix(d.LogFile)
	d.LegacySymlink = privatePrefix(d.LegacySymlink)
	return d, nil
}
