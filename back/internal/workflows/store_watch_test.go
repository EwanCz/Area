package workflows_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// repo is what a trigger of the service "fake" watches: the resource id, in
// the subscription "inst-1".
func repo(id string) *workflows.Source {
	return &workflows.Source{Service: "fake", Watch: node.Watch{Subscription: "inst-1", Resource: id}}
}

// watching returns the names of the enabled workflows of type fake.opened
// that watch the resource id of the service "fake".
func watching(t *testing.T, store *workflows.Store, service, id string) []string {
	t.Helper()
	list, err := store.Watching(t.Context(), service, id, "fake.opened")
	if err != nil {
		t.Fatal(err)
	}
	return names(list)
}

func enable(t *testing.T, store *workflows.Store, w workflows.Workflow, src *workflows.Source) workflows.Workflow {
	t.Helper()
	got, err := store.Enable(t.Context(), w, src)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEnableRecordsWhatTheWorkflowWatchesAndDisableRemovesIt(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	w := create(t, store, ids[0], "mine")
	if got := watching(t, store, "fake", "7"); len(got) != 0 {
		t.Fatalf("before Enable, Watching = %v, want none", got)
	}

	got := enable(t, store, w, repo("7"))
	read, _ := store.Get(t.Context(), w.UserID, w.ID)
	if !got.Enabled || !read.Enabled || got.Name != "mine" || !got.UpdatedAt.After(w.UpdatedAt) {
		t.Errorf("Enable returned %+v, read back enabled %v; want enabled, a later update than %v", got, read.Enabled, w.UpdatedAt)
	}
	if got := watching(t, store, "fake", "7"); !reflect.DeepEqual(got, []string{"mine"}) {
		t.Errorf("Watching = %v, want [mine]", got)
	}

	got, err := store.Disable(t.Context(), w.UserID, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	read, _ = store.Get(t.Context(), w.UserID, w.ID)
	if got.Enabled || read.Enabled {
		t.Errorf("Disable returned enabled %v, read back %v; want false", got.Enabled, read.Enabled)
	}
	if got := watching(t, store, "fake", "7"); len(got) != 0 {
		t.Errorf("after Disable, Watching = %v, want none", got)
	}
	if n := countWatches(t, db, w.ID); n != 0 {
		t.Errorf("after Disable, %d rows of workflow_watches, want 0", n)
	}
}

// An empty resource, compared without the subscription, would match the
// watches of every subscription of the service.
func TestWatchingAnEmptyResourceFindsNone(t *testing.T) {
	t.Parallel()
	store, _, ids := storeAndDB(t, "bob")
	// Two empty watches in two subscriptions, as a faulty connector could record.
	enable(t, store, create(t, store, ids[0], "inst-1"), &workflows.Source{Service: "fake", Watch: node.Watch{Subscription: "inst-1"}})
	enable(t, store, create(t, store, ids[0], "inst-2"), &workflows.Source{Service: "fake", Watch: node.Watch{Subscription: "inst-2"}})

	if got := watching(t, store, "fake", ""); len(got) != 0 {
		t.Errorf("Watching(fake, \"\") = %v, want none", got)
	}
}

func TestWatchingFindsEveryWorkflowOfTheResourceAndNoOther(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "bob", "eve")
	bob, eve := ids[0], ids[1]
	enable(t, store, create(t, store, bob, "bob's"), repo("7"))
	enable(t, store, create(t, store, eve, "eve's"), repo("7"))
	// Reinstalled App: another subscription, the same resource.
	enable(t, store, create(t, store, eve, "reinstalled"), &workflows.Source{Service: "fake", Watch: node.Watch{Subscription: "inst-2", Resource: "7"}})
	enable(t, store, create(t, store, bob, "other resource"), repo("8"))
	enable(t, store, create(t, store, bob, "other service"), &workflows.Source{Service: "vault", Watch: node.Watch{Subscription: "inst-1", Resource: "7"}})
	enable(t, store, create(t, store, bob, "watches nothing"), nil)
	create(t, store, bob, "never enabled")
	// A row left to a disabled workflow is never found.
	stale := create(t, store, bob, "stale")
	db.Exec("INSERT INTO workflow_watches (workflow_id, service, subscription, resource) VALUES (?, 'fake', 'inst-1', '7')", stale.ID)

	want := []string{"bob's", "eve's", "reinstalled"}
	if got := watching(t, store, "fake", "7"); !reflect.DeepEqual(got, want) {
		t.Errorf("Watching(fake, 7) = %v, want %v", got, want)
	}
	if got, _ := store.Watching(t.Context(), "fake", "7", "fake.other"); len(got) != 0 {
		t.Errorf("Watching of another trigger type = %v, want none", names(got))
	}
}

func TestEnableAndDisableChangeOnlyTheWorkflowOfItsUser(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner", "other")
	w := create(t, store, ids[0], "mine")
	if _, err := store.Enable(t.Context(), workflows.Workflow{UserID: ids[1], ID: w.ID, UpdatedAt: w.UpdatedAt}, repo("7")); !errors.Is(err, workflows.ErrNotFound) {
		t.Errorf("Enable of another user's workflow: error = %v, want ErrNotFound", err)
	}
	enable(t, store, w, repo("7"))
	if _, err := store.Disable(t.Context(), ids[1], w.ID); !errors.Is(err, workflows.ErrNotFound) {
		t.Errorf("Disable of another user's workflow: error = %v, want ErrNotFound", err)
	}
	if got := watching(t, store, "fake", "7"); !reflect.DeepEqual(got, []string{"mine"}) {
		t.Errorf("after the refusals, Watching = %v, want [mine]", got)
	}
	for _, x := range []error{
		func() error {
			_, err := store.Enable(t.Context(), workflows.Workflow{UserID: ids[0], ID: uuid.New()}, nil)
			return err
		}(),
		func() error { _, err := store.Disable(t.Context(), ids[0], uuid.New()); return err }(),
	} {
		if !errors.Is(x, workflows.ErrNotFound) {
			t.Errorf("a workflow that does not exist: error = %v, want ErrNotFound", x)
		}
	}
}

// The check runs before the transaction: a workflow written meanwhile (its
// trigger replaced, or it was disabled) must not be written with what the
// check found.
func TestAWriteAfterACheckRefusesAWorkflowWrittenSince(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	checked := create(t, store, ids[0], "mine")
	replaced := checked.Definition
	replaced.Trigger.Params = map[string]any{"repository": "a/other"}
	if _, err := store.Replace(t.Context(), checked, "mine", replaced, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Enable(t.Context(), checked, repo("7")); !errors.Is(err, workflows.ErrChanged) {
		t.Errorf("Enable: error = %v, want ErrChanged", err)
	}
	if _, err := store.Replace(t.Context(), checked, "renamed", checked.Definition, repo("7")); !errors.Is(err, workflows.ErrChanged) {
		t.Errorf("Replace: error = %v, want ErrChanged", err)
	}
	read, _ := store.Get(t.Context(), checked.UserID, checked.ID)
	if read.Enabled || read.Name != "mine" || !reflect.DeepEqual(read.Definition, replaced) || countWatches(t, db, checked.ID) != 0 {
		t.Errorf("the refused writes wrote: %+v, %d watches", read, countWatches(t, db, checked.ID))
	}
}

func TestReplaceRebindsAnEnabledWorkflow(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	w := enable(t, store, create(t, store, ids[0], "mine"), repo("7"))
	w, err := store.Replace(t.Context(), w, "mine", w.Definition, repo("8"))
	if err != nil {
		t.Fatal(err)
	}
	if got7, got8 := watching(t, store, "fake", "7"), watching(t, store, "fake", "8"); len(got7) != 0 || !reflect.DeepEqual(got8, []string{"mine"}) {
		t.Errorf("after Replace, Watching 7 = %v, 8 = %v; want none, [mine]", got7, got8)
	}
	// A trigger that watches nothing leaves no row.
	if _, err := store.Replace(t.Context(), w, "mine", w.Definition, nil); err != nil {
		t.Fatal(err)
	}
	if n := countWatches(t, db, w.ID); n != 0 {
		t.Errorf("%d watches after Replace with nothing to watch, want 0", n)
	}
}

func TestDeletingAnEnabledWorkflowDeletesWhatItWatches(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	w := enable(t, store, create(t, store, ids[0], "mine"), repo("7"))
	if err := store.Delete(t.Context(), w.UserID, w.ID); err != nil {
		t.Fatal(err)
	}
	if n := countWatches(t, db, w.ID); n != 0 {
		t.Errorf("%d watches left, want 0", n)
	}
}

func countWatches(t *testing.T, db *gorm.DB, id uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := db.Table("workflow_watches").Where("workflow_id = ?", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// polledKey is what a polled trigger of the service "fake" watches: the key of
// a poll, as subscription and resource.
func polledKey(key string) *workflows.Source {
	return &workflows.Source{Service: "fake", Watch: node.Watch{Subscription: key, Resource: key}, Polled: true}
}

// cursors returns the keys that have a cursor, sorted.
func cursors(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var keys []string
	if err := db.Raw("SELECT service || ':' || subscription FROM poll_cursors ORDER BY 1").Scan(&keys).Error; err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestTheCursorOfAPolledKeyLivesAsLongAsAWorkflowWatchesIt(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	first, second := create(t, store, ids[0], "first"), create(t, store, ids[0], "second")

	enable(t, store, first, polledKey("a/1"))
	var created string
	if err := db.Raw("SELECT since::text FROM poll_cursors").Scan(&created).Error; err != nil || created == "" {
		t.Fatalf("cursor of a/1 not created: %q, %v", created, err)
	}
	if got := cursors(t, db); !reflect.DeepEqual(got, []string{"fake:a/1"}) {
		t.Fatalf("cursors after the first Enable = %v, want [fake:a/1]", got)
	}

	// A second workflow on the same key shares its cursor, and leaves it where it stands.
	enable(t, store, second, polledKey("a/1"))
	var again string
	if err := db.Raw("SELECT since::text FROM poll_cursors").Scan(&again).Error; err != nil || again != created {
		t.Errorf("cursor after the second Enable = %q, %v, want %q unchanged", again, err, created)
	}

	if _, err := store.Disable(t.Context(), first.UserID, first.ID); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); !reflect.DeepEqual(got, []string{"fake:a/1"}) {
		t.Errorf("cursors with one workflow left = %v, want [fake:a/1]", got)
	}
	if _, err := store.Disable(t.Context(), second.UserID, second.ID); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); len(got) != 0 {
		t.Errorf("cursors with no workflow left = %v, want none", got)
	}
}

func TestChangingWhatAPolledWorkflowWatchesMovesItsCursor(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	w := enable(t, store, create(t, store, ids[0], "mine"), polledKey("a/1"))

	// Replace records the new key and drops the cursor nothing watches now.
	if _, err := store.Replace(t.Context(), w, "mine", w.Definition, polledKey("a/2")); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); !reflect.DeepEqual(got, []string{"fake:a/2"}) {
		t.Errorf("cursors = %v, want [fake:a/2]", got)
	}
}

func TestAWatchThatIsNotPolledCreatesNoCursor(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	enable(t, store, create(t, store, ids[0], "mine"), repo("7"))
	if got := cursors(t, db); len(got) != 0 {
		t.Errorf("cursors = %v, want none for a webhook trigger", got)
	}
}

func TestWatchingKeyListsTheEnabledWorkflowsOfOneKeyOldestFirst(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner")
	older := enable(t, store, create(t, store, ids[0], "older"), polledKey("a/1"))
	enable(t, store, create(t, store, ids[0], "other key"), polledKey("a/2"))
	enable(t, store, create(t, store, ids[0], "newer"), polledKey("a/1"))
	create(t, store, ids[0], "not enabled")

	got, err := store.WatchingKey(t.Context(), "fake", "a/1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "older" || got[1].Name != "newer" || got[0].ID != older.ID || got[0].Resource != "a/1" {
		t.Errorf("WatchingKey = %+v, want older then newer, with the resource a/1", got)
	}
	if none, err := store.WatchingKey(t.Context(), "fake", "nothing"); err != nil || len(none) != 0 {
		t.Errorf("WatchingKey of a key nothing watches = %v, %v, want none", none, err)
	}
}

func TestWatchingKeyReturnsAtMostTwentyWorkflows(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner")
	for i := range 21 {
		enable(t, store, create(t, store, ids[0], fmt.Sprintf("w%02d", i)), polledKey("a/1"))
	}
	got, err := store.WatchingKey(t.Context(), "fake", "a/1")
	if err != nil || len(got) != 20 || got[0].Name != "w00" || got[19].Name != "w19" {
		t.Errorf("WatchingKey of 21 workflows returned %d, %v: want the 20 oldest, w00 to w19", len(got), err)
	}
}

func TestDeletingAnEnabledPolledWorkflowKeepsTheCursorUntilTheLastOneIsGone(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner")
	first := enable(t, store, create(t, store, ids[0], "first"), polledKey("a/1"))
	second := enable(t, store, create(t, store, ids[0], "second"), polledKey("a/1"))

	if err := store.Delete(t.Context(), first.UserID, first.ID); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); !reflect.DeepEqual(got, []string{"fake:a/1"}) {
		t.Errorf("cursors with one workflow left = %v, want [fake:a/1]", got)
	}
	if err := store.Delete(t.Context(), second.UserID, second.ID); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); len(got) != 0 {
		t.Errorf("cursors after the last workflow was deleted = %v, want none: the scheduler would poll a key nobody watches", got)
	}
}

func TestDeletingAWorkflowOfAnotherUserLeavesItsCursor(t *testing.T) {
	t.Parallel()
	store, db, ids := storeAndDB(t, "owner", "other")
	mine := enable(t, store, create(t, store, ids[0], "mine"), polledKey("a/1"))

	if err := store.Delete(t.Context(), ids[1], mine.ID); err != nil {
		t.Fatal(err)
	}
	if got := cursors(t, db); !reflect.DeepEqual(got, []string{"fake:a/1"}) {
		t.Errorf("cursors after another user's delete = %v, want [fake:a/1]: the workflow still exists", got)
	}
}
