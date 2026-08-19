package binary

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Alongside looks for executables shipped next to stp2p before falling back to
// the system. Search order: the directory holding stp2p, its bin/ subdirectory,
// the working directory, its bin/ subdirectory, then $PATH.
//
// This is what lets `make deps` drop the pinned binaries into ./bin and have
// them win over any tailscale the host happens to have installed. Phase 2 needs
// no change here: Tauri's externalBin places the sidecars next to the app
// executable, which is already the first candidate.
//
// When running as root the working directory is dropped from the search. The
// mutating commands need root, and resolving a relative path as root would let
// anyone who can write to the current directory — /tmp, a shared checkout, a
// downloads folder — have their ./tailscaled executed with full privileges. The
// directory holding stp2p stays trusted because replacing it already requires the
// privileges being sought.
type Alongside struct {
	executable func() (string, error)
	getwd      func() (string, error)
	lookPath   func(string) (string, error)
	stat       func(string) (fs.FileInfo, error)
	geteuid    func() int
}

// NewAlongside returns a resolver wired to the real process and filesystem.
func NewAlongside() *Alongside {
	return &Alongside{
		executable: os.Executable,
		getwd:      os.Getwd,
		lookPath:   exec.LookPath,
		stat:       func(p string) (fs.FileInfo, error) { return os.Stat(p) },
		geteuid:    os.Geteuid,
	}
}

// Resolve returns the absolute path of name, or an error naming every location
// that was searched — the failure mode here is usually "forgot to run make
// deps", and the list makes that obvious.
func (a *Alongside) Resolve(name string) (string, error) {
	var searched []string

	for _, dir := range a.candidateDirs() {
		candidate := filepath.Join(dir, name)
		searched = append(searched, candidate)
		if a.isExecutable(candidate) {
			return candidate, nil
		}
	}

	if path, err := a.lookPath(name); err == nil {
		return path, nil
	}
	searched = append(searched, "$PATH")

	hint := "run `make deps` to fetch it"
	if a.skipWorkingDir() {
		hint += "; the working directory is not searched when running as root"
	}
	return "", fmt.Errorf("%w: %s; searched %s (%s)",
		ErrNotFound, name, strings.Join(searched, ", "), hint)
}

func (a *Alongside) candidateDirs() []string {
	var dirs []string

	if exe, err := a.executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, exeDir, filepath.Join(exeDir, "bin"))
	}
	if !a.skipWorkingDir() {
		if wd, err := a.getwd(); err == nil {
			dirs = append(dirs, wd, filepath.Join(wd, "bin"))
		}
	}
	return dirs
}

func (a *Alongside) skipWorkingDir() bool {
	return a.geteuid != nil && a.geteuid() == 0
}

func (a *Alongside) isExecutable(path string) bool {
	info, err := a.stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}
