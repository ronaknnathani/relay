// Package mux is the backend-neutral vocabulary and client interface Relay's
// managed sessions use to talk to a terminal multiplexer.
package mux

import "errors"

// Client is the multiplexer surface Relay's managed sessions use.
type Client interface {
	// Agents lists live agents recognized by the multiplexer.
	Agents() ([]Agent, error)
	// Tabs lists tabs in one workspace.
	Tabs(workspaceID string) ([]TabInfo, error)
	// Panes lists panes in one workspace.
	Panes(workspaceID string) ([]Pane, error)
	// CreateTab creates an unfocused tab in workspace.
	CreateTab(workspaceID, cwd, label string) (Tab, error)
	// CloseTab closes one tab.
	CloseTab(tabID string) error
	// ClosePane closes one pane.
	ClosePane(paneID string) error
	// RunPane submits command to an interactive shell pane.
	RunPane(paneID, command string) error
	// RenameAgent assigns name to the live agent targeted by target.
	RenameAgent(target, name string) error
	// PromptAgent submits text to an idle target and confirms a new turn
	// started. It returns ErrPromptDeliveryUncertain when delivery cannot be
	// confirmed.
	PromptAgent(target, text string) error
	// ExitAgent ends one exact agent session and confirms it is gone.
	ExitAgent(identity SessionIdentity) (ExitResult, error)
	// FocusAgent focuses the agent targeted by target.
	FocusAgent(target string) error
	// ShowNotification shows a notification to the operator.
	ShowNotification(title, body string) error
}

// ErrPromptDeliveryUncertain means Herdr staged a prompt but Relay could not
// confirm or submit it. Callers must not retry automatically because doing so
// may append duplicate text to the agent's input buffer.
var ErrPromptDeliveryUncertain = errors.New("herdr prompt delivery is uncertain")

// Tab contains the identifiers returned when Herdr creates a tab.
type Tab struct {
	ID          string
	RootPaneID  string
	WorkspaceID string
	TerminalID  string
}

// TabInfo is the subset of an existing Herdr tab Relay uses for reuse.
type TabInfo struct {
	ID          string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	PaneCount   int    `json:"pane_count"`
	Status      Status `json:"agent_status"`
}

// Pane is the subset of an existing Herdr pane Relay uses for tab reuse.
type Pane struct {
	ID            string `json:"pane_id"`
	TabID         string `json:"tab_id"`
	WorkspaceID   string `json:"workspace_id"`
	TerminalID    string `json:"terminal_id"`
	Status        Status `json:"agent_status"`
	CWD           string `json:"cwd"`
	ForegroundCWD string `json:"foreground_cwd"`
}

// Status is Herdr's observed agent liveness state.
type Status string

// Herdr agent statuses.
const (
	StatusIdle    Status = "idle"
	StatusWorking Status = "working"
	StatusBlocked Status = "blocked"
	StatusDone    Status = "done"
	StatusUnknown Status = "unknown"
)

// Agent is the subset of live Herdr agent state Relay uses.
type Agent struct {
	Status         Status
	StateChangeSeq int64
	PaneID         string
	TabID          string
	WorkspaceID    string
	// TerminalID names the terminal hosting the agent. Herdr reuses pane and
	// tab ids, so it is part of what makes one live session identifiable.
	TerminalID      string
	TerminalTitle   string
	CWD             string
	ForegroundCWD   string
	NativeSessionID string
}
