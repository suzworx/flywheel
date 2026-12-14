package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// deliverFake returns a deliverRun stand-in that records the options it was
// called with in got and returns err.
func deliverFake(err error, got *flywheel.DeliverOptions) func(string, string, flywheel.DeliverOptions) (flywheel.DeliverResult, error) {
	return func(_, goal string, o flywheel.DeliverOptions) (flywheel.DeliverResult, error) {
		*got = o
		return flywheel.DeliverResult{Goal: goal, PR: 7}, err
	}
}

// deliverWith swaps deliverRun for fake until the test ends.
func deliverWith(t *testing.T, fake func(string, string, flywheel.DeliverOptions) (flywheel.DeliverResult, error)) {
	t.Helper()
	prev := deliverRun
	deliverRun = fake
	t.Cleanup(func() { deliverRun = prev })
}

// TestDeliverExitCodes (not parallel: it swaps the deliverRun seam): each
// sentinel the run returns maps to its exit code, success is 0, and any other
// error is 1; every non-zero exit prints "flywheel deliver: " on stderr.
func TestDeliverExitCodes(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want int
	}{
		{"delivered", nil, 0},
		{"ci", fmt.Errorf("PR #7: %w", flywheel.ErrDeliverCI), 3},
		{"deploy", fmt.Errorf("deploy: %w", flywheel.ErrDeliverDeploy), 4},
		{"smoke", fmt.Errorf("smoke: %w", flywheel.ErrDeliverCheck), 5},
		{"other", errors.New("unknown goal \"G9\""), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got flywheel.DeliverOptions
			deliverWith(t, deliverFake(c.err, &got))
			var stdout, stderr bytes.Buffer
			if code := deliverMain([]string{"G1", "--branch", "fw/x"}, &stdout, &stderr); code != c.want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, c.want, stderr.String())
			}
			if c.want != 0 && !strings.HasPrefix(stderr.String(), "flywheel deliver: ") {
				t.Errorf("stderr = %q, want a %q line", stderr.String(), "flywheel deliver: ")
			}
		})
	}
}

// TestDeliverUsageExits (not parallel: it swaps the deliverRun seam): no goal
// and two goals are usage errors, exit 2, and the run is never reached.
func TestDeliverUsageExits(t *testing.T) {
	deliverWith(t, func(string, string, flywheel.DeliverOptions) (flywheel.DeliverResult, error) {
		t.Fatal("deliverRun reached on a usage error")
		return flywheel.DeliverResult{}, nil
	})
	for _, args := range [][]string{
		{"--branch", "fw/x"},
		{"G1", "G2", "--branch", "fw/x"},
	} {
		var stdout, stderr bytes.Buffer
		if code := deliverMain(args, &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit = %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "usage: flywheel deliver <goal>") {
			t.Errorf("%v: stderr %q lacks the usage line", args, stderr.String())
		}
	}
}

// TestDeliverJSONAndOptions (not parallel: it swaps the deliverRun seam): the
// --branch and --title flags reach the run's options, --json prints an indented
// JSON object with the goal on stdout and turns progress off.
func TestDeliverJSONAndOptions(t *testing.T) {
	var got flywheel.DeliverOptions
	deliverWith(t, deliverFake(nil, &got))
	var stdout, stderr bytes.Buffer
	code := deliverMain([]string{"G1", "--branch", "fw/x", "--title", "Ship G1", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if got.Branch != "fw/x" || got.Title != "Ship G1" {
		t.Errorf("options Branch=%q Title=%q, want fw/x and Ship G1", got.Branch, got.Title)
	}
	if got.Progress != nil {
		t.Errorf("Progress set under --json, want nil")
	}
	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout is not JSON: %v: %q", err, stdout.String())
	}
	if res["goal"] != "G1" {
		t.Errorf("goal = %v, want G1", res["goal"])
	}
}
