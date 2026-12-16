// Package polls keeps where the poll of each watched key stands, and queues
// the job that polls it (docs/decisions/0011).
package polls

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/queue"
)

// Args is the job that polls one key: what the connector of Service recorded as
// the subscription of the workflows that watch it (node.Watch).
type Args struct {
	Service      string `json:"service"`
	Subscription string `json:"subscription"`
}

// Kind names the job in the queue.
func (Args) Kind() string { return "poll" }

// InsertOpts makes the job unique while one is waiting, running or about to be
// tried again, so a scheduler that queues every key at each period never piles
// up the polls of a slow one. A completed or discarded job does not count: the
// next period queues the key again. One attempt only: a failed poll is not
// retried by the queue, since the scheduler queues it again at its next period
// and a retrying job would block that one for as long as it retries.
func (Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 1,
		UniqueOpts: river.UniqueOpts{
			ByArgs: true,
			ByState: []rivertype.JobState{
				rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
				rivertype.JobStateRetryable, rivertype.JobStateScheduled,
			},
		},
	}
}

// ErrNotFound is returned for a key nothing watches any more.
var ErrNotFound = errors.New("no poll cursor for this key")

// Cursor is a row of poll_cursors.
type Cursor struct {
	Service      string
	Subscription string
	Since        time.Time
}

// TableName is the table of the cursors.
func (Cursor) TableName() string { return "poll_cursors" }

// Store reads the cursors and queues polls.
type Store struct {
	db    *gorm.DB
	queue *queue.Inserter
}

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) (*Store, error) {
	q, err := queue.NewInserter(db)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, queue: q}, nil
}

// Due returns the keys some enabled workflow watches by polling, which the
// scheduler queues a poll for. The cursor of a key is created when its first
// workflow is enabled and deleted with its last one.
func (s *Store) Due(ctx context.Context) ([]Args, error) {
	var keys []Args
	err := s.db.WithContext(ctx).Model(&Cursor{}).Select("service", "subscription").
		Order("service, subscription").Find(&keys).Error
	if err != nil {
		return nil, fmt.Errorf("listing the polls: %w", err)
	}
	return keys, nil
}

// Queue puts the poll job of key in the queue, unless one is already waiting
// or running for it.
func (s *Store) Queue(ctx context.Context, key Args) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.queue.InsertTx(ctx, tx, key)
	})
}

// Since returns the date the poll of key reads from, or ErrNotFound.
func (s *Store) Since(ctx context.Context, key Args) (time.Time, error) {
	var c Cursor
	err := s.db.WithContext(ctx).Where("service = ? AND subscription = ?", key.Service, key.Subscription).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("reading a poll cursor: %w", err)
	}
	return c.Since, nil
}

// lock serialises Track and Release of one key until their transaction ends:
// without it, a Release that does not yet see the workflow a concurrent
// transaction is enabling would delete the cursor Track relied on.
func lock(tx *gorm.DB, key Args) error {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key.Service+"/"+key.Subscription).Error; err != nil {
		return fmt.Errorf("locking a poll cursor: %w", err)
	}
	return nil
}

// Track creates the cursor of key, set to now, in tx, the transaction that
// records a workflow watching key. A key another workflow already watches
// keeps its cursor: the poll reads from where it stands.
func Track(tx *gorm.DB, key Args) error {
	if err := lock(tx, key); err != nil {
		return err
	}
	err := tx.Exec("INSERT INTO poll_cursors (service, subscription, since) VALUES (?, ?, now()) ON CONFLICT DO NOTHING",
		key.Service, key.Subscription).Error
	if err != nil {
		return fmt.Errorf("creating a poll cursor: %w", err)
	}
	return nil
}

// Release deletes the cursor of key, in tx, unless a workflow still watches it
// (workflow_watches): it is called once a workflow stopped watching key.
func Release(tx *gorm.DB, key Args) error {
	if err := lock(tx, key); err != nil {
		return err
	}
	err := tx.Exec(`DELETE FROM poll_cursors c WHERE c.service = ? AND c.subscription = ? AND NOT EXISTS (
		SELECT 1 FROM workflow_watches w WHERE w.service = c.service AND w.subscription = c.subscription)`,
		key.Service, key.Subscription).Error
	if err != nil {
		return fmt.Errorf("deleting a poll cursor: %w", err)
	}
	return nil
}

// Advance moves the cursor of key to to, in tx, the transaction that stores
// what the poll found. A cursor never goes back: a to that is not after it
// changes nothing.
func Advance(tx *gorm.DB, key Args, to time.Time) error {
	err := tx.Model(&Cursor{}).Where("service = ? AND subscription = ? AND since < ?", key.Service, key.Subscription, to).
		Update("since", to).Error
	if err != nil {
		return fmt.Errorf("moving a poll cursor: %w", err)
	}
	return nil
}
