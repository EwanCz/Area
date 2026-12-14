package workflows

import (
	"testing"
	"time"
)

// SetWatchBudget sets watchBudget to d until t ends; the tests that call it
// do not run in parallel with those that wait for it.
func SetWatchBudget(t testing.TB, d time.Duration) {
	old := watchBudget
	watchBudget = d
	t.Cleanup(func() { watchBudget = old })
}
