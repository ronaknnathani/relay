package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ronaknnathani/relay/internal/mux"
)

// ExitCommand is the text that ends an interactive agent session. It is a slash
// command the agent itself interprets, not a signal, so the agent shuts down the
// way a person ending a session would.
const ExitCommand = "/exit"

// ExitAgent ends one exact agent session and confirms it is gone.
//
// It is deliberately not PromptAgent. A prompt succeeds when the agent starts a
// new turn; an exit succeeds when the agent is no longer a recognized agent
// session at all. Confirming an exit by watching for a turn would report success
// for an agent that merely echoed the command and kept running.
//
// The delivery path is the same one prompts use, because it is the one that
// works: Herdr stages the text and runs its own delayed submit, and if this
// exact session is still idle with nothing submitted afterwards, Relay presses
// Enter through Herdr's terminal-session control stream. Focus is never taken.
//
// An exit that cannot be confirmed returns ErrExitUncertain, and the caller must
// leave the tab, project, and worktree exactly as they are: a session that is
// still running has this command staged in its composer, and closing its pane or
// discarding its worktree would destroy live work.
func (c *Client) ExitAgent(identity mux.SessionIdentity) (mux.ExitResult, error) {
	if identity.PaneID == "" {
		return mux.ExitResult{}, errors.New("exit Herdr agent: no pane was named")
	}
	before, found, err := c.sessionByIdentity(identity)
	if err != nil {
		return mux.ExitResult{}, fmt.Errorf("exit Herdr agent %s: %w", identity, err)
	}
	if !found {
		return c.exitResult(identity, mux.ExitedAlready)
	}
	switch before.Status {
	case mux.StatusIdle, mux.StatusDone:
	default:
		return mux.ExitResult{}, fmt.Errorf(
			"%w: agent %s is %s, want idle or done", mux.ErrAgentBusy, identity, before.Status,
		)
	}

	err = c.runJSON(&struct{}{}, "agent", "prompt", identity.PaneID, ExitCommand)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command ended before delivery could be confirmed: %w",
			mux.ErrExitUncertain, identity, err,
		)
	}
	if err != nil && !strings.Contains(err.Error(), "agent_prompt_stalled") {
		return mux.ExitResult{}, fmt.Errorf("exit Herdr agent %s: %w", identity, err)
	}

	gone, current, waitErr := c.awaitSessionExit(identity, c.promptSubmitGrace)
	if waitErr != nil {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command may be staged, then agent state could not be read: %w",
			mux.ErrExitUncertain, identity, waitErr,
		)
	}
	if gone {
		return c.exitResult(identity, mux.ExitedNow)
	}
	if !promptStillStaged(before, current) {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: state moved from %s/%d to %s/%d without the session ending; "+
				"terminal fallback was not attempted",
			mux.ErrExitUncertain, identity,
			before.Status, before.StateChangeSeq, current.Status, current.StateChangeSeq,
		)
	}
	size, err := c.paneSize(identity.PaneID)
	if err != nil {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command may be staged, then pane dimensions could not be read: %w",
			mux.ErrExitUncertain, identity, err,
		)
	}
	if submitErr := c.sendTerminalInput(identity.PaneID, size, []byte{'\r'}); submitErr != nil {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command was staged, then Enter failed: %w",
			mux.ErrExitUncertain, identity, submitErr,
		)
	}
	gone, current, waitErr = c.awaitSessionExit(identity, c.promptTimeout)
	if waitErr != nil {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command was staged and Enter was sent, then agent state could "+
				"not be read: %w",
			mux.ErrExitUncertain, identity, waitErr,
		)
	}
	if !gone {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the exit command was staged and terminal-targeted Enter was sent, but the "+
				"session is still %s after %s; focus the pane and finish the exit by hand",
			mux.ErrExitUncertain, identity, current.Status, c.promptTimeout,
		)
	}
	return c.exitResult(identity, mux.ExitedNow)
}

// exitResult reports whether the recorded ids are now free. A replacement that
// took the pane over means the exit succeeded and the ids must not be closed.
func (c *Client) exitResult(identity mux.SessionIdentity, outcome mux.ExitOutcome) (mux.ExitResult, error) {
	agents, err := c.Agents()
	if err != nil {
		return mux.ExitResult{}, fmt.Errorf(
			"%w for agent %s: the session ended, then Herdr could not be re-read to confirm its pane is "+
				"free: %w",
			mux.ErrExitUncertain, identity, err,
		)
	}
	if replacement, occupied := mux.PaneOccupant(agents, identity); occupied {
		return mux.ExitResult{Outcome: mux.ExitedReplaced, Replacement: replacement}, nil
	}
	return mux.ExitResult{Outcome: outcome, PaneGone: true}, nil
}

// awaitSessionExit polls until the exact session is no longer a recognized
// agent. It returns the last observation of the session while it is still there,
// so the caller can decide whether a staged command needs an Enter.
func (c *Client) awaitSessionExit(identity mux.SessionIdentity, timeout time.Duration) (bool, mux.Agent, error) {
	deadline := time.Now().Add(timeout)
	var last mux.Agent
	for {
		current, found, err := c.sessionByIdentity(identity)
		if err != nil {
			if !time.Now().Before(deadline) {
				return false, last, err
			}
			c.sleep(c.promptPollInterval)
			continue
		}
		if !found {
			return true, last, nil
		}
		last = current
		if !time.Now().Before(deadline) {
			return false, last, nil
		}
		c.sleep(c.promptPollInterval)
	}
}

func (c *Client) sessionByIdentity(identity mux.SessionIdentity) (mux.Agent, bool, error) {
	agents, err := c.Agents()
	if err != nil {
		return mux.Agent{}, false, err
	}
	agent, found := mux.FindSession(agents, identity)
	return agent, found, nil
}
