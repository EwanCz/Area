// Package maintest runs the main function of a command as a child process, so
// a test can check its exit code and its output. Only tests import it.
//
// A command's test file calls Run from TestMain; the test binary then starts
// itself with MAINTEST_RUN_MAIN=1 and that child runs main instead of the tests.
package maintest

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	envRunMain = "MAINTEST_RUN_MAIN"

	// timeout bounds each wait on the child: for it to exit, or to print its
	// ready line. A child that is still running after it is killed.
	timeout = 5 * time.Second

	pollEvery = 20 * time.Millisecond
)

// Result is what a run of main left behind.
type Result struct {
	// Output is everything main wrote on its standard output and error.
	Output string
	// ExitCode is the exit status of the process.
	ExitCode int
}

// Run is called by TestMain: in the child it runs mainFunc, otherwise the tests.
func Run(m *testing.M, mainFunc func()) {
	if os.Getenv(envRunMain) == "1" {
		mainFunc()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// Exit runs main with the given environment (KEY=value) and waits for it to
// exit by itself. A child still running after the timeout fails the test.
func Exit(t testing.TB, env ...string) Result {
	t.Helper()
	c := start(t, env)
	select {
	case err := <-c.done:
		return c.result(t, err)
	case <-time.After(timeout):
		t.Fatalf("main still running after %s, output:\n%s", timeout, c.out.String())
		return Result{}
	}
}

// StartThenStop runs main, waits until its output contains ready, sends it
// SIGTERM and waits for it to exit. A child that exits before printing ready
// fails the test.
func StartThenStop(t testing.TB, ready string, env ...string) Result {
	t.Helper()
	c := startUntil(t, ready, env)
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("sending SIGTERM: %v", err)
	}
	select {
	case err := <-c.done:
		return c.result(t, err)
	case <-time.After(timeout):
		t.Fatalf("main still running %s after SIGTERM, output:\n%s", timeout, c.out.String())
		return Result{}
	}
}

// StartThenKill runs main, waits until its output contains ready, then kills it
// with SIGKILL, which leaves it no chance to clean up, and waits until it is gone.
func StartThenKill(t testing.TB, ready string, env ...string) {
	t.Helper()
	c := startUntil(t, ready, env)
	if err := c.cmd.Process.Kill(); err != nil {
		t.Fatalf("killing main: %v", err)
	}
	select {
	case err := <-c.done:
		// -1 is a process ended by a signal, not one that exited by itself.
		if res := c.result(t, err); res.ExitCode != -1 {
			t.Fatalf("main exited with %d before it was killed, output:\n%s", res.ExitCode, res.Output)
		}
	case <-time.After(timeout):
		t.Fatalf("main still running %s after SIGKILL", timeout)
	}
}

// startUntil runs main and waits until its output contains ready.
func startUntil(t testing.TB, ready string, env []string) *child {
	t.Helper()
	c := start(t, env)
	deadline := time.After(timeout)
	for !strings.Contains(c.out.String(), ready) {
		select {
		case err := <-c.done:
			t.Fatalf("main exited (%v) before printing %q, output:\n%s", err, ready, c.out.String())
		case <-deadline:
			t.Fatalf("main did not print %q within %s, output:\n%s", ready, timeout, c.out.String())
		case <-time.After(pollEvery):
		}
	}
	return c
}

type child struct {
	cmd  *exec.Cmd
	out  *SyncBuffer
	done chan error
}

func start(t testing.TB, env []string) *child {
	t.Helper()
	c := &child{out: &SyncBuffer{}, done: make(chan error, 1)}
	c.cmd = exec.Command(os.Args[0])
	// The variables of the developer's shell must not leak into a test that
	// checks what happens without them.
	c.cmd.Env = append(without(os.Environ(), "DATABASE_URL", "API_ADDR", "TOKEN_ENCRYPTION_KEY",
		"WORKER_JOB_TIMEOUT", "WORKER_RESCUE_AFTER", "WORKER_CONCURRENCY", "EVENT_RETENTION"), envRunMain+"=1")
	c.cmd.Env = append(c.cmd.Env, env...)
	c.cmd.Stdout, c.cmd.Stderr = c.out, c.out
	if err := c.cmd.Start(); err != nil {
		t.Fatalf("starting main: %v", err)
	}
	go func() { c.done <- c.cmd.Wait() }()
	t.Cleanup(func() { _ = c.cmd.Process.Kill() })
	return c
}

func (c *child) result(t testing.TB, err error) Result {
	t.Helper()
	res := Result{Output: c.out.String()}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		res.ExitCode = exitErr.ExitCode()
	default:
		t.Fatalf("waiting for main: %v", err)
	}
	return res
}

// without returns env minus the variables named in keys.
func without(env []string, keys ...string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		drop := false
		for _, k := range keys {
			if strings.HasPrefix(kv, k+"=") {
				drop = true
			}
		}
		if !drop {
			kept = append(kept, kv)
		}
	}
	return kept
}

// SyncBuffer is an output a test can read while another goroutine or a child
// process still writes it.
type SyncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *SyncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *SyncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
