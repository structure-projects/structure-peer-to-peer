// Package binary locates the official tailscale/tailscaled executables that
// this client supervises.
package binary

import "errors"

// The executables this project shells out to.
const (
	Tailscale  = "tailscale"
	Tailscaled = "tailscaled"
)

// ErrNotFound is returned when none of the search locations hold the requested
// executable.
var ErrNotFound = errors.New("binary not found")

// Resolver turns an executable name into an absolute path.
type Resolver interface {
	Resolve(name string) (string, error)
}
