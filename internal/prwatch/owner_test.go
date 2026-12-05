package prwatch

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ronaknnathani/relay/internal/mux"
)

// fakeOwnerClient answers agent lookups from a fixed list and records prompts.
// It is mutex-guarded because a running watcher calls it from its own
// goroutine while the test inspects and reconfigures it.
type fakeOwnerClient struct {
	mu        sync.Mutex
	agents    []mux.Agent
	agentsErr error
	promptErr error
	prompts   []string
	targets   []string
}

func (f *fakeOwnerClient) Agents() ([]mux.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.agentsErr != nil {
		return nil, f.agentsErr
	}
	return f.agents, nil
}

func (f *fakeOwnerClient) PromptAgent(target, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.targets = append(f.targets, target)
	f.prompts = append(f.prompts, text)
	return f.promptErr
}

func (f *fakeOwnerClient) setAgents(agents []mux.Agent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agents = agents
}

// promptCount reports how many prompts the watcher has delivered so far.
func (f *fakeOwnerClient) promptCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.prompts)
}

// promptTexts copies the delivered prompts for inspection.
func (f *fakeOwnerClient) promptTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.prompts...)
}

func liveAgent(title, pane string, status mux.Status) mux.Agent {
	return mux.Agent{TerminalTitle: title, PaneID: pane, Status: status, StateChangeSeq: 1}
}

func TestOwnerSlugRouting(t *testing.T) {
	for _, test := range []struct {
		name    string
		mode    Mode
		project string
		owner   string
		want    string
		wantErr bool
	}{
		{name: "standalone defaults to the project", mode: ModeStandalone, project: "demo", want: "demo"},
		{name: "managed owns the project worker", mode: ModeManaged, project: "demo", want: "demo"},
		{name: "managed rejects a tech lead owner", mode: ModeManaged, project: "demo", owner: "program-tl", wantErr: true},
		{name: "stack requires an owner", mode: ModeStack, project: "demo", wantErr: true},
		{name: "stack names the orchestrator", mode: ModeStack, project: "demo", owner: "stack-run", want: "stack-run"},
		{name: "invalid owner", mode: ModeStack, project: "demo", owner: "../escape", wantErr: true},
		{name: "invalid project", mode: ModeStandalone, project: "../escape", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := OwnerSlug(test.mode, test.project, test.owner)
			if test.wantErr {
				if err == nil {
					t.Fatalf("OwnerSlug = %q, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("OwnerSlug: %v", err)
			}
			if got != test.want {
				t.Errorf("OwnerSlug = %q, want %q", got, test.want)
			}
		})
	}
}

func TestFindLiveProjectOwnerMatchesExactIdentities(t *testing.T) {
	agents := []mux.Agent{
		liveAgent("relay:foo-bar", "pane-other", mux.StatusIdle),
		liveAgent("relay:foo - deliver-pr", "pane-owner", mux.StatusIdle),
	}
	owner, err := mux.FindLiveProjectOwner(agents, "foo")
	if err != nil {
		t.Fatalf("FindLiveProjectOwner: %v", err)
	}
	if owner.PaneID != "pane-owner" {
		t.Errorf("owner pane = %q, want pane-owner", owner.PaneID)
	}

	if _, err := mux.FindLiveProjectOwner(agents, "missing"); !errors.Is(err, mux.ErrNoLiveProjectOwner) {
		t.Errorf("missing owner = %v, want ErrNoLiveProjectOwner", err)
	}

	duplicated := append(append([]mux.Agent{}, agents...),
		liveAgent("relay:foo", "pane-duplicate", mux.StatusIdle))
	_, err = mux.FindLiveProjectOwner(duplicated, "foo")
	var duplicate *mux.DuplicateProjectOwnerError
	if !errors.As(err, &duplicate) {
		t.Fatalf("duplicate owner = %v, want *DuplicateProjectOwnerError", err)
	}
	if len(duplicate.PaneIDs) != 2 {
		t.Errorf("duplicate panes = %v, want both", duplicate.PaneIDs)
	}
}

func TestWakePromptsTheExactOwnerPane(t *testing.T) {
	client := &fakeOwnerClient{agents: []mux.Agent{
		liveAgent("relay:other", "pane-other", mux.StatusIdle),
		liveAgent("relay:demo", "pane-demo", mux.StatusIdle),
	}}
	fingerprint := Fingerprint([]Item{{Key: "comment:1:t0"}})

	outcome := Wake(client, "demo", "demo", fingerprint)
	if outcome.Kind != WakeDelivered || outcome.PaneID != "pane-demo" {
		t.Fatalf("outcome = %+v, want a delivered wake on pane-demo", outcome)
	}
	if len(client.targets) != 1 || client.targets[0] != "pane-demo" {
		t.Fatalf("prompt targets = %v, want only pane-demo", client.targets)
	}
	want := fmt.Sprintf("Run pr-monitor once for project demo using watcher fingerprint %s.", fingerprint)
	if client.prompts[0] != want {
		t.Errorf("prompt = %q, want %q", client.prompts[0], want)
	}
}

func TestWakeWakesTheStackOrchestratorNotTheProject(t *testing.T) {
	client := &fakeOwnerClient{agents: []mux.Agent{
		liveAgent("relay:demo", "pane-demo", mux.StatusIdle),
		liveAgent("relay:stack-run", "pane-stack", mux.StatusIdle),
	}}
	outcome := Wake(client, "stack-run", "demo", Fingerprint([]Item{{Key: "stack-front-merged:1:head"}}))
	if outcome.Kind != WakeDelivered || outcome.PaneID != "pane-stack" {
		t.Fatalf("outcome = %+v, want the orchestrator pane", outcome)
	}
	if !strings.Contains(client.prompts[0], "project demo") {
		t.Errorf("prompt = %q, want the front project named", client.prompts[0])
	}
}

func TestWakeReportsMissingDuplicateAndBusyOwners(t *testing.T) {
	fingerprint := Fingerprint([]Item{{Key: "comment:1:t0"}})

	missing := Wake(&fakeOwnerClient{}, "demo", "demo", fingerprint)
	if missing.Kind != WakeOwnerMissing || missing.Delivered() {
		t.Errorf("missing outcome = %+v, want owner-missing", missing)
	}

	duplicated := Wake(&fakeOwnerClient{agents: []mux.Agent{
		liveAgent("relay:demo", "pane-a", mux.StatusIdle),
		liveAgent("relay:demo", "pane-b", mux.StatusIdle),
	}}, "demo", "demo", fingerprint)
	if duplicated.Kind != WakeOwnerDuplicated || len(duplicated.Panes) != 2 {
		t.Errorf("duplicate outcome = %+v, want owner-duplicated with both panes", duplicated)
	}

	busyClient := &fakeOwnerClient{agents: []mux.Agent{
		liveAgent("relay:demo", "pane-demo", mux.StatusWorking),
	}}
	busy := Wake(busyClient, "demo", "demo", fingerprint)
	if busy.Kind != WakeOwnerBusy || busy.Status != mux.StatusWorking {
		t.Errorf("busy outcome = %+v, want owner-busy", busy)
	}
	if len(busyClient.prompts) != 0 {
		t.Error("a busy owner was prompted anyway")
	}
}

func TestWakeReportsFailedAndUncertainDelivery(t *testing.T) {
	fingerprint := Fingerprint([]Item{{Key: "comment:1:t0"}})
	agents := []mux.Agent{liveAgent("relay:demo", "pane-demo", mux.StatusIdle)}

	failed := Wake(&fakeOwnerClient{agents: agents, promptErr: errors.New("pane vanished")},
		"demo", "demo", fingerprint)
	if failed.Kind != WakeFailed || !strings.Contains(failed.Error, "pane vanished") {
		t.Errorf("failed outcome = %+v, want the prompt failure", failed)
	}

	uncertain := Wake(&fakeOwnerClient{
		agents:    agents,
		promptErr: fmt.Errorf("%w: staged", mux.ErrPromptDeliveryUncertain),
	}, "demo", "demo", fingerprint)
	if uncertain.Kind != WakeUncertain {
		t.Errorf("uncertain outcome = %+v, want uncertain", uncertain)
	}

	listFailed := Wake(&fakeOwnerClient{agentsErr: errors.New("herdr is down")}, "demo", "demo", fingerprint)
	if listFailed.Kind != WakeFailed || !strings.Contains(listFailed.Error, "herdr is down") {
		t.Errorf("agent list failure = %+v, want a failed wake", listFailed)
	}
}
