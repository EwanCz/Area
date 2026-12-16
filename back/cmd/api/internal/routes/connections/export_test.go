package connections

import (
	"testing"
	"time"
)

// SetListBudget sets listBudget to d until t ends; the tests that call it do
// not run in parallel with those that wait for it.
func SetListBudget(t testing.TB, d time.Duration) {
	old := listBudget
	listBudget = d
	t.Cleanup(func() { listBudget = old })
}
