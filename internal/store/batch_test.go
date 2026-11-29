package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func countTasks(t *testing.T, s *Store, uid string) int {
	t.Helper()
	ts, err := s.ListTasks(context.Background(), uid, TaskFilter{State: "all", Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	return len(ts)
}

func TestBatchCreateRollsBackOnOneBadItem(t *testing.T) {
	ctx := context.Background()
	s, uid := newStore(t)
	due := time.Now().Add(time.Hour)

	t.Run("tasks", func(t *testing.T) {
		in := []Task{
			{UserID: uid, Title: "one", Due: &due},
			{UserID: uid, Title: "two"},
			{UserID: uid, Title: ""}, // invalid
			{UserID: uid, Title: "four"},
		}
		_, err := s.CreateTasks(ctx, in)
		var ie *ItemError
		if !errors.As(err, &ie) || ie.Index != 2 || ie.Field != "items" || !errors.Is(err, ErrInvalid) {
			t.Fatalf("want an invalid items[2] error, got %v", err)
		}
		if n := countTasks(t, s, uid); n != 0 {
			t.Fatalf("%d tasks written by a failed batch", n)
		}
		// The schedule items of the tasks with a due time were rolled back too.
		sc, err := s.ListSchedule(ctx, uid, due.Add(-time.Hour), due.Add(2*time.Hour), "", ScheduleOptions{Tasks: true})
		if err != nil || len(sc.Occurrences) != 0 {
			t.Fatalf("schedule: %v %v", sc, err)
		}
	})
	t.Run("a bad project rolls back the earlier items", func(t *testing.T) {
		_, err := s.CreateTasks(ctx, []Task{{UserID: uid, Title: "a"}, {UserID: uid, Title: "b", ProjectID: "no-such-project"}})
		if err == nil || !strings.Contains(err.Error(), "items[1]") || countTasks(t, s, uid) != 0 {
			t.Fatalf("%v, %d tasks", err, countTasks(t, s, uid))
		}
	})
	t.Run("notes", func(t *testing.T) {
		_, err := s.CreateNotes(ctx, []Note{{UserID: uid, Title: "ok"}, {UserID: uid}})
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "items[1]") {
			t.Fatalf("%v", err)
		}
		ns, _ := s.ListNotes(ctx, uid, NoteFilter{Limit: 1000})
		if len(ns) != 0 {
			t.Fatalf("%d notes written by a failed batch", len(ns))
		}
	})
	t.Run("events", func(t *testing.T) {
		start := time.Now().Add(time.Hour)
		_, err := s.CreateEvents(ctx, []Event{
			{UserID: uid, Title: "ok", Start: start, End: start.Add(time.Hour)},
			{UserID: uid, Title: ""},
		})
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "items[1]") {
			t.Fatalf("%v", err)
		}
		es, _ := s.ListSchedule(ctx, uid, start.Add(-time.Hour), start.Add(3*time.Hour), "", ScheduleOptions{})
		if len(es.Occurrences) != 0 {
			t.Fatalf("%d events written by a failed batch", len(es.Occurrences))
		}
	})
}

func TestBatchCreateHappyPathKeepsOrderAndRules(t *testing.T) {
	ctx := context.Background()
	s, uid := newStore(t)
	due := time.Now().Add(time.Hour)
	out, err := s.CreateTasks(ctx, []Task{
		{UserID: uid, Title: "b", Tags: []string{"#X", "x"}, Due: &due},
		{UserID: uid, Title: "a"},
	})
	if err != nil || len(out) != 2 || out[0].Title != "b" || out[1].Title != "a" || out[0].ID == out[1].ID {
		t.Fatalf("%+v %v", out, err)
	}
	if len(out[0].Tags) != 1 || out[0].Tags[0] != "x" {
		t.Fatalf("the single path's tag rules apply: %v", out[0].Tags)
	}
	// Reads back through the single path, schedule item included.
	if _, err := s.GetTask(ctx, uid, out[0].ID); err != nil {
		t.Fatal(err)
	}
	sc, err := s.ListSchedule(ctx, uid, due.Add(-time.Hour), due.Add(time.Hour), "", ScheduleOptions{Tasks: true})
	if err != nil || len(sc.Occurrences) != 1 {
		t.Fatalf("schedule: %+v %v", sc, err)
	}
}

func TestBatchSizeLimits(t *testing.T) {
	ctx := context.Background()
	s, uid := newStore(t)
	mk := func(n int) []Note {
		ns := make([]Note, n)
		for i := range ns {
			ns[i] = Note{UserID: uid, Title: fmt.Sprintf("n%d", i)}
		}
		return ns
	}
	if _, err := s.CreateNotes(ctx, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := s.CreateNotes(ctx, mk(MaxBatch+1)); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "at most 200") {
		t.Fatalf("over: %v", err)
	}
	out, err := s.CreateNotes(ctx, mk(MaxBatch))
	if err != nil || len(out) != MaxBatch {
		t.Fatalf("exactly the cap: %d %v", len(out), err)
	}
	if err := s.DeleteNotes(ctx, uid, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty ids: %v", err)
	}
}

func TestBatchDeleteRollsBackOnUnknownIDAndRepeats(t *testing.T) {
	ctx := context.Background()
	s, uid := newStore(t)
	other, _ := s.EnsureUser(ctx, "bob")
	due := time.Now().Add(time.Hour)
	ts, err := s.CreateTasks(ctx, []Task{{UserID: uid, Title: "a", Due: &due}, {UserID: uid, Title: "b", Due: &due}})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.CreateTask(ctx, Task{UserID: other.ID, Title: "theirs"})
	if err != nil {
		t.Fatal(err)
	}

	for name, ids := range map[string][]string{
		"unknown id":   {ts[0].ID, "nope", ts[1].ID},
		"someone else": {ts[0].ID, theirs.ID},
		"repeated id":  {ts[0].ID, ts[1].ID, ts[0].ID},
		"empty id":     {ts[0].ID, ""},
	} {
		err := s.DeleteTasks(ctx, uid, ids)
		var ie *ItemError
		if !errors.As(err, &ie) {
			t.Fatalf("%s: want an ItemError, got %v", name, err)
		}
		if name == "repeated id" || name == "empty id" {
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("%s: %v", name, err)
			}
		} else if !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", name, err)
		}
		if n := countTasks(t, s, uid); n != 2 {
			t.Fatalf("%s: %d tasks left, the failed batch must delete nothing", name, n)
		}
		if _, err := s.GetTask(ctx, other.ID, theirs.ID); err != nil {
			t.Fatalf("%s: the other user's task is gone: %v", name, err)
		}
	}
	// The message names the id.
	err = s.DeleteTasks(ctx, uid, []string{ts[0].ID, "nope"})
	if err == nil || !strings.Contains(err.Error(), `ids[1] "nope"`) {
		t.Fatalf("%v", err)
	}
	// The schedule items (events) of the tasks survive the failed batch, and go with a good one.
	if sc, _ := s.ListSchedule(ctx, uid, due.Add(-time.Hour), due.Add(time.Hour), "", ScheduleOptions{Tasks: true}); len(sc.Occurrences) != 2 {
		t.Fatalf("schedule after a failed batch: %d", len(sc.Occurrences))
	}
	if err := s.DeleteTasks(ctx, uid, []string{ts[0].ID, ts[1].ID}); err != nil {
		t.Fatal(err)
	}
	if n := countTasks(t, s, uid); n != 0 {
		t.Fatalf("%d tasks left", n)
	}
	if sc, _ := s.ListSchedule(ctx, uid, due.Add(-time.Hour), due.Add(time.Hour), "", ScheduleOptions{Tasks: true}); len(sc.Occurrences) != 0 {
		t.Fatalf("schedule after a good batch: %d", len(sc.Occurrences))
	}
}

func TestBatchDeleteEventsAndNotesAndProjects(t *testing.T) {
	ctx := context.Background()
	s, uid := newStore(t)
	start := time.Now().Add(time.Hour)
	e1, _ := s.CreateEvent(ctx, Event{UserID: uid, Title: "e1", Start: start, End: start.Add(time.Hour)})
	due := time.Now().Add(2 * time.Hour)
	tk, _ := s.CreateTask(ctx, Task{UserID: uid, Title: "t", Due: &due})
	n1, _ := s.CreateNote(ctx, Note{UserID: uid, Title: "n1"})

	// A to-do's schedule item deletes the to-do, in the same transaction.
	sc, _ := s.ListSchedule(ctx, uid, start.Add(-time.Hour), start.Add(4*time.Hour), "", ScheduleOptions{Tasks: true})
	var taskEvent string
	for _, it := range sc.Occurrences {
		if it.Event.TaskID == tk.ID {
			taskEvent = it.Event.ID
		}
	}
	if taskEvent == "" {
		t.Fatalf("no schedule item for the task: %+v", sc.Occurrences)
	}
	if err := s.DeleteEvents(ctx, uid, []string{e1.ID, taskEvent}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTask(ctx, uid, tk.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the to-do should be gone: %v", err)
	}
	if err := s.DeleteNotes(ctx, uid, []string{n1.ID, "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := s.GetNote(ctx, uid, n1.ID); err != nil {
		t.Fatalf("the note must survive a failed batch: %v", err)
	}

	// Projects, with their items.
	p1, err := s.CreateProject(ctx, Project{UserID: uid, Title: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := s.CreateProject(ctx, Project{UserID: uid, Title: "p2"})
	pn, _ := s.CreateNote(ctx, Note{UserID: uid, Title: "in p1", ProjectID: p1.ID})
	if err := s.DeleteProjects(ctx, uid, []string{p1.ID, "nope"}, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := s.GetNote(ctx, uid, pn.ID); err != nil {
		t.Fatalf("a failed batch must not delete the project's notes: %v", err)
	}
	if err := s.DeleteProjects(ctx, uid, []string{p1.ID, p2.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetNote(ctx, uid, pn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete_items: %v", err)
	}
}

// The store has one connection: a batch that runs a statement outside its
// transaction would hang. This would time out rather than fail, so give it a deadline.
func TestBatchDoesNotDeadlock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, uid := newStore(t)
	p, _ := s.CreateProject(ctx, Project{UserID: uid, Title: "p"})
	done := make(chan error, 1)
	go func() {
		due := time.Now().Add(time.Hour)
		_, err := s.CreateTasks(ctx, []Task{{UserID: uid, Title: "a", ProjectID: p.ID, Due: &due}, {UserID: uid, Title: "b", ProjectID: p.ID}})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("batch create hung")
	}
}
