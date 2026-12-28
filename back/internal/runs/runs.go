// Package runs records the runs of the workflows and queues the job that
// executes each one. Recording a run never executes a node: the worker does,
// later, from the job.
package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/queue"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// Status is how far a run went: queued, then running, then succeeded or
// failed.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// ErrNotFound is returned for a run that does not exist or belongs to another
// user: the two answer the same, so a run's existence is never revealed to
// someone else.
var ErrNotFound = errors.New("run not found")

// ErrEnded is what Start returns for a run that already succeeded or failed,
// which must not be executed again.
var ErrEnded = errors.New("run already ended")

// Run is one run of a workflow, as stored in the table runs.
type Run struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	WorkflowID uuid.UUID `gorm:"type:uuid"`
	UserID     uuid.UUID `gorm:"type:uuid"`
	// EventID is the event that started the run; nil once that event is
	// deleted.
	EventID     *uuid.UUID  `gorm:"type:uuid"`
	TriggerData node.Values `gorm:"serializer:json"` // the values of the trigger's keys
	Status      Status
	Error       *string    // why a failed run failed
	CreatedAt   time.Time  `gorm:"default:now()"`
	StartedAt   *time.Time // when the worker took it; nil while it is queued
	FinishedAt  *time.Time // when it ended; nil until it succeeded or failed
	// Steps are the steps the run executed, in that order, from the table
	// run_steps: Get and List read them, Start and Latest do not.
	Steps []Step `gorm:"-"`
}

// Step is one step a run executed, as stored in the table run_steps: one row
// per run and node (ADR 0003).
type Step struct {
	RunID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	ID       string    `gorm:"column:step_id;primaryKey"` // its id in the definition
	Position int       // its place in the order the run executed its steps, from 0
	Type     string
	Status   Status       // StatusSucceeded or StatusFailed
	Params   *node.Values `gorm:"serializer:json"` // nil for the trigger
	Keys     *node.Values `gorm:"serializer:json"` // nil for a failed step
	Error    *string      // why a failed step failed
	// ErrorCode is the code of that reason, which clients translate; nil when
	// the node gave none.
	ErrorCode *string
}

// TableName names the table of Step for GORM.
func (Step) TableName() string { return "run_steps" }

// unfinished are the statuses a run can still leave.
var unfinished = []Status{StatusQueued, StatusRunning}

// ExecuteArgs is the job that executes a recorded run. It holds the run's id
// only: the worker reads the rest from the database, so no trigger data or
// secret travels through the queue.
type ExecuteArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job in the queue.
func (ExecuteArgs) Kind() string { return "run-workflow" }

// Store reads and writes the table runs.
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

// Create records a queued run of w, started by the event eventID (nil for a
// run no event started) with the data its trigger published, and queues its
// ExecuteArgs job, in one transaction: neither exists without the other. It
// returns the run, or false without an error when eventID already started w:
// nothing is written or queued then.
func (s *Store) Create(ctx context.Context, w workflows.Workflow, eventID *uuid.UUID, trigger node.Values) (Run, bool, error) {
	if trigger == nil {
		trigger = node.Values{} // the column refuses null
	}
	r := Run{WorkflowID: w.ID, UserID: w.UserID, EventID: eventID, TriggerData: trigger, Status: StatusQueued}
	created, err := s.queue.CreateOnce(ctx, s.db, &r, []string{"event_id", "workflow_id"},
		func() river.JobArgs { return ExecuteArgs{RunID: r.ID} })
	if err != nil {
		return Run{}, false, fmt.Errorf("creating a run: %w", err)
	}
	if !created {
		return Run{}, false, nil
	}
	return r, true, nil
}

// StartedBy returns the ids of the workflows the event eventID already
// started a run of, whoever owns them: none for an event that started
// nothing.
func (s *Store) StartedBy(ctx context.Context, eventID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	if err := s.db.WithContext(ctx).Model(&Run{}).Where("event_id = ?", eventID).Pluck("workflow_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("listing the workflows an event started: %w", err)
	}
	return ids, nil
}

// Get returns the run id of the user userID with its steps, or ErrNotFound.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (Run, error) {
	r, err := take(s.db.WithContext(ctx), "id = ? AND user_id = ?", id, userID)
	if err != nil {
		return Run{}, err
	}
	r.Steps, err = s.steps(ctx, r.ID)
	if err != nil {
		return Run{}, err
	}
	return r, nil
}

// List returns one page of the runs of the workflow workflowID of the user
// userID, newest first, with their steps, and how many runs it has in all.
// The two are read by two queries, so a run created between them can make
// total one larger than the pages hold. A workflow of another user has no
// runs here: the caller checks the workflow exists first.
func (s *Store) List(ctx context.Context, userID, workflowID uuid.UUID, limit, offset int) ([]Run, int64, error) {
	var total int64
	err := s.db.WithContext(ctx).Model(&Run{}).Where("workflow_id = ? AND user_id = ?", workflowID, userID).Count(&total).Error
	if err != nil {
		return nil, 0, fmt.Errorf("counting runs: %w", err)
	}
	var page []Run
	err = s.db.WithContext(ctx).Where("workflow_id = ? AND user_id = ?", workflowID, userID).
		Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&page).Error
	if err != nil {
		return nil, 0, fmt.Errorf("listing runs: %w", err)
	}
	index := make(map[uuid.UUID]int, len(page))
	ids := make([]uuid.UUID, len(page))
	for i, r := range page {
		index[r.ID], ids[i] = i, r.ID
	}
	steps, err := s.steps(ctx, ids...)
	if err != nil {
		return nil, 0, err
	}
	for _, st := range steps {
		page[index[st.RunID]].Steps = append(page[index[st.RunID]].Steps, st)
	}
	return page, total, nil
}

// Start marks the run id running and returns it, so the worker reads the run it
// executes. A run already running is returned as it is, its first start time
// kept: the job of a worker that stopped halfway runs it again. It returns
// ErrEnded for a run that succeeded or failed, and ErrNotFound for a run that
// does not exist.
func (s *Store) Start(ctx context.Context, id uuid.UUID) (Run, error) {
	var r Run
	res := s.db.WithContext(ctx).Model(&r).Clauses(clause.Returning{}).
		Where("id = ? AND status IN ?", id, unfinished).
		Updates(map[string]any{"status": StatusRunning, "started_at": gorm.Expr("COALESCE(started_at, now())")})
	if res.Error != nil {
		return Run{}, fmt.Errorf("starting a run: %w", res.Error)
	}
	if res.RowsAffected == 1 {
		return r, nil
	}
	if _, err := take(s.db.WithContext(ctx), "id = ?", id); err != nil {
		return Run{}, err
	}
	return Run{}, ErrEnded
}

// RecordStep commits st, the step at position of the run id, in a
// transaction of its own, as soon as the step ended: a job run again after a
// stop or a crash resumes from what is recorded (ADR 0003). A step already
// recorded keeps its row. U+0000 and invalid UTF-8 are replaced as Finish
// does.
func (s *Store) RecordStep(ctx context.Context, id uuid.UUID, position int, st engine.StepResult) error {
	step, err := stepOf(id, position, st)
	if err != nil {
		return fmt.Errorf("recording a step: %w", err)
	}
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&step).Error; err != nil {
		return fmt.Errorf("recording a step: %w", err)
	}
	return nil
}

// RecordedSteps returns the steps recorded for the run id, in the order it
// executed them, as the engine resumes from them; none for a run that
// recorded no step.
func (s *Store) RecordedSteps(ctx context.Context, id uuid.UUID) ([]engine.StepResult, error) {
	rows, err := s.steps(ctx, id)
	if err != nil {
		return nil, err
	}
	done := make([]engine.StepResult, len(rows))
	for i, row := range rows {
		done[i] = engine.StepResult{ID: row.ID, Type: row.Type}
		if row.Params != nil {
			done[i].Params = *row.Params
		}
		if row.Keys != nil {
			done[i].Keys = *row.Keys
		}
		if row.Status == StatusFailed {
			done[i].Err = errors.New("the step failed") // a failed row always holds its error
			if row.Error != nil {
				done[i].Err = errors.New(*row.Error)
			}
			if row.ErrorCode != nil { // kept, so a resumed run ends with the code of the first attempt
				done[i].Err = node.Fail(*row.ErrorCode, done[i].Err)
			}
		}
	}
	return done, nil
}

// Finish records how the run id ended: its status and its error, and one
// row of run_steps per step it executed that RecordStep did not already
// record, in one transaction. A run that already ended is left as it is and
// no step is written, so a job run twice cannot change what the first end
// recorded. A step already recorded keeps its row. It returns ErrNotFound for
// a run that does not exist.
//
// What a node published or answered may come from a third party: the
// character U+0000 and invalid UTF-8, which PostgreSQL refuses, are replaced
// by U+FFFD in the steps and the errors, so such a run still ends recorded.
func (s *Store) Finish(ctx context.Context, id uuid.UUID, res engine.Result) error {
	status := StatusSucceeded
	var runErr *string
	if res.Status != engine.StatusSucceeded {
		status = StatusFailed
		runErr = new("the run failed")
		if res.Err != nil {
			runErr = textOf(res.Err)
		}
	}
	steps := make([]Step, len(res.Steps))
	for i, st := range res.Steps {
		var err error
		if steps[i], err = stepOf(id, i, st); err != nil {
			return fmt.Errorf("finishing a run: %w", err)
		}
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The status is written first: it says whether the run was still
		// unfinished, and no step is written when it was not.
		write := tx.Model(&Run{}).Where("id = ? AND status IN ?", id, unfinished).
			Updates(map[string]any{"status": status, "error": runErr, "finished_at": gorm.Expr("now()")})
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected == 0 { // ended before, or never existed
			_, err := take(tx, "id = ?", id)
			return err
		}
		if len(steps) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&steps).Error
	})
	if err != nil {
		return fmt.Errorf("finishing a run: %w", err)
	}
	return nil
}

// Latest returns the newest run of each workflow of workflowIDs that the user
// userID has and that ran at least once, by workflow id: its id, workflow,
// status and creation time only. It reads one row of the index of the history
// per workflow, however long that history is. An empty list asks nothing of
// the database.
func (s *Store) Latest(ctx context.Context, userID uuid.UUID, workflowIDs []uuid.UUID) (map[uuid.UUID]Run, error) {
	latest := make(map[uuid.UUID]Run, len(workflowIDs))
	if len(workflowIDs) == 0 {
		return latest, nil
	}
	var list []Run
	err := s.db.WithContext(ctx).Raw(`SELECT r.id, r.workflow_id, r.status, r.created_at
		FROM unnest(?::uuid[]) AS w (id)
		CROSS JOIN LATERAL (
			SELECT id, workflow_id, status, created_at FROM runs
			WHERE workflow_id = w.id AND user_id = ?
			ORDER BY created_at DESC, id DESC LIMIT 1
		) AS r`, uuidArray(workflowIDs), userID).Scan(&list).Error
	if err != nil {
		return nil, fmt.Errorf("reading the latest runs: %w", err)
	}
	for _, r := range list {
		latest[r.WorkflowID] = r
	}
	return latest, nil
}

// uuidArray is ids as a PostgreSQL array literal: a slice argument would be
// expanded into a list, which PostgreSQL reads as a record.
func uuidArray(ids []uuid.UUID) string {
	texts := make([]string, len(ids))
	for i, id := range ids {
		texts[i] = id.String()
	}
	return "{" + strings.Join(texts, ",") + "}"
}

// take returns the run that where and args find on db, or ErrNotFound.
func take(db *gorm.DB, where string, args ...any) (Run, error) {
	var r Run
	err := db.Where(where, args...).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("reading a run: %w", err)
	}
	return r, nil
}

// steps returns the steps of the runs runIDs, run by run, each in the order
// it executed them, in one query.
func (s *Store) steps(ctx context.Context, runIDs ...uuid.UUID) ([]Step, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	var steps []Step
	err := s.db.WithContext(ctx).Where("run_id IN ?", runIDs).Order("run_id, position").Find(&steps).Error
	if err != nil {
		return nil, fmt.Errorf("reading the steps of runs: %w", err)
	}
	return steps, nil
}

// stepOf is st, the step at position of the run runID, as run_steps stores it.
func stepOf(runID uuid.UUID, position int, st engine.StepResult) (Step, error) {
	step := Step{RunID: runID, ID: st.ID, Position: position, Type: st.Type, Status: StatusSucceeded}
	if st.Err != nil {
		step.Status = StatusFailed
		step.Error = textOf(st.Err)
		if code := node.CodeOf(st.Err); code != "" {
			step.ErrorCode = cleanText(code)
		}
	}
	var err error
	if step.Params, err = storable(st.Params); err != nil {
		return Step{}, err
	}
	if step.Keys, err = storable(st.Keys); err != nil {
		return Step{}, err
	}
	return step, nil
}

// storable returns v, values as JSON holds them (the engine fails a node that
// publishes any other), without U+0000; nil stays nil.
func storable(v node.Values) (*node.Values, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encoding the values of a step: %w", err)
	}
	var decoded node.Values
	if err := json.Unmarshal(b, &decoded); err != nil {
		return nil, fmt.Errorf("decoding the values of a step: %w", err)
	}
	clean := node.WithoutNUL(decoded).(node.Values)
	return &clean, nil
}

// textOf is the message of err as PostgreSQL stores text.
func textOf(err error) *string { return cleanText(err.Error()) }

// cleanText is s as PostgreSQL stores text: valid UTF-8 without U+0000. (The
// values of a step get the same from json.Marshal and node.WithoutNUL.)
func cleanText(s string) *string {
	return new(strings.ToValidUTF8(node.WithoutNUL(s).(string), "\uFFFD"))
}
