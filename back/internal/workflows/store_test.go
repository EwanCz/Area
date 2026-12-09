package workflows_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// newStore returns a store on a database of its own, and the id of a user of
// that database: a workflow belongs to a user who exists.
//
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func newStore(t *testing.T) (*workflows.Store, uuid.UUID) {
	t.Helper()
	store, ids := newStoreWithUsers(t, "owner")
	return store, ids[0]
}

// newStoreWithUsers returns a store on a database of its own, and the ids of
// the users it creates there, one per name.
func newStoreWithUsers(t *testing.T, names ...string) (*workflows.Store, []uuid.UUID) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		u := users.User{Username: name, Email: name + "@example.com", PasswordHash: "not read by these tests"}
		if err := users.NewStore(db).Create(t.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
	}
	return workflows.NewStore(db), ids
}

func step(id, typ string, params map[string]any) workflows.Step {
	return workflows.Step{ID: id, Type: typ, Params: params}
}

func TestCreateThenGetReturnsTheSameWorkflow(t *testing.T) {
	t.Parallel()
	store, user := newStore(t)
	def := workflows.Definition{
		Trigger: step("trigger", "github.pull_request_opened", map[string]any{"repository": "EwanCz/Area"}),
		Reactions: []workflows.Step{
			step("node_1", "fake.send", map[string]any{"to": "{{ trigger.author }}"}),
			step("node_2", "fake.send", map[string]any{"to": "a@b.c", "retries": 3.0}),
			step("node_3", "fake.send", map[string]any{"to": "x", "urgent": true}),
			step("node_4", "fake.send", map[string]any{"to": "y"}),
			step("node_5", "fake.send", map[string]any{"to": "z"}),
		},
		Condition: &workflows.Condition{
			Step: step("node_6", "fake.equals", map[string]any{"left": "{{ trigger.base_branch }}", "right": "main"}),
			Then: []workflows.Step{step("node_7", "gmail.send_email", map[string]any{"to": "me@x.y"}), step("node_8", "github.comment", map[string]any{})},
			Else: []workflows.Step{step("node_9", "fake.send", map[string]any{"to": "w"})},
		},
	}
	w := workflows.Workflow{UserID: user, Name: "Review my pull requests", Definition: def}
	if err := store.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	if w.ID == uuid.Nil || w.CreatedAt.IsZero() {
		t.Fatalf("Create did not fill in the id and the timestamps: %+v", w)
	}

	got, err := store.Get(t.Context(), user, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != w.Name || got.UserID != user || got.Enabled {
		t.Errorf("Get() = %q of %s, enabled %v; want %q of %s, disabled", got.Name, got.UserID, got.Enabled, w.Name, user)
	}
	if !reflect.DeepEqual(got.Definition, def) {
		t.Errorf("definition read back differs:\n got %+v\nwant %+v", got.Definition, def)
	}
}

func TestWorkflowWithoutConditionKeepsNone(t *testing.T) {
	t.Parallel()
	store, owner := newStore(t)
	w := workflows.Workflow{UserID: owner, Name: "x", Definition: workflows.Definition{
		Trigger: step("trigger", "fake.opened", nil),
	}}
	if err := store.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(t.Context(), w.UserID, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Definition.Condition != nil || got.Definition.Reactions != nil {
		t.Errorf("Get() = %+v, want no condition and no reaction", got.Definition)
	}
}

func TestGetAnswersNotFoundForAnotherUserAsForNothing(t *testing.T) {
	t.Parallel()
	store, owner := newStore(t)
	w := workflows.Workflow{UserID: owner, Name: "mine", Definition: workflows.Definition{Trigger: step("trigger", "fake.opened", nil)}}
	if err := store.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	for name, ids := range map[string][2]uuid.UUID{
		"another user's workflow":        {uuid.New(), w.ID},
		"a workflow that does not exist": {w.UserID, uuid.New()},
	} {
		if _, err := store.Get(t.Context(), ids[0], ids[1]); !errors.Is(err, workflows.ErrNotFound) {
			t.Errorf("%s: Get() error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestNameIsOneToOneHundredCharacters(t *testing.T) {
	t.Parallel()
	store, owner := newStore(t)
	cases := map[string]struct {
		name string
		ok   bool
	}{
		"empty":                   {"", false},
		"one character":           {"a", true},
		"100 two-byte characters": {strings.Repeat("é", 100), true},
		"101 characters":          {strings.Repeat("a", 101), false},
	}
	for label, c := range cases {
		w := workflows.Workflow{UserID: owner, Name: c.name, Definition: workflows.Definition{Trigger: step("trigger", "fake.opened", nil)}}
		if err := store.Create(t.Context(), &w); (err == nil) != c.ok {
			t.Errorf("%s: Create() error = %v, want accepted = %v", label, err, c.ok)
		}
	}
}

func TestCreateRefusesAWorkflowOfAUserWhoDoesNotExist(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	w := workflows.Workflow{UserID: uuid.New(), Name: "orphan", Definition: workflows.Definition{Trigger: step("trigger", "fake.opened", nil)}}
	if err := store.Create(t.Context(), &w); err == nil {
		t.Error("Create() accepted a workflow whose user does not exist")
	}
}
