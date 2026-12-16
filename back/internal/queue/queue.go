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
	"gorm.io/gorm/clause"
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

// CreateOnce inserts row and queues the job that job returns for it, in one
// transaction of db: neither is committed without the other. job runs after
// the insert, so it can read the id the database gave row. When a row with the
// same conflict columns already exists, CreateOnce reports false without an
// error: nothing is written or queued then.
func (q *Inserter) CreateOnce(ctx context.Context, db *gorm.DB, row any, conflict []string, job func() river.JobArgs) (bool, error) {
	created := false
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		created, err = q.CreateOnceTx(ctx, tx, row, conflict, job)
		return err
	})
	return created, err
}

// CreateOnceTx is CreateOnce in tx, a transaction the caller already holds:
// it opens none, so a caller that creates many rows pays no savepoint for each.
func (q *Inserter) CreateOnceTx(ctx context.Context, tx *gorm.DB, row any, conflict []string, job func() river.JobArgs) (bool, error) {
	columns := make([]clause.Column, len(conflict))
	for i, name := range conflict {
		columns[i] = clause.Column{Name: name}
	}
	insert := tx.Clauses(clause.OnConflict{Columns: columns, DoNothing: true}).Create(row)
	if insert.Error != nil {
		return false, fmt.Errorf("inserting the row: %w", insert.Error)
	}
	if insert.RowsAffected == 0 {
		return false, nil
	}
	if err := q.InsertTx(ctx, tx, job()); err != nil {
		return false, err
	}
	return true, nil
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
