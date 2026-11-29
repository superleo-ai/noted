package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MaxBatch is the most items one batch call may carry.
const MaxBatch = 200

// dbtx is what a statement runs on: the database, or the transaction of the
// Atomic call the context carries.
type dbtx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type batchKey struct{ s *Store }

func batchTx(ctx context.Context, s *Store) *sql.Tx {
	t, _ := ctx.Value(batchKey{s}).(*sql.Tx)
	return t
}

// q is where a statement runs: inside an Atomic call, its transaction (the
// store has one connection, so a statement outside it would wait for the
// transaction forever); otherwise the database.
func (s *Store) q(ctx context.Context) dbtx {
	if t := batchTx(ctx, s); t != nil {
		return t
	}
	return s.db
}

// Atomic runs fn in one transaction: whatever the store methods fn calls with
// the context it is given write, they write together, and an error from fn
// (or a panic) undoes all of it. The methods keep their own checks, so a batch
// is the single-item code run once per item. A nested Atomic joins the outer
// transaction.
func (s *Store) Atomic(ctx context.Context, fn func(ctx context.Context) error) error {
	if batchTx(ctx, s) != nil {
		return fn(ctx)
	}
	t, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = t.Rollback()
		}
	}()
	if err := fn(context.WithValue(ctx, batchKey{s}, t)); err != nil {
		return err
	}
	done = true
	return t.Commit()
}

// ItemError says which item of a batch failed. It wraps the item's own error,
// so errors.Is still finds ErrInvalid, ErrNotFound and the rest.
type ItemError struct {
	Field string // "items" or "ids"
	Index int
	ID    string // for ids, the id that failed
	Err   error
}

func (e *ItemError) Error() string { return e.Label() + ": " + e.Err.Error() }
func (e *ItemError) Unwrap() error { return e.Err }

// Label names the item: items[2] or ids[1] "abc".
func (e *ItemError) Label() string {
	if e.ID != "" {
		return fmt.Sprintf("%s[%d] %q", e.Field, e.Index, e.ID)
	}
	return fmt.Sprintf("%s[%d]", e.Field, e.Index)
}

// CheckBatchSize rejects an empty batch and one over MaxBatch.
func CheckBatchSize(field string, n int) error {
	if n == 0 {
		return invalid("%s is empty", field)
	}
	if n > MaxBatch {
		return invalid("a batch holds at most %d items, got %d in %s", MaxBatch, n, field)
	}
	return nil
}

// checkBatchIDs also rejects an empty id and an id listed twice.
func checkBatchIDs(ids []string) error {
	if err := CheckBatchSize("ids", len(ids)); err != nil {
		return err
	}
	seen := make(map[string]int, len(ids))
	for i, id := range ids {
		if id == "" {
			return &ItemError{Field: "ids", Index: i, Err: invalid("empty id")}
		}
		if j, dup := seen[id]; dup {
			return &ItemError{Field: "ids", Index: i, ID: id, Err: invalid("listed twice (also ids[%d])", j)}
		}
		seen[id] = i
	}
	return nil
}

// createAll creates every item in one transaction with create, the
// single-item method, and returns what it made in order.
func createAll[T any](ctx context.Context, s *Store, items []T, create func(context.Context, T) (T, error)) ([]T, error) {
	if err := CheckBatchSize("items", len(items)); err != nil {
		return nil, err
	}
	out := make([]T, 0, len(items))
	err := s.Atomic(ctx, func(ctx context.Context) error {
		out = out[:0]
		for i, it := range items {
			made, err := create(ctx, it)
			if err != nil {
				return &ItemError{Field: "items", Index: i, Err: err}
			}
			out = append(out, made)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// deleteAll deletes every id in one transaction with del, the single-item
// method; an unknown id (ErrNotFound) undoes the lot.
func deleteAll(ctx context.Context, s *Store, ids []string, del func(ctx context.Context, id string) error) error {
	if err := checkBatchIDs(ids); err != nil {
		return err
	}
	return s.Atomic(ctx, func(ctx context.Context) error {
		for i, id := range ids {
			if err := del(ctx, id); err != nil {
				if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalid) {
					return &ItemError{Field: "ids", Index: i, ID: id, Err: err}
				}
				return err
			}
		}
		return nil
	})
}

// The batch methods below are the single-item ones run in one transaction:
// same validation, same rules, nothing written unless every item is.

func (s *Store) CreateNotes(ctx context.Context, ns []Note) ([]Note, error) {
	return createAll(ctx, s, ns, s.CreateNote)
}
func (s *Store) CreateTasks(ctx context.Context, ts []Task) ([]Task, error) {
	return createAll(ctx, s, ts, s.CreateTask)
}
func (s *Store) CreateEvents(ctx context.Context, es []Event) ([]Event, error) {
	return createAll(ctx, s, es, s.CreateEvent)
}

func (s *Store) DeleteNotes(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteNote(ctx, userID, id) })
}
func (s *Store) DeleteTasks(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteTask(ctx, userID, id) })
}
func (s *Store) DeleteEvents(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteEvent(ctx, userID, id) })
}
func (s *Store) DeleteAlarms(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteAlarm(ctx, userID, id) })
}
func (s *Store) DeleteGoals(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteGoal(ctx, userID, id) })
}
func (s *Store) DeleteObjectives(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteObjective(ctx, userID, id) })
}
func (s *Store) DeleteMeasurements(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteMeasurement(ctx, userID, id) })
}
func (s *Store) DeleteTimeEntries(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteTimeEntry(ctx, userID, id) })
}
func (s *Store) DeleteProjects(ctx context.Context, userID string, ids []string, deleteItems bool) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeleteProject(ctx, userID, id, deleteItems) })
}
func (s *Store) DeletePeople(ctx context.Context, userID string, ids []string) error {
	return deleteAll(ctx, s, ids, func(ctx context.Context, id string) error { return s.DeletePerson(ctx, userID, id, "") })
}
