package herdr

import (
	"fmt"
	"strings"

	"github.com/ronaknnathani/relay/internal/mux"
)

// RequireContext verifies the Herdr binary and workspace topology without
// contacting the Herdr server, so callers can fail early before taking locks.
func RequireContext(requirement mux.Requirement) (string, error) {
	command := requirementCommand(requirement)
	available := requirement.Available
	if available == nil {
		available = Available
	}
	if !available() {
		return "", fmt.Errorf(
			"%s requires Herdr, but the herdr binary is not on PATH; "+
				"install Herdr, approve its Copilot or Claude integration, start the Herdr server, then retry",
			command,
		)
	}
	if !requirement.Topology {
		return "", nil
	}
	workspaceID, err := RequireEnvironment()
	if err != nil {
		return "", fmt.Errorf(
			"%s requires a Herdr-managed pane: %w; start or attach Herdr and run %s from a Herdr pane",
			command, err, command,
		)
	}
	return workspaceID, nil
}

func requirementCommand(requirement mux.Requirement) string {
	command := strings.TrimSpace(requirement.Command)
	if command == "" {
		return "this managed Relay command"
	}
	return command
}

// Require verifies the Herdr binary, workspace topology, and running server
// before a managed Relay session starts or resumes.
func Require(requirement mux.Requirement) (mux.Readiness, error) {
	command := requirementCommand(requirement)
	workspaceID, err := RequireContext(requirement)
	if err != nil {
		return mux.Readiness{}, err
	}
	readiness := mux.Readiness{WorkspaceID: workspaceID}
	agents := requirement.Agents
	if agents == nil {
		agents = NewClient().Agents
	}
	live, err := agents()
	if err != nil {
		return mux.Readiness{}, fmt.Errorf(
			"%s requires a running Herdr server, but listing agents failed: %w; "+
				"start or attach Herdr, verify it with `herdr agent list`, then retry",
			command, err,
		)
	}
	readiness.Agents = live
	return readiness, nil
}
