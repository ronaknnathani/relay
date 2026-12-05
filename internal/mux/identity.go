package mux

import (
	"errors"
	"strings"
)

// ErrExitUncertain means Relay could not confirm that the exact target session
// ended. Nothing may be closed or archived on an uncertain exit: the session may
// still be running with a staged command in its composer.
var ErrExitUncertain = errors.New("herdr agent exit is unconfirmed")

// ErrAgentBusy means the target agent is working or blocked. A busy agent is
// never interrupted; the caller retries later.
var ErrAgentBusy = errors.New("herdr agent is busy")

// SessionIdentity names one exact live agent session. Herdr reuses pane and tab
// ids, so identity is all of them together with the terminal and the agent's own
// native session id: a later session that happens to land on the same pane is a
// different session and must never be mistaken for this one.
type SessionIdentity struct {
	PaneID          string
	TabID           string
	WorkspaceID     string
	TerminalID      string
	NativeSessionID string
}

// Identity returns the exact identity of one observed agent.
func (a Agent) Identity() SessionIdentity {
	return SessionIdentity{
		PaneID:          a.PaneID,
		TabID:           a.TabID,
		WorkspaceID:     a.WorkspaceID,
		TerminalID:      a.TerminalID,
		NativeSessionID: a.NativeSessionID,
	}
}

// Matches reports whether agent is this exact session. Every field must agree,
// including the empty ones: an observation that gained a native session id the
// recorded identity never had is a different session.
func (i SessionIdentity) Matches(agent Agent) bool {
	return i.PaneID != "" && i == agent.Identity()
}

// String renders an identity for an operator-facing message.
func (i SessionIdentity) String() string {
	parts := []string{"pane " + i.PaneID}
	if i.TabID != "" {
		parts = append(parts, "tab "+i.TabID)
	}
	if i.TerminalID != "" {
		parts = append(parts, "terminal "+i.TerminalID)
	}
	if i.NativeSessionID != "" {
		parts = append(parts, "session "+i.NativeSessionID)
	}
	return strings.Join(parts, ", ")
}

// FindSession returns the live agent that is this exact session.
func FindSession(agents []Agent, identity SessionIdentity) (Agent, bool) {
	for _, agent := range agents {
		if identity.Matches(agent) {
			return agent, true
		}
	}
	return Agent{}, false
}

// PaneOccupant returns any live agent currently running in a pane or tab,
// whichever the identity records. It is how a caller sees that a replacement
// session took over ids the original session used to hold.
func PaneOccupant(agents []Agent, identity SessionIdentity) (Agent, bool) {
	for _, agent := range agents {
		if identity.PaneID != "" && agent.PaneID == identity.PaneID {
			return agent, true
		}
		if identity.TabID != "" && agent.TabID == identity.TabID {
			return agent, true
		}
	}
	return Agent{}, false
}

// ExitOutcome names how an exit attempt finished.
type ExitOutcome string

// Exit outcomes.
const (
	// ExitedNow means the exact target session ended during this call.
	ExitedNow ExitOutcome = "exited"
	// ExitedAlready means the exact target session was already gone.
	ExitedAlready ExitOutcome = "already-exited"
	// ExitedReplaced means the target session ended, but another agent now
	// holds its pane or tab. The exit succeeded; closing its ids would take
	// down somebody else's session, so the caller must not close them.
	ExitedReplaced ExitOutcome = "replaced"
)

// ExitResult reports one exit attempt.
type ExitResult struct {
	Outcome ExitOutcome
	// PaneGone reports that no agent occupies the recorded pane or tab, so the
	// recorded ids are safe to close.
	PaneGone bool
	// Replacement is the agent that took over the recorded ids, when one did.
	Replacement Agent
}
