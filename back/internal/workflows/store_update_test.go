package workflows_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/workflows"
)

func create(t *testing.T, store *workflows.Store, owner uuid.UUID, name string) workflows.Workflow {
	t.Helper()
	w := workflows.Workflow{UserID: owner, Name: name, Definition: workflows.Definition{Trigger: workflows.Step{ID: "trigger", Type: "fake.opened"}}}
	if err := store.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	return w
}

func names(list []workflows.Workflow) []string {
	got := []string{}
	for _, w := range list {
		got = append(got, w.Name)
	}
	return got
}

func TestListPagesTheWorkflowsOfItsUserOldestFirst(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner", "other", "empty")
	owner, other, empty := ids[0], ids[1], ids[2]
	for _, name := range []string{"a", "b", "c"} {
		create(t, store, owner, name)
	}
	create(t, store, other, "theirs")

	cases := map[string]struct {
		user          uuid.UUID
		limit, offset int
		want          []string
	}{
		"a user without workflow":   {empty, 20, 0, []string{}},
		"the first page":            {owner, 2, 0, []string{"a", "b"}},
		"the last page, not full":   {owner, 2, 2, []string{"c"}},
		"exactly the last workflow": {owner, 1, 2, []string{"c"}},
		"past the last workflow":    {owner, 2, 3, []string{}},
		"another user's only":       {other, 20, 0, []string{"theirs"}},
	}
	wantTotal := map[uuid.UUID]int64{owner: 3, other: 1, empty: 0}
	for name, c := range cases {
		page, total, err := store.List(t.Context(), c.user, c.limit, c.offset)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := names(page); !reflect.DeepEqual(got, c.want) || total != wantTotal[c.user] {
			t.Errorf("%s: List() = %v, total %d; want %v, total %d", name, got, total, c.want, wantTotal[c.user])
		}
	}
}

func TestReplaceChangesOnlyTheWorkflowOfItsUser(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner", "other")
	owner, other := ids[0], ids[1]
	// w as stored: the database keeps microseconds, the value Create
	// filled in nanoseconds.
	w, err := store.Get(t.Context(), owner, create(t, store, owner, "before").ID)
	if err != nil {
		t.Fatal(err)
	}
	after := workflows.Definition{
		Trigger:   step("trigger", "fake.opened", nil),
		Reactions: []workflows.Step{step("node_1", "fake.send", map[string]any{"to": "a@b.c"})},
	}

	for name, ids := range map[string][2]uuid.UUID{
		"another user's workflow":        {other, w.ID},
		"a workflow that does not exist": {owner, uuid.New()},
	} {
		if _, err := store.Replace(t.Context(), ids[0], ids[1], "stolen", after); !errors.Is(err, workflows.ErrNotFound) {
			t.Errorf("%s: Replace() error = %v, want ErrNotFound", name, err)
		}
	}
	if got, _ := store.Get(t.Context(), owner, w.ID); got.Name != "before" {
		t.Fatalf("a refused Replace changed the workflow: %+v", got)
	}

	got, err := store.Replace(t.Context(), owner, w.ID, "after", after)
	if err != nil {
		t.Fatal(err)
	}
	read, err := store.Get(t.Context(), owner, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	for label, x := range map[string]workflows.Workflow{"returned": got, "read back": read} {
		if x.ID != w.ID || x.Name != "after" || !reflect.DeepEqual(x.Definition, after) || !x.UpdatedAt.After(w.UpdatedAt) || !x.CreatedAt.Equal(w.CreatedAt) {
			t.Errorf("%s: %+v; want the new name and definition, the same id and creation, a later update than %v", label, x, w.UpdatedAt)
		}
	}
}

func TestSetEnabledChangesOnlyTheWorkflowOfItsUser(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner", "other")
	owner, other := ids[0], ids[1]
	w := create(t, store, owner, "mine")

	if _, err := store.SetEnabled(t.Context(), other, w.ID, true); !errors.Is(err, workflows.ErrNotFound) {
		t.Errorf("another user's workflow: SetEnabled() error = %v, want ErrNotFound", err)
	}
	// false after true checks the store writes a zero value too.
	for _, enabled := range []bool{true, true, false} {
		got, err := store.SetEnabled(t.Context(), owner, w.ID, enabled)
		if err != nil {
			t.Fatal(err)
		}
		read, _ := store.Get(t.Context(), owner, w.ID)
		if got.Enabled != enabled || read.Enabled != enabled || got.Name != "mine" {
			t.Errorf("SetEnabled(%v) returned %+v, read back enabled %v", enabled, got, read.Enabled)
		}
	}
}

func TestDeleteRemovesOnlyTheWorkflowOfItsUser(t *testing.T) {
	t.Parallel()
	store, ids := newStoreWithUsers(t, "owner", "other")
	owner, other := ids[0], ids[1]
	w := create(t, store, owner, "mine")

	if err := store.Delete(t.Context(), other, w.ID); err != nil {
		t.Fatalf("another user's workflow: Delete() = %v, want nil", err)
	}
	if _, err := store.Get(t.Context(), owner, w.ID); err != nil {
		t.Fatalf("another user deleted the workflow: Get() = %v", err)
	}
	for range 2 { // deleting what is gone succeeds
		if err := store.Delete(t.Context(), owner, w.ID); err != nil {
			t.Fatalf("Delete() = %v", err)
		}
	}
	if _, err := store.Get(t.Context(), owner, w.ID); !errors.Is(err, workflows.ErrNotFound) {
		t.Errorf("after Delete, Get() error = %v, want ErrNotFound", err)
	}
}
