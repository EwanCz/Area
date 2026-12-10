// Package queue puts jobs in the River queue, which keeps them in the
// application's PostgreSQL database (docs/decisions/0006).
package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"gorm.io/gorm"
)

// Inserter puts a job in the queue inside the transaction that writes the row
// the job is about, so neither is committed without the other. It never works
// jobs.
type Inserter struct {
	client *river.Client[*sql.Tx]
}

// NewInserter returns an Inserter on db, a database the migrations were
// applied to.
func NewInserter(db *gorm.DB) (*Inserter, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("getting the connection pool: %w", err)
	}
	// This client only inserts jobs: it is never started.
	client, err := river.NewClient(riverdatabasesql.New(sqlDB), &river.Config{})
	if err != nil {
		return nil, fmt.Errorf("creating the queue client: %w", err)
	}
	return &Inserter{client: client}, nil
}

// InsertTx queues args in tx, a GORM transaction.
func (q *Inserter) InsertTx(ctx context.Context, tx *gorm.DB, args river.JobArgs) error {
	sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
	if !ok {
		return errors.New("the connection of the transaction is not a *sql.Tx")
	}
	if _, err := q.client.InsertTx(ctx, sqlTx, args, nil); err != nil {
		return fmt.Errorf("queueing a %s job: %w", args.Kind(), err)
	}
	return nil
}
