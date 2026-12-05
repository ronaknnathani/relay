package mux

// Requirement describes what one managed Relay command needs from Herdr.
// Managed programs and managed child sessions have no non-Herdr fallback, so
// every unmet requirement fails closed with setup or start instructions.
type Requirement struct {
	// Command names the Relay command being guarded, for actionable errors.
	Command string
	// Topology requires an owning Herdr workspace because the command creates
	// or controls tabs and panes.
	Topology bool
	// Available reports whether the herdr binary is installed. nil uses the
	// backend's default.
	Available func() bool
	// Agents lists live Herdr agents. nil uses the backend's default.
	Agents func() ([]Agent, error)
}

// Readiness is the verified Herdr context for one managed Relay command.
type Readiness struct {
	WorkspaceID string
	// Agents is the agent list observed while verifying the server, so callers
	// reuse it instead of running `herdr agent list` twice.
	Agents []Agent
}
