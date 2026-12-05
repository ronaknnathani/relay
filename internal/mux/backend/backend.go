// Package backend connects Relay's managed-session code to its terminal
// multiplexer. Herdr is the only backend.
package backend

import (
	"context"
	"time"

	"github.com/ronaknnathani/relay/internal/herdr"
	"github.com/ronaknnathani/relay/internal/mux"
)

// Available reports whether the multiplexer CLI is installed.
func Available() bool { return herdr.Available() }

// NewClient returns a multiplexer client whose commands are canceled with ctx
// and bounded by timeout when timeout is positive.
func NewClient(ctx context.Context, timeout time.Duration) mux.Client {
	return herdr.NewClientWithCommandTimeout(ctx, timeout)
}

// Require verifies the multiplexer binary, workspace topology, and running server.
func Require(requirement mux.Requirement) (mux.Readiness, error) { return herdr.Require(requirement) }

// RequireContext verifies the binary and workspace topology without contacting the server.
func RequireContext(requirement mux.Requirement) (string, error) {
	return herdr.RequireContext(requirement)
}
