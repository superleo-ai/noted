package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// storeConn is a tiny in-memory noted that speaks the Batch* RPCs the way the
// server does: all or nothing, an error that names the item, no repeated id.
// It records every request so a test can see what reached gRPC.
type storeConn struct {
	mu          sync.Mutex
	known       map[string]bool
	n           int
	tasks       []*pb.Task
	events      []*pb.Event
	notes       []*pb.Note
	calls       []string // method of each call, in order
	failOn      string   // a title the batch create RPCs reject
	deleteItems []bool
	people      map[string]string // name -> id
}

func newStore(ids ...string) *storeConn {
	c := &storeConn{known: map[string]bool{}, people: map[string]string{}}
	for _, id := range ids {
		c.known[id] = true
	}
	return c
}

func (c *storeConn) newID(prefix string) string {
	c.n++
	id := fmt.Sprintf("%s%d", prefix, c.n)
	c.known[id] = true
	return id
}

func (c *storeConn) batchDelete(ids []string) (*pb.BatchDeleteResponse, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return nil, status.Error(codes.InvalidArgument, "bad size")
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			return nil, status.Errorf(codes.InvalidArgument, "ids[%d] %q: listed twice", i, id)
		}
		seen[id] = true
		if !c.known[id] {
			return nil, status.Errorf(codes.NotFound, "ids[%d] %q: not found", i, id)
		}
	}
	for _, id := range ids {
		delete(c.known, id)
	}
	return &pb.BatchDeleteResponse{DeletedIds: ids}, nil
}

func (c *storeConn) Invoke(_ context.Context, method string, req, reply any, _ ...grpc.CallOption) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if method != pb.AIService_GetStatus_FullMethodName {
		c.calls = append(c.calls, method)
	}
	var out proto.Message
	var err error
	switch method {
	case pb.AIService_GetStatus_FullMethodName:
		out = &pb.GetStatusResponse{Chat: true}
	case pb.CalendarService_CreateTask_FullMethodName:
		tk := proto.Clone(req.(*pb.CreateTaskRequest).Task).(*pb.Task)
		tk.Id = c.newID("t")
		c.tasks = append(c.tasks, tk)
		out = tk
	case pb.CalendarService_CreateEvent_FullMethodName:
		ev := proto.Clone(req.(*pb.CreateEventRequest).Event).(*pb.Event)
		ev.Id = c.newID("e")
		c.events = append(c.events, ev)
		out = ev
	case pb.NoteService_CreateNote_FullMethodName:
		n := proto.Clone(req.(*pb.CreateNoteRequest).Note).(*pb.Note)
		n.Id = c.newID("n")
		c.notes = append(c.notes, n)
		out = n
	case pb.CalendarService_BatchCreateTasks_FullMethodName:
		r := &pb.BatchCreateTasksResponse{}
		for i, tk := range req.(*pb.BatchCreateTasksRequest).Tasks {
			if tk.Title == c.failOn {
				return status.Errorf(codes.InvalidArgument, "items[%d]: bad title", i)
			}
		}
		for _, tk := range req.(*pb.BatchCreateTasksRequest).Tasks {
			tk = proto.Clone(tk).(*pb.Task)
			tk.Id = c.newID("t")
			c.tasks = append(c.tasks, tk)
			r.Tasks = append(r.Tasks, tk)
		}
		out = r
	case pb.CalendarService_BatchCreateEvents_FullMethodName:
		r := &pb.BatchCreateEventsResponse{}
		for _, ev := range req.(*pb.BatchCreateEventsRequest).Events {
			ev = proto.Clone(ev).(*pb.Event)
			ev.Id = c.newID("e")
			c.events = append(c.events, ev)
			r.Events = append(r.Events, ev)
		}
		out = r
	case pb.NoteService_BatchCreateNotes_FullMethodName:
		r := &pb.BatchCreateNotesResponse{}
		for _, n := range req.(*pb.BatchCreateNotesRequest).Notes {
			n = proto.Clone(n).(*pb.Note)
			n.Id = c.newID("n")
			c.notes = append(c.notes, n)
			r.Notes = append(r.Notes, n)
		}
		out = r
	case pb.CalendarService_DeleteTask_FullMethodName:
		out, err = c.single(req.(*pb.DeleteTaskRequest).Id)
	case pb.CalendarService_DeleteEvent_FullMethodName:
		out, err = c.single(req.(*pb.DeleteEventRequest).Id)
	case pb.NoteService_DeleteNote_FullMethodName:
		out, err = c.single(req.(*pb.DeleteNoteRequest).Id)
	case pb.ProjectService_DeleteProject_FullMethodName:
		out, err = c.single(req.(*pb.DeleteProjectRequest).Id)
	case pb.CalendarService_BatchDeleteTasks_FullMethodName:
		out, err = c.batchDelete(req.(*pb.BatchDeleteTasksRequest).Ids)
	case pb.CalendarService_BatchDeleteEvents_FullMethodName:
		out, err = c.batchDelete(req.(*pb.BatchDeleteEventsRequest).Ids)
	case pb.NoteService_BatchDeleteNotes_FullMethodName:
		out, err = c.batchDelete(req.(*pb.BatchDeleteNotesRequest).Ids)
	case pb.ProjectService_BatchDeleteProjects_FullMethodName:
		r := req.(*pb.BatchDeleteProjectsRequest)
		c.deleteItems = append(c.deleteItems, r.DeleteItems)
		out, err = c.batchDelete(r.Ids)
	case pb.PeopleService_GetPerson_FullMethodName:
		name := req.(*pb.GetPersonRequest).Name
		id, ok := c.people[name]
		if !ok {
			return status.Error(codes.NotFound, "not found")
		}
		out = &pb.Person{Id: id, Name: name}
	case pb.PeopleService_BatchDeletePeople_FullMethodName:
		out, err = c.batchDelete(req.(*pb.BatchDeletePeopleRequest).Ids)
	default:
		return fmt.Errorf("unexpected call %s", method)
	}
	if err != nil {
		return err
	}
	proto.Merge(reply.(proto.Message), out)
	return nil
}

func (c *storeConn) single(id string) (proto.Message, error) {
	if !c.known[id] {
		return nil, status.Error(codes.NotFound, "not found")
	}
	delete(c.known, id)
	return &emptypb.Empty{}, nil
}

func (*storeConn) NewStream(context.Context, *grpc.StreamDesc, string, ...grpc.CallOption) (grpc.ClientStream, error) {
	return nil, fmt.Errorf("no streams")
}

func batchSession(t *testing.T, c *storeConn) *mcp.ClientSession {
	t.Helper()
	srv, err := New(context.Background(), c, shanghai, "test")
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.Run(ctx, st)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

type batchReply struct {
	Results   []batchResult `json:"results"`
	Succeeded int           `json:"succeeded"`
	Failed    int           `json:"failed"`
	Deleted   string        `json:"deleted"`
	ID        string        `json:"id"`
	Title     string        `json:"title"`
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (*mcp.CallToolResult, batchReply) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	var r batchReply
	if !res.IsError {
		raw, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatalf("%s: %v: %s", tool, err, raw)
		}
	}
	return res, r
}

func errText0(res *mcp.CallToolResult) string {
	if len(res.Content) == 0 {
		return ""
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func ids(n int, prefix string) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i+1)
	}
	return out
}

// batchCalls counts the calls that were Batch RPCs.
func batchCalls(c *storeConn) int {
	n := 0
	for _, m := range c.calls {
		if strings.Contains(m, "/Batch") {
			n++
		}
	}
	return n
}

func TestBatchDelete(t *testing.T) {
	tools := []string{"delete_task", "delete_event", "delete_note", "delete_project"}
	for _, tool := range tools {
		t.Run(tool, func(t *testing.T) {
			t.Run("happy path is one atomic call", func(t *testing.T) {
				c := newStore("a", "b", "c")
				res, r := call(t, batchSession(t, c), tool, map[string]any{"ids": []any{"a", "b", "c"}})
				if res.IsError || r.Succeeded != 3 || r.Failed != 0 || len(r.Results) != 3 {
					t.Fatalf("%+v %s", r, errText0(res))
				}
				for i, x := range r.Results {
					if !x.OK || x.Index != i {
						t.Fatalf("result %d: %+v", i, x)
					}
				}
				if len(c.known) != 0 || batchCalls(c) != 1 || len(c.calls) != 1 {
					t.Fatalf("left %v, calls %v", c.known, c.calls)
				}
			})
			t.Run("an unknown id fails the lot and names it", func(t *testing.T) {
				c := newStore("a", "c")
				res, _ := call(t, batchSession(t, c), tool, map[string]any{"ids": []any{"a", "nope", "c"}})
				txt := errText0(res)
				if !res.IsError || !strings.Contains(txt, `ids[1] "nope"`) || !strings.Contains(txt, "not found") || !strings.Contains(txt, "atomic") {
					t.Fatalf("%v %s", res.IsError, txt)
				}
				if len(c.known) != 2 {
					t.Fatalf("nothing may be deleted: %v", c.known)
				}
			})
			t.Run("a repeated id is rejected", func(t *testing.T) {
				c := newStore("a")
				res, _ := call(t, batchSession(t, c), tool, map[string]any{"ids": []any{"a", "a"}})
				if !res.IsError || !strings.Contains(errText0(res), "listed twice") || len(c.known) != 1 {
					t.Fatalf("%v %s", res.IsError, errText0(res))
				}
			})
			t.Run("limit", func(t *testing.T) {
				c := newStore()
				res, _ := call(t, batchSession(t, c), tool, map[string]any{"ids": ids(maxBatch+1, "i")})
				if !res.IsError || !strings.Contains(errText0(res), "at most 200") || len(c.calls) != 0 {
					t.Fatalf("over the cap: %v %s, calls %v", res.IsError, errText0(res), c.calls)
				}
				all := make([]string, maxBatch)
				for i := range all {
					all[i] = fmt.Sprintf("i%d", i+1)
				}
				c = newStore(all...)
				res, r := call(t, batchSession(t, c), tool, map[string]any{"ids": ids(maxBatch, "i")})
				if res.IsError || r.Succeeded != maxBatch {
					t.Fatalf("exactly the cap: %v %+v", res.IsError, r.Succeeded)
				}
			})
			t.Run("single form unchanged", func(t *testing.T) {
				c := newStore("a")
				res, r := call(t, batchSession(t, c), tool, map[string]any{"id": "a"})
				if res.IsError || r.Deleted != "a" || r.Results != nil || !strings.HasPrefix(errText0(res), "deleted ") || batchCalls(c) != 0 {
					t.Fatalf("%+v %s", r, errText0(res))
				}
				res, _ = call(t, batchSession(t, c), tool, map[string]any{"id": "a"})
				if !res.IsError || !strings.Contains(errText0(res), "not found") {
					t.Fatalf("a missing single id stays an error: %s", errText0(res))
				}
			})
			t.Run("exactly one of id and ids", func(t *testing.T) {
				for name, args := range map[string]map[string]any{
					"both":      {"id": "a", "ids": []any{"b"}},
					"neither":   {},
					"empty ids": {"ids": []any{}},
				} {
					c := newStore("a", "b")
					res, _ := call(t, batchSession(t, c), tool, args)
					if !res.IsError || len(c.calls) != 0 {
						t.Fatalf("%s: %v %s", name, res.IsError, errText0(res))
					}
				}
			})
		})
	}
}

func TestBatchDeleteProjectPassesDeleteItems(t *testing.T) {
	c := newStore("a", "b")
	_, r := call(t, batchSession(t, c), "delete_project", map[string]any{"ids": []any{"a", "b"}, "delete_items": true})
	if r.Succeeded != 2 || len(c.deleteItems) != 1 || !c.deleteItems[0] {
		t.Fatalf("%+v %v", r, c.deleteItems)
	}
}

func TestBatchDeletePeopleByNames(t *testing.T) {
	c := newStore("p1", "p2")
	c.people["Ann"], c.people["Bob"] = "p1", "p2"
	cs := batchSession(t, c)
	res, _ := call(t, cs, "delete_person", map[string]any{"names": []any{"Ann", "Zed"}})
	if !res.IsError || !strings.Contains(errText0(res), `names[1] "Zed"`) || len(c.known) != 2 {
		t.Fatalf("%v %s", res.IsError, errText0(res))
	}
	res, r := call(t, cs, "delete_person", map[string]any{"names": []any{"Ann", "Bob"}})
	if res.IsError || r.Succeeded != 2 || len(c.known) != 0 {
		t.Fatalf("%+v %s", r, errText0(res))
	}
	res, _ = call(t, cs, "delete_person", map[string]any{"id": "x", "ids": []any{"y"}})
	if !res.IsError {
		t.Fatal("id with ids")
	}
}

func TestCreateBatch(t *testing.T) {
	t.Run("tasks share top-level fields, items override", func(t *testing.T) {
		c := newStore()
		res, r := call(t, batchSession(t, c), "create_task", map[string]any{
			"project_id": "p1", "space": "work", "tags": []any{"trip"},
			"items": []any{
				map[string]any{"title": "Visa", "due": "2030-03-05T09:00:00+08:00"},
				map[string]any{"title": "Tickets", "project_id": "p2"},
				map[string]any{"title": "Hotel", "priority": 3},
			},
		})
		if res.IsError || r.Succeeded != 3 || r.Failed != 0 {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		for i, x := range r.Results {
			if !x.OK || x.Index != i || x.ID == "" || x.Link != "noted://task/"+x.ID {
				t.Fatalf("result %d: %+v", i, x)
			}
		}
		if len(c.tasks) != 3 || batchCalls(c) != 1 || len(c.calls) != 1 {
			t.Fatalf("%d tasks, calls %v", len(c.tasks), c.calls)
		}
		if c.tasks[0].ProjectId != "p1" || c.tasks[1].ProjectId != "p2" || c.tasks[2].ProjectId != "p1" {
			t.Fatalf("project ids: %q %q %q", c.tasks[0].ProjectId, c.tasks[1].ProjectId, c.tasks[2].ProjectId)
		}
		if c.tasks[0].Space != pb.Space_SPACE_WORK || len(c.tasks[2].Tags) != 1 || c.tasks[2].Priority != pb.Priority_PRIORITY_HIGH || c.tasks[0].DueTime == nil || c.tasks[1].DueTime != nil {
			t.Fatalf("shared fields: %+v", c.tasks)
		}
	})
	t.Run("one bad item fails the whole batch, nothing is sent", func(t *testing.T) {
		for name, items := range map[string][]any{
			"no title":    {map[string]any{"title": "ok1"}, map[string]any{}},
			"bad time":    {map[string]any{"title": "ok1"}, map[string]any{"due": "not a time", "title": "x"}},
			"bad space":   {map[string]any{"title": "ok1"}, map[string]any{"title": "x", "space": "moon"}},
			"server says": {map[string]any{"title": "ok1"}, map[string]any{"title": "bad"}},
		} {
			c := newStore()
			c.failOn = "bad"
			res, _ := call(t, batchSession(t, c), "create_task", map[string]any{"items": items})
			if !res.IsError || !strings.Contains(errText0(res), "items[1]") || !strings.Contains(errText0(res), "atomic") || len(c.tasks) != 0 {
				t.Fatalf("%s: %v %s (%d tasks)", name, res.IsError, errText0(res), len(c.tasks))
			}
		}
	})
	t.Run("events", func(t *testing.T) {
		c := newStore()
		res, r := call(t, batchSession(t, c), "create_event", map[string]any{
			"project_id": "p1", "location": "Office",
			"items": []any{
				map[string]any{"title": "A", "start": "2030-03-05T09:00:00+08:00"},
				map[string]any{"title": "C", "start": "2030-03-06T09:00:00+08:00", "location": "Cafe"},
			},
		})
		if res.IsError || r.Succeeded != 2 {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		if len(c.events) != 2 || c.events[0].Location != "Office" || c.events[1].Location != "Cafe" || c.events[1].ProjectId != "p1" || c.events[0].TimeZone != "Asia/Shanghai" {
			t.Fatalf("%+v", c.events)
		}
		c = newStore()
		res, _ = call(t, batchSession(t, c), "create_event", map[string]any{"items": []any{
			map[string]any{"title": "A", "start": "2030-03-05T09:00:00+08:00"}, map[string]any{"title": "B"}}})
		if !res.IsError || !strings.Contains(errText0(res), "items[1]") || !strings.Contains(errText0(res), "start is required") || len(c.events) != 0 {
			t.Fatalf("%v %s", res.IsError, errText0(res))
		}
	})
	t.Run("notes", func(t *testing.T) {
		c := newStore()
		res, r := call(t, batchSession(t, c), "create_note", map[string]any{
			"tags": []any{"x"}, "items": []any{map[string]any{"title": "one", "content": "a"}, map[string]any{"title": "two"}},
		})
		if res.IsError || r.Succeeded != 2 || len(c.notes) != 2 || c.notes[1].Tags[0] != "x" || c.notes[0].Content != "a" {
			t.Fatalf("%+v %s %+v", r, errText0(res), c.notes)
		}
	})
	for _, tool := range []string{"create_task", "create_event", "create_note"} {
		t.Run(tool+" limit and empty", func(t *testing.T) {
			item := map[string]any{"title": "t"}
			if tool == "create_event" {
				item["start"] = "2030-03-05T09:00:00+08:00"
			}
			over := make([]any, maxBatch+1)
			for i := range over {
				over[i] = item
			}
			c := newStore()
			res, _ := call(t, batchSession(t, c), tool, map[string]any{"items": over})
			if !res.IsError || !strings.Contains(errText0(res), "at most 200") || len(c.calls) != 0 {
				t.Fatalf("over the cap: %v %s", res.IsError, errText0(res))
			}
			res, _ = call(t, batchSession(t, c), tool, map[string]any{"items": over[:maxBatch]})
			if res.IsError || len(c.tasks)+len(c.events)+len(c.notes) != maxBatch {
				t.Fatalf("exactly the cap: %v %s", res.IsError, errText0(res))
			}
			res, _ = call(t, batchSession(t, c), tool, map[string]any{"items": []any{}})
			if !res.IsError || !strings.Contains(errText0(res), "empty") {
				t.Fatalf("empty items: %v %s", res.IsError, errText0(res))
			}
			res, _ = call(t, batchSession(t, c), tool, map[string]any{"title": "shared", "items": []any{item}})
			if !res.IsError || !strings.Contains(errText0(res), "own title") {
				t.Fatalf("top-level title with items: %v %s", res.IsError, errText0(res))
			}
		})
	}
	t.Run("single form unchanged", func(t *testing.T) {
		c := newStore()
		cs := batchSession(t, c)
		res, r := call(t, cs, "create_task", map[string]any{"title": "Solo", "project_id": "p1", "priority": 2})
		if res.IsError || r.ID != "t1" || r.Title != "Solo" || r.Results != nil || !strings.Contains(errText0(res), `"t1"`) {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		if len(c.tasks) != 1 || c.tasks[0].ProjectId != "p1" || batchCalls(c) != 0 {
			t.Fatalf("%+v", c.tasks)
		}
		res, r = call(t, cs, "create_event", map[string]any{"title": "Solo", "start": "2030-03-05T09:00:00+08:00"})
		if res.IsError || r.ID != "e2" {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		res, r = call(t, cs, "create_note", map[string]any{"title": "Solo"})
		if res.IsError || r.ID != "n3" {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		res, _ = call(t, cs, "create_task", map[string]any{})
		if !res.IsError || !strings.Contains(errText0(res), "title is required") {
			t.Fatalf("a task without a title: %v %s", res.IsError, errText0(res))
		}
	})
}

func TestBatchToolsAreDocumented(t *testing.T) {
	cs := batchSession(t, newStore())
	l, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"delete_task": "ids", "delete_event": "ids", "delete_note": "ids", "delete_alarm": "ids", "delete_goal": "ids",
		"delete_objective": "ids", "delete_reading": "ids", "delete_time_entry": "ids", "delete_project": "ids", "delete_person": "ids",
		"create_task": "items", "create_event": "items", "create_note": "items",
	}
	seen := 0
	for _, tl := range l.Tools {
		field, ok := want[tl.Name]
		if !ok {
			continue
		}
		seen++
		raw, _ := json.Marshal(tl.InputSchema)
		if !strings.Contains(tl.Description, field) || !strings.Contains(tl.Description, "atomic") || strings.Contains(tl.Description, "not atomic") || !strings.Contains(string(raw), `"`+field+`"`) {
			t.Errorf("%s: description or input schema does not carry %s: %s", tl.Name, field, tl.Description)
		}
		if strings.HasPrefix(tl.Name, "create_") {
			// title is optional in the schema (a batch gives it per item) so the single form is checked in code
			var s struct {
				Required []string `json:"required"`
			}
			json.Unmarshal(raw, &s)
			for _, r := range s.Required {
				if r == "title" {
					t.Errorf("%s: title must not be schema-required", tl.Name)
				}
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("found %d of %d batch tools", seen, len(want))
	}
}
