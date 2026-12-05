package agent

import (
	"errors"
	"os/exec"
	"testing"
)

func TestCheckRexStatusSupport(t *testing.T) {
	const bin = "/fake/claude"
	runErr := errors.New("boom")
	exitErr := &exec.ExitError{Stderr: []byte("unknown option --version\n")}

	tests := []struct {
		name       string
		agent      string
		out        string
		runErr     error
		wantErr    string
		wantCalled bool
	}{
		{
			name:       "below floor",
			agent:      "claude",
			out:        "2.1.319 (Claude Code)\n",
			wantErr:    `claude 2.1.319 at /fake/claude is older than 2.1.329, the oldest version verified to report agent status to Rex (OSC 7501); run "claude update" and retry`,
			wantCalled: true,
		},
		{name: "at floor", agent: "claude", out: "2.1.329 (Claude Code)\n", wantCalled: true},
		{name: "above floor", agent: "claude", out: "2.1.337 (Claude Code)\n", wantCalled: true},
		{name: "numeric not lexical", agent: "claude", out: "2.1.1000 (Claude Code)\n", wantCalled: true},
		{name: "newer major", agent: "claude", out: "3.0.0\n", wantCalled: true},
		{
			name:       "older minor",
			agent:      "claude",
			out:        "2.0.999\n",
			wantErr:    `claude 2.0.999 at /fake/claude is older than 2.1.329, the oldest version verified to report agent status to Rex (OSC 7501); run "claude update" and retry`,
			wantCalled: true,
		},
		{
			name:       "runner fails",
			agent:      "claude",
			runErr:     runErr,
			wantErr:    "check claude version for Rex status: run /fake/claude --version: boom",
			wantCalled: true,
		},
		{
			name:       "runner exits non-zero",
			agent:      "claude",
			runErr:     exitErr,
			wantErr:    "check claude version for Rex status: run /fake/claude --version: " + exitErr.Error() + ": unknown option --version",
			wantCalled: true,
		},
		{
			name:       "garbage output",
			agent:      "claude",
			out:        "garbage",
			wantErr:    `check claude version for Rex status: parse "garbage" from /fake/claude --version: version "garbage" is not major.minor.patch`,
			wantCalled: true,
		},
		{
			name:       "two-part version",
			agent:      "claude",
			out:        "2.1",
			wantErr:    `check claude version for Rex status: parse "2.1" from /fake/claude --version: version "2.1" is not major.minor.patch`,
			wantCalled: true,
		},
		{name: "codex skipped", agent: "codex"},
		{name: "copilot skipped", agent: "copilot"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := Get(tt.agent)
			if err != nil {
				t.Fatalf("Get(%q): %v", tt.agent, err)
			}
			called := false
			run := func(gotBin string) ([]byte, error) {
				called = true
				if gotBin != bin {
					t.Errorf("runner bin = %q, want %q", gotBin, bin)
				}
				return []byte(tt.out), tt.runErr
			}

			err = checkRexStatusSupport(a, bin, run)

			if called != tt.wantCalled {
				t.Errorf("runner called = %v, want %v", called, tt.wantCalled)
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("err = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Errorf("err = %q, want %q", err.Error(), tt.wantErr)
			}
			if tt.runErr != nil && !errors.Is(err, tt.runErr) {
				t.Errorf("errors.Is(err, %v) = false", tt.runErr)
			}
		})
	}
}
