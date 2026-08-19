package provision

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// File reads a pre-seeded NodeConfig from disk. It is how a fleet-management tool
// (or an installer) can drop in credentials without the client ever talking to a
// backend, and it is the shape the future backend response is modelled on.
type File struct {
	path     string
	base     NodeConfig
	readFile func(string) ([]byte, error)
}

func NewFile(path string, base NodeConfig) *File {
	return &File{path: path, base: base, readFile: os.ReadFile}
}

func (f *File) Name() string { return "file" }

func (f *File) Fetch(_ context.Context) (*NodeConfig, error) {
	data, err := f.readFile(f.path)
	if err != nil {
		return nil, fmt.Errorf("file provisioner: %w", err)
	}

	// Decoding into the base means keys the file omits inherit the configured
	// values rather than resetting to zero.
	cfg := f.base
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("file provisioner: %s: %w", f.path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("file provisioner: %s: %w", f.path, err)
	}
	return &cfg, nil
}
