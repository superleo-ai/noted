package server_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func taskCount(t *testing.T, cal pb.CalendarServiceClient, who string) int {
	t.Helper()
	r, err := cal.ListTasks(as(who), &pb.ListTasksRequest{Filter: pb.ListTasksRequest_FILTER_ALL, PageSize: 500})
	if err != nil {
		t.Fatal(err)
	}
	return len(r.Tasks)
}

func wantStatus(t *testing.T, err error, c codes.Code, contains string) {
	t.Helper()
	if code(err) != c || !strings.Contains(status.Convert(err).Message(), contains) {
		t.Fatalf("want %v containing %q, got %v", c, contains, err)
	}
}

func TestBatchTasksRPC(t *testing.T) {
	e := start(t, nil, false)
	cal := pb.NewCalendarServiceClient(e.conn(t))
	due := timestamppb.Now()

	// Happy path: created in request order, with ids, and visible through the single-item reads.
	made, err := cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: []*pb.Task{
		{Title: "first", DueTime: due}, {Title: "second", Tags: []string{"x"}}, {Title: "third"},
	}})
	if err != nil || len(made.Tasks) != 3 || made.Tasks[0].Title != "first" || made.Tasks[1].Title != "second" || made.Tasks[2].Title != "third" {
		t.Fatalf("%v %v", made, err)
	}
	for _, tk := range made.Tasks {
		if tk.Id == "" {
			t.Fatal("no id")
		}
		if _, err := cal.GetTask(as(e.alice), &pb.GetTaskRequest{Id: tk.Id}); err != nil {
			t.Fatal(err)
		}
	}

	// One bad item: InvalidArgument naming it, nothing written.
	before := taskCount(t, cal, e.alice)
	_, err = cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: []*pb.Task{{Title: "ok"}, {Title: "ok2"}, {Title: ""}}})
	wantStatus(t, err, codes.InvalidArgument, "items[2]")
	_, err = cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: []*pb.Task{{Title: "ok"}, {Title: "in a project that is not there", ProjectId: "nope"}}})
	if code(err) == codes.OK || !strings.Contains(err.Error(), "items[1]") {
		t.Fatalf("a bad project: %v", err)
	}
	_, err = cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: []*pb.Task{{Title: "ok"}, nil}})
	wantStatus(t, err, codes.InvalidArgument, "items[1]")
	if n := taskCount(t, cal, e.alice); n != before {
		t.Fatalf("%d tasks, had %d: a failed batch wrote something", n, before)
	}

	// Limits.
	_, err = cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{})
	wantStatus(t, err, codes.InvalidArgument, "empty")
	over := make([]*pb.Task, 201)
	for i := range over {
		over[i] = &pb.Task{Title: fmt.Sprintf("t%d", i)}
	}
	_, err = cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: over})
	wantStatus(t, err, codes.InvalidArgument, "at most 200")
	if r, err := cal.BatchCreateTasks(as(e.alice), &pb.BatchCreateTasksRequest{Tasks: over[:200]}); err != nil || len(r.Tasks) != 200 {
		t.Fatalf("exactly 200: %v", err)
	}
	_, err = cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: make([]string, 201)})
	wantStatus(t, err, codes.InvalidArgument, "at most 200")

	// Auth is required.
	if _, err := cal.BatchDeleteTasks(context.Background(), &pb.BatchDeleteTasksRequest{Ids: []string{"x"}}); code(err) != codes.Unauthenticated {
		t.Fatalf("no token: %v", err)
	}

	// Delete: unknown id, repeated id, and the other user's id all fail the lot.
	bobs, _ := cal.CreateTask(as(e.bob), &pb.CreateTaskRequest{Task: &pb.Task{Title: "bob's"}})
	n := taskCount(t, cal, e.alice)
	ids := []string{made.Tasks[0].Id, made.Tasks[1].Id}
	_, err = cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: []string{ids[0], "nope", ids[1]}})
	wantStatus(t, err, codes.NotFound, `ids[1] "nope"`)
	_, err = cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: []string{ids[0], ids[0]}})
	wantStatus(t, err, codes.InvalidArgument, "listed twice")
	_, err = cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: []string{ids[0], bobs.Id}})
	wantStatus(t, err, codes.NotFound, bobs.Id)
	_, err = cal.BatchDeleteTasks(as(e.bob), &pb.BatchDeleteTasksRequest{Ids: []string{bobs.Id, ids[0]}})
	wantStatus(t, err, codes.NotFound, ids[0])
	if got := taskCount(t, cal, e.alice); got != n {
		t.Fatalf("alice has %d tasks, had %d: a failed batch deleted something", got, n)
	}
	if _, err := cal.GetTask(as(e.bob), &pb.GetTaskRequest{Id: bobs.Id}); err != nil {
		t.Fatalf("bob's task was deleted by a failed batch: %v", err)
	}
	if _, err := cal.GetTask(as(e.alice), &pb.GetTaskRequest{Id: ids[0]}); err != nil {
		t.Fatal(err)
	}

	// A good delete: the ids come back in request order, the schedule item goes with the task.
	del, err := cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: []string{ids[1], ids[0]}})
	if err != nil || len(del.DeletedIds) != 2 || del.DeletedIds[0] != ids[1] || del.DeletedIds[1] != ids[0] {
		t.Fatalf("%v %v", del, err)
	}
	for _, id := range ids {
		if _, err := cal.GetTask(as(e.alice), &pb.GetTaskRequest{Id: id}); code(err) != codes.NotFound {
			t.Fatalf("task %s still there: %v", id, err)
		}
	}
	if _, err := cal.BatchDeleteTasks(as(e.alice), &pb.BatchDeleteTasksRequest{Ids: ids}); code(err) != codes.NotFound {
		t.Fatalf("deleting twice: %v", err)
	}
}

func TestBatchEventsAndNotesRPC(t *testing.T) {
	e := start(t, nil, false)
	conn := e.conn(t)
	cal, notes := pb.NewCalendarServiceClient(conn), pb.NewNoteServiceClient(conn)
	start := timestamppb.Now()

	evs, err := cal.BatchCreateEvents(as(e.alice), &pb.BatchCreateEventsRequest{Events: []*pb.Event{
		{Title: "a", StartTime: start}, {Title: "b", StartTime: start},
	}})
	if err != nil || len(evs.Events) != 2 || evs.Events[0].Title != "a" {
		t.Fatalf("%v %v", evs, err)
	}
	_, err = cal.BatchCreateEvents(as(e.alice), &pb.BatchCreateEventsRequest{Events: []*pb.Event{{Title: "c", StartTime: start}, {Title: "", StartTime: start}}})
	wantStatus(t, err, codes.InvalidArgument, "items[1]")

	ns, err := notes.BatchCreateNotes(as(e.alice), &pb.BatchCreateNotesRequest{Notes: []*pb.Note{{Title: "n1"}, {Title: "n2", Tags: []string{"t"}}}})
	if err != nil || len(ns.Notes) != 2 {
		t.Fatalf("%v %v", ns, err)
	}
	_, err = notes.BatchCreateNotes(as(e.alice), &pb.BatchCreateNotesRequest{Notes: []*pb.Note{{Title: "n3"}, {}}})
	wantStatus(t, err, codes.InvalidArgument, "items[1]")
	if l, _ := notes.ListNotes(as(e.alice), &pb.ListNotesRequest{PageSize: 100}); len(l.Notes) != 2 {
		t.Fatalf("%d notes: a failed batch wrote one", len(l.Notes))
	}

	// Bob cannot touch alice's events or notes through a batch, and a failed batch deletes nothing of his.
	bn, _ := notes.CreateNote(as(e.bob), &pb.CreateNoteRequest{Note: &pb.Note{Title: "bob"}})
	_, err = notes.BatchDeleteNotes(as(e.bob), &pb.BatchDeleteNotesRequest{Ids: []string{bn.Id, ns.Notes[0].Id}})
	wantStatus(t, err, codes.NotFound, ns.Notes[0].Id)
	if _, err := notes.GetNote(as(e.bob), &pb.GetNoteRequest{Id: bn.Id}); err != nil {
		t.Fatalf("bob's note: %v", err)
	}
	_, err = cal.BatchDeleteEvents(as(e.bob), &pb.BatchDeleteEventsRequest{Ids: []string{evs.Events[0].Id}})
	wantStatus(t, err, codes.NotFound, evs.Events[0].Id)

	if r, err := notes.BatchDeleteNotes(as(e.alice), &pb.BatchDeleteNotesRequest{Ids: []string{ns.Notes[1].Id, ns.Notes[0].Id}}); err != nil || len(r.DeletedIds) != 2 {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := notes.GetNote(as(e.alice), &pb.GetNoteRequest{Id: ns.Notes[0].Id}); code(err) != codes.NotFound {
		t.Fatalf("%v", err)
	}
	if r, err := cal.BatchDeleteEvents(as(e.alice), &pb.BatchDeleteEventsRequest{Ids: []string{evs.Events[1].Id, evs.Events[0].Id}}); err != nil || len(r.DeletedIds) != 2 {
		t.Fatalf("%v %v", r, err)
	}
}

// The batch deletes of the other kinds, with an unknown id undoing the lot.
func TestBatchDeleteOtherKindsRPC(t *testing.T) {
	e := start(t, nil, false)
	conn := e.conn(t)
	projs, goals, objs, tm := pb.NewProjectServiceClient(conn), pb.NewGoalServiceClient(conn), pb.NewObjectiveServiceClient(conn), pb.NewTimeServiceClient(conn)
	alarms, people := pb.NewAlarmServiceClient(conn), pb.NewPeopleServiceClient(conn)
	ctx := as(e.alice)

	p1, err := projs.CreateProject(ctx, &pb.CreateProjectRequest{Project: &pb.Project{Title: "p1"}})
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := projs.CreateProject(ctx, &pb.CreateProjectRequest{Project: &pb.Project{Title: "p2"}})
	_, err = projs.BatchDeleteProjects(ctx, &pb.BatchDeleteProjectsRequest{Ids: []string{p1.Id, "nope"}})
	wantStatus(t, err, codes.NotFound, `ids[1] "nope"`)
	if _, err := projs.GetProject(ctx, &pb.GetProjectRequest{Id: p1.Id}); err != nil {
		t.Fatalf("a failed batch deleted a project: %v", err)
	}
	if r, err := projs.BatchDeleteProjects(ctx, &pb.BatchDeleteProjectsRequest{Ids: []string{p1.Id, p2.Id}}); err != nil || len(r.DeletedIds) != 2 {
		t.Fatalf("%v %v", r, err)
	}

	g1, err := goals.CreateGoal(ctx, &pb.CreateGoalRequest{Goal: &pb.Goal{Title: "g1", Target: 2, Period: pb.GoalPeriod_GOAL_PERIOD_WEEK, Unit: "times"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = goals.BatchDeleteGoals(ctx, &pb.BatchDeleteGoalsRequest{Ids: []string{g1.Id, "nope"}})
	wantStatus(t, err, codes.NotFound, "nope")
	if _, err := goals.BatchDeleteGoals(ctx, &pb.BatchDeleteGoalsRequest{Ids: []string{g1.Id}}); err != nil {
		t.Fatal(err)
	}

	o1, err := objs.CreateObjective(ctx, &pb.CreateObjectiveRequest{Objective: &pb.Objective{Title: "o1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objs.BatchDeleteObjectives(ctx, &pb.BatchDeleteObjectivesRequest{Ids: []string{"nope"}}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := objs.BatchDeleteObjectives(ctx, &pb.BatchDeleteObjectivesRequest{Ids: []string{o1.Id}}); err != nil {
		t.Fatal(err)
	}
	if _, err := objs.BatchDeleteMeasurements(ctx, &pb.BatchDeleteMeasurementsRequest{Ids: []string{"nope"}}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := tm.BatchDeleteTimeEntries(ctx, &pb.BatchDeleteTimeEntriesRequest{Ids: []string{"nope"}}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := alarms.BatchDeleteAlarms(ctx, &pb.BatchDeleteAlarmsRequest{Ids: []string{"nope"}}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := people.BatchDeletePeople(ctx, &pb.BatchDeletePeopleRequest{Ids: []string{"nope"}}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"projects": func() error { _, e2 := projs.BatchDeleteProjects(ctx, &pb.BatchDeleteProjectsRequest{}); return e2 }(),
		"goals":    func() error { _, e2 := goals.BatchDeleteGoals(ctx, &pb.BatchDeleteGoalsRequest{}); return e2 }(),
		"people":   func() error { _, e2 := people.BatchDeletePeople(ctx, &pb.BatchDeletePeopleRequest{}); return e2 }(),
	} {
		if code(err) != codes.InvalidArgument {
			t.Fatalf("%s: an empty batch: %v", name, err)
		}
	}
}

// The MCP batch tools against the real server: one atomic RPC each.
func TestMCPBatchAtomicEndToEnd(t *testing.T) {
	e := start(t, nil, false)
	cs := mcpSession(t, e, e.alice)
	other := mcpSession(t, e, e.bob)

	_, sc, isErr := callS(t, cs, "create_task", map[string]any{
		"project_id": "", "tags": []any{"e2e"}, "priority": 2,
		"items": []any{map[string]any{"title": "one"}, map[string]any{"title": "two", "due": "2030-03-05T09:00:00+08:00"}, map[string]any{"title": "three"}},
	})
	if isErr {
		t.Fatalf("create_task batch: %v", sc)
	}
	res := arr(t, sc["results"])
	if len(res) != 3 || sc["succeeded"] != float64(3) || sc["failed"] != float64(0) {
		t.Fatalf("%v", sc)
	}
	var ids []any
	for i, r := range res {
		m := obj(t, r)
		if m["ok"] != true || m["index"] != float64(i) || m["id"] == "" {
			t.Fatalf("result %d: %v", i, m)
		}
		ids = append(ids, m["id"])
	}

	// A bad item: a tool error naming it, nothing created.
	text, _, isErr := callS(t, cs, "create_task", map[string]any{"items": []any{map[string]any{"title": "x"}, map[string]any{"title": "y", "due": "someday"}}})
	if !isErr || !strings.Contains(text, "items[1]") || !strings.Contains(text, "nothing was changed") {
		t.Fatalf("%v %s", isErr, text)
	}
	text, _, isErr = callS(t, cs, "create_task", map[string]any{"items": []any{map[string]any{"title": "x"}, map[string]any{"title": "y", "project_id": "no-such-project"}}})
	if !isErr || !strings.Contains(text, "items[1]") {
		t.Fatalf("%v %s", isErr, text)
	}
	_, sc, _ = callS(t, cs, "list_tasks", map[string]any{"state": "all", "limit": 100})
	if n := len(arr(t, sc["items"])); n != 3 {
		t.Fatalf("%d tasks, want 3: a failed batch created some", n)
	}

	// Delete: a mixed batch is refused whole, another user's id counts as unknown, then a good one goes through.
	text, _, isErr = callS(t, cs, "delete_task", map[string]any{"ids": []any{ids[0], "nope", ids[1]}})
	if !isErr || !strings.Contains(text, `ids[1] "nope"`) || !strings.Contains(text, "nothing was changed") {
		t.Fatalf("%v %s", isErr, text)
	}
	text, _, isErr = callS(t, other, "delete_task", map[string]any{"ids": []any{ids[0]}})
	if !isErr || !strings.Contains(text, ids[0].(string)) {
		t.Fatalf("bob deleted alice's task: %v %s", isErr, text)
	}
	text, _, isErr = callS(t, cs, "delete_task", map[string]any{"ids": []any{ids[0], ids[0]}})
	if !isErr || !strings.Contains(text, "listed twice") {
		t.Fatalf("%v %s", isErr, text)
	}
	_, sc, _ = callS(t, cs, "list_tasks", map[string]any{"state": "all", "limit": 100})
	if n := len(arr(t, sc["items"])); n != 3 {
		t.Fatalf("%d tasks, want 3: a failed batch deleted some", n)
	}
	_, sc, isErr = callS(t, cs, "delete_task", map[string]any{"ids": ids})
	if isErr || sc["succeeded"] != float64(3) || len(arr(t, sc["results"])) != 3 {
		t.Fatalf("%v %v", isErr, sc)
	}
	_, sc, _ = callS(t, cs, "list_tasks", map[string]any{"state": "all", "limit": 100})
	if n := len(arr(t, sc["items"])); n != 0 {
		t.Fatalf("%d tasks left", n)
	}

	// Events and notes.
	_, sc, isErr = callS(t, cs, "create_event", map[string]any{"location": "Office", "items": []any{
		map[string]any{"title": "e1", "start": "2030-03-05T09:00:00+08:00"}, map[string]any{"title": "e2", "start": "2030-03-06T09:00:00+08:00"}}})
	if isErr || len(arr(t, sc["results"])) != 2 {
		t.Fatalf("%v %v", isErr, sc)
	}
	eids := []any{obj(t, arr(t, sc["results"])[0])["id"], obj(t, arr(t, sc["results"])[1])["id"]}
	_, sc, isErr = callS(t, cs, "create_note", map[string]any{"items": []any{map[string]any{"title": "n1"}, map[string]any{"title": "n2"}}})
	if isErr || len(arr(t, sc["results"])) != 2 {
		t.Fatalf("%v %v", isErr, sc)
	}
	nids := []any{obj(t, arr(t, sc["results"])[0])["id"], obj(t, arr(t, sc["results"])[1])["id"]}
	if _, _, isErr := callS(t, cs, "delete_event", map[string]any{"ids": eids}); isErr {
		t.Fatal("delete_event batch")
	}
	if _, _, isErr := callS(t, cs, "delete_note", map[string]any{"ids": nids}); isErr {
		t.Fatal("delete_note batch")
	}

	// The cap, from the tool.
	big := make([]any, 201)
	for i := range big {
		big[i] = fmt.Sprintf("id%d", i)
	}
	if text, _, isErr := callS(t, cs, "delete_task", map[string]any{"ids": big}); !isErr || !strings.Contains(text, "at most 200") {
		t.Fatalf("%v %s", isErr, text)
	}
}
