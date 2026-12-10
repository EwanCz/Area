package connections_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
)

// newStore returns a store on a database of its own, that database, and the
// ids of the users bob and eve.
//
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func newStore(t *testing.T) (store *connections.Store, db *gorm.DB, bob, eve uuid.UUID) {
	t.Helper()
	db = dbtest.MigratedDB(t)
	var ids [2]uuid.UUID
	for i, name := range []string{"bob", "eve"} {
		u := users.User{Username: name, Email: name + "@example.com", PasswordHash: "not read by these tests"}
		if err := users.NewStore(db).Create(t.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
	}
	return connections.NewStore(db), db, ids[0], ids[1]
}

func connect(t *testing.T, db *gorm.DB, user uuid.UUID, services ...string) {
	t.Helper()
	for _, service := range services {
		c := connections.Connection{UserID: user, Service: service, AccessToken: "access-" + service}
		if err := db.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// services lists the services the user is connected to.
func services(t *testing.T, store *connections.Store, user uuid.UUID) []string {
	t.Helper()
	list, err := store.List(t.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range list {
		ids = append(ids, c.Service)
	}
	return ids
}

func TestListReturnsTheConnectionsOfItsUserSortedByService(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	if got := services(t, store, bob); len(got) != 0 {
		t.Errorf("bob, who connected nothing, has %v", got)
	}
	connect(t, db, bob, "gmail", "github")
	connect(t, db, eve, "discord")
	if got, want := services(t, store, bob), []string{"github", "gmail"}; !slices.Equal(got, want) {
		t.Errorf("bob's services = %v, want %v", got, want)
	}
}

func TestDeleteReturnsTheConnectionItDeletedThenNothing(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	connect(t, db, bob, "github", "gmail")
	gone, err := store.Delete(t.Context(), bob, "github")
	if err != nil {
		t.Fatal(err)
	}
	if gone == nil || gone.Service != "github" || gone.UserID != bob || gone.AccessToken != "access-github" {
		t.Errorf("Delete() = %+v, want bob's connection to github with its token", gone)
	}
	if got := services(t, store, bob); !slices.Equal(got, []string{"gmail"}) {
		t.Errorf("after the delete, bob's services = %v, want gmail only", got)
	}
	if again, err := store.Delete(t.Context(), bob, "github"); again != nil || err != nil {
		t.Errorf("second Delete() = %+v, %v; want nothing", again, err)
	}
}

func TestDeleteLeavesTheConnectionOfAnotherUser(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	connect(t, db, bob, "github")
	if gone, err := store.Delete(t.Context(), eve, "github"); gone != nil || err != nil {
		t.Errorf("eve's Delete() = %+v, %v; want nothing", gone, err)
	}
	if got := services(t, store, bob); !slices.Equal(got, []string{"github"}) {
		t.Errorf("after eve's delete, bob's services = %v, want github", got)
	}
}

func TestSimultaneousDeletesReturnTheConnectionOnce(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	connect(t, db, bob, "github")
	var (
		wg       sync.WaitGroup
		returned [8]bool
	)
	for i := range returned {
		wg.Go(func() {
			gone, err := store.Delete(t.Context(), bob, "github")
			if err != nil {
				t.Error(err)
			}
			returned[i] = gone != nil
		})
	}
	wg.Wait()
	count := 0
	for _, r := range returned {
		if r {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%d calls got the connection, want 1", count)
	}
}

func TestDeletingAUserDeletesItsConnections(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	connect(t, db, bob, "github")
	connect(t, db, eve, "github")
	if err := db.Exec("DELETE FROM users WHERE id = ?", bob).Error; err != nil {
		t.Fatal(err)
	}
	if got := services(t, store, bob); len(got) != 0 {
		t.Errorf("the deleted user still has %v", got)
	}
	if got := services(t, store, eve); len(got) != 1 {
		t.Errorf("eve has %v, want github", got)
	}
}

func TestReadyRefusesUntilEveryServiceIsConnected(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	connect(t, db, eve, "github", "gmail") // another user's connections do not count
	connect(t, db, bob, "gmail")
	need := []string{"github", "gmail"}

	err := store.Ready(t.Context(), bob, need)
	if !errors.Is(err, connections.ErrBlocked) || !strings.Contains(err.Error(), "github: connection.missing") || strings.Contains(err.Error(), "gmail") {
		t.Errorf("Ready() without github = %v, want ErrBlocked naming github only", err)
	}
	connect(t, db, bob, "github")
	if err := store.Ready(t.Context(), bob, need); err != nil {
		t.Errorf("Ready() once github is connected = %v, want nil", err)
	}
	if err := db.Exec("UPDATE connections SET broken_reason = 'provider.refused' WHERE user_id = ? AND service = 'gmail'", bob).Error; err != nil {
		t.Fatal(err)
	}
	err = store.Ready(t.Context(), bob, need)
	if !errors.Is(err, connections.ErrBlocked) || !strings.Contains(err.Error(), "gmail: connection.broken") {
		t.Errorf("Ready() with gmail broken = %v, want ErrBlocked naming gmail", err)
	}
}

// A workflow without any OAuth2 service must not depend on the database: a
// store without one panics on a query.
func TestReadyWithoutAServiceAsksNothing(t *testing.T) {
	t.Parallel()
	if err := connections.NewStore(nil).Ready(t.Context(), uuid.New(), nil); err != nil {
		t.Errorf("Ready() = %v, want nil", err)
	}
}

func TestReadyReportsADatabaseThatFailsAsSomethingElse(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	if err := db.Exec("DROP TABLE connections").Error; err != nil {
		t.Fatal(err)
	}
	if err := store.Ready(t.Context(), bob, []string{"github"}); err == nil || errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Ready() = %v, want an error that is not ErrBlocked", err)
	}
}
