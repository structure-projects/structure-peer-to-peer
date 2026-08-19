package binary

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixture builds a resolver whose exe dir and working dir are separate temp
// trees, so search order can be observed unambiguously.
type fixture struct {
	resolver *Alongside
	exeDir   string
	workDir  string
	pathHit  string
	euid     int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := &fixture{exeDir: t.TempDir(), workDir: t.TempDir(), euid: 501}
	f.resolver = &Alongside{
		executable: func() (string, error) { return filepath.Join(f.exeDir, "stp2p"), nil },
		getwd:      func() (string, error) { return f.workDir, nil },
		lookPath: func(name string) (string, error) {
			if f.pathHit == "" {
				return "", errors.New("not in $PATH")
			}
			return f.pathHit, nil
		},
		stat:    func(p string) (fs.FileInfo, error) { return os.Stat(p) },
		geteuid: func() int { return f.euid },
	}
	return f
}

func touch(t *testing.T, dir, name string, mode fs.FileMode) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), mode))
	return path
}

func TestResolvePrefersExecutableDir(t *testing.T) {
	f := newFixture(t)
	want := touch(t, f.exeDir, Tailscaled, 0o755)
	touch(t, f.workDir, Tailscaled, 0o755)
	f.pathHit = "/usr/local/bin/tailscaled"

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveFallsBackToExecutableBinSubdir(t *testing.T) {
	f := newFixture(t)
	want := touch(t, filepath.Join(f.exeDir, "bin"), Tailscale, 0o755)
	touch(t, f.workDir, Tailscale, 0o755)

	got, err := f.resolver.Resolve(Tailscale)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveFallsBackToWorkingDir(t *testing.T) {
	f := newFixture(t)
	want := touch(t, f.workDir, Tailscale, 0o755)
	f.pathHit = "/usr/local/bin/tailscale"

	got, err := f.resolver.Resolve(Tailscale)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// `make deps` writes into ./bin, so a developer running from the repo root must
// find the downloaded binaries.
func TestResolveFindsWorkingDirBinSubdir(t *testing.T) {
	f := newFixture(t)
	want := touch(t, filepath.Join(f.workDir, "bin"), Tailscaled, 0o755)
	f.pathHit = "/usr/local/bin/tailscaled"

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveFallsBackToPath(t *testing.T) {
	f := newFixture(t)
	f.pathHit = "/usr/local/bin/tailscaled"

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, "/usr/local/bin/tailscaled", got)
}

func TestResolveSkipsNonExecutableFile(t *testing.T) {
	f := newFixture(t)
	touch(t, f.exeDir, Tailscaled, 0o644)
	want := touch(t, f.workDir, Tailscaled, 0o755)

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveSkipsDirectoryWithMatchingName(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, os.MkdirAll(filepath.Join(f.exeDir, Tailscaled), 0o755))
	want := touch(t, f.workDir, Tailscaled, 0o755)

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveNotFoundListsSearchedLocations(t *testing.T) {
	f := newFixture(t)

	_, err := f.resolver.Resolve(Tailscaled)
	require.ErrorIs(t, err, ErrNotFound)
	assert.Contains(t, err.Error(), f.exeDir)
	assert.Contains(t, err.Error(), f.workDir)
	assert.Contains(t, err.Error(), "$PATH")
	assert.Contains(t, err.Error(), "make deps")
}

func TestResolveToleratesUnavailableExecutablePath(t *testing.T) {
	f := newFixture(t)
	f.resolver.executable = func() (string, error) { return "", errors.New("unavailable") }
	want := touch(t, f.workDir, Tailscale, 0o755)

	got, err := f.resolver.Resolve(Tailscale)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// `sudo stp2p start` from a directory anyone can write to must not execute a
// planted ./tailscaled as root.
func TestResolveIgnoresWorkingDirWhenRoot(t *testing.T) {
	f := newFixture(t)
	f.euid = 0
	planted := touch(t, f.workDir, Tailscaled, 0o755)
	touch(t, filepath.Join(f.workDir, "bin"), Tailscaled, 0o755)
	f.pathHit = "/usr/local/bin/tailscaled"

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, "/usr/local/bin/tailscaled", got)
	assert.NotEqual(t, planted, got)
}

// The documented workflow is `sudo bin/stp2p start`, where the binaries `make
// deps` downloaded sit next to the executable — that must keep working as root.
func TestResolveStillPrefersExecutableDirWhenRoot(t *testing.T) {
	f := newFixture(t)
	f.euid = 0
	want := touch(t, f.exeDir, Tailscaled, 0o755)
	f.pathHit = "/usr/local/bin/tailscaled"

	got, err := f.resolver.Resolve(Tailscaled)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveNotFoundExplainsTheRootRestriction(t *testing.T) {
	f := newFixture(t)
	f.euid = 0

	_, err := f.resolver.Resolve(Tailscaled)
	require.ErrorIs(t, err, ErrNotFound)
	assert.NotContains(t, err.Error(), f.workDir)
	assert.Contains(t, err.Error(), "not searched when running as root")
}
