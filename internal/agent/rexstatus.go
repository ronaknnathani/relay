package agent

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// claudeRexStatusFloor is the oldest Claude Code proven to emit OSC 7501: 2.1.319 never calls
// programStatus.show and reports nothing under Rex, while 2.1.329 does.
var claudeRexStatusFloor = [3]int{2, 1, 329}

// CheckRexStatusSupport returns an error when the agent binary at bin is too old to report
// its status to Rex natively (OSC 7501, read by Rex as the block's program_status).
// Only Claude Code has a known floor; every other agent returns nil without running bin.
func CheckRexStatusSupport(a Agent, bin string) error {
	return checkRexStatusSupport(a, bin, runVersion)
}

func checkRexStatusSupport(a Agent, bin string, run func(bin string) ([]byte, error)) error {
	if a.Name() != "claude" {
		return nil
	}
	out, err := run(bin)
	if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
		return fmt.Errorf("check claude version for Rex status: run %s --version: %w: %s", bin, err, strings.TrimSpace(string(exitErr.Stderr)))
	}
	if err != nil {
		return fmt.Errorf("check claude version for Rex status: run %s --version: %w", bin, err)
	}
	installed, err := parseVersion(string(out))
	if err != nil {
		return fmt.Errorf("check claude version for Rex status: parse %q from %s --version: %w", out, bin, err)
	}
	if slices.Compare(installed[:], claudeRexStatusFloor[:]) < 0 {
		return fmt.Errorf("claude %d.%d.%d at %s is older than %d.%d.%d, the oldest version verified to report agent status to Rex (OSC 7501); run \"claude update\" and retry",
			installed[0], installed[1], installed[2], bin, claudeRexStatusFloor[0], claudeRexStatusFloor[1], claudeRexStatusFloor[2])
	}
	return nil
}

func runVersion(bin string) ([]byte, error) {
	return exec.Command(bin, "--version").Output()
}

// parseVersion reads the leading major.minor.patch field of a --version line
// such as "2.1.337 (Claude Code)".
func parseVersion(s string) ([3]int, error) {
	var v [3]int
	var field string
	if fields := strings.Fields(s); len(fields) > 0 {
		field = fields[0]
	}
	parts := strings.Split(field, ".")
	if len(parts) != len(v) {
		return v, fmt.Errorf("version %q is not major.minor.patch", field)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, fmt.Errorf("version %q is not major.minor.patch: %w", field, err)
		}
		if n < 0 {
			return v, fmt.Errorf("version %q has a negative component", field)
		}
		v[i] = n
	}
	return v, nil
}
