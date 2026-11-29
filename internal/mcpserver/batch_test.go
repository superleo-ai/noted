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

// storeConn is a tiny in-memory noted: it creates items with sequential ids,
// deletes known ids and answers NotFound for the others, and records every
// request so a test can see what reached gRPC.
type storeConn struct {
	mu          sync.Mutex
	known       map[string]bool
	n           int
	tasks       []*pb.Task
	events      []*pb.Event
	notes       []*pb.Note
	deletes     []string
	failOn      string // a task title that CreateTask rejects
	deleteItems []bool
}

func newStore(ids ...string) *storeConn {
	c := &storeConn{known: map[string]bool{}}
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

func (c *storeConn) del(id string) error {
	c.deletes = append(c.deletes, id)
	if !c.known[id] {
		return status.Error(codes.NotFound, "not found")
	}
	delete(c.known, id)
	return nil
}

func (c *storeConn) Invoke(_ context.Context, method string, req, reply any, _ ...grpc.CallOption) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out proto.Message
	switch method {
	case pb.AIService_GetStatus_FullMethodName:
		out = &pb.GetStatusResponse{Chat: true}
	case pb.CalendarService_CreateTask_FullMethodName:
		tk := proto.Clone(req.(*pb.CreateTaskRequest).Task).(*pb.Task)
		if tk.Title == c.failOn {
			return status.Error(codes.InvalidArgument, "bad title")
		}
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
	case pb.CalendarService_DeleteTask_FullMethodName:
		if err := c.del(req.(*pb.DeleteTaskRequest).Id); err != nil {
			return err
		}
		out = &emptypb.Empty{}
	case pb.CalendarService_DeleteEvent_FullMethodName:
		if err := c.del(req.(*pb.DeleteEventRequest).Id); err != nil {
			return err
		}
		out = &emptypb.Empty{}
	case pb.NoteService_DeleteNote_FullMethodName:
		if err := c.del(req.(*pb.DeleteNoteRequest).Id); err != nil {
			return err
		}
		out = &emptypb.Empty{}
	case pb.ProjectService_DeleteProject_FullMethodName:
		c.deleteItems = append(c.deleteItems, req.(*pb.DeleteProjectRequest).DeleteItems)
		if err := c.del(req.(*pb.DeleteProjectRequest).Id); err != nil {
			return err
		}
		out = &emptypb.Empty{}
	default:
		return fmt.Errorf("unexpected call %s", method)
	}
	proto.Merge(reply.(proto.Message), out)
	return nil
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

func TestBatchDelete(t *testing.T) {
	tools := []struct{ tool, prefix string }{
		{"delete_task", "x"}, {"delete_event", "x"}, {"delete_note", "x"}, {"delete_project", "x"},
	}
	for _, tc := range tools {
		t.Run(tc.tool, func(t *testing.T) {
			t.Run("happy path", func(t *testing.T) {
				c := newStore("a", "b", "c")
				res, r := call(t, batchSession(t, c), tc.tool, map[string]any{"ids": []any{"a", "b", "c"}})
				if res.IsError || r.Succeeded != 3 || r.Failed != 0 || len(r.Results) != 3 {
					t.Fatalf("%+v %s", r, errText0(res))
				}
				for i, x := range r.Results {
					if !x.OK || x.Index != i || x.Error != "" {
						t.Fatalf("result %d: %+v", i, x)
					}
				}
				if len(c.known) != 0 {
					t.Fatalf("left %v", c.known)
				}
			})
			t.Run("unknown ids are reported and the rest still go", func(t *testing.T) {
				c := newStore("a", "c")
				res, r := call(t, batchSession(t, c), tc.tool, map[string]any{"ids": []any{"a", "nope", "c", "a"}})
				if res.IsError || r.Succeeded != 2 || r.Failed != 2 {
					t.Fatalf("%+v %s", r, errText0(res))
				}
				if x := r.Results[1]; x.OK || x.ID != "nope" || !strings.Contains(x.Error, "NotFound") {
					t.Fatalf("unknown id: %+v", x)
				}
				if x := r.Results[3]; x.OK || !strings.Contains(x.Error, "twice") {
					t.Fatalf("repeated id: %+v", x)
				}
				if !strings.Contains(errText0(res), "nope") {
					t.Fatalf("the text must name the failure too: %s", errText0(res))
				}
				if len(c.known) != 0 {
					t.Fatalf("a and c should be gone: %v", c.known)
				}
			})
			t.Run("limit", func(t *testing.T) {
				c := newStore()
				res, _ := call(t, batchSession(t, c), tc.tool, map[string]any{"ids": ids(maxBatch+1, "i")})
				if !res.IsError || !strings.Contains(errText0(res), "at most 200") || len(c.deletes) != 0 {
					t.Fatalf("over the cap: %v %s, %d calls", res.IsError, errText0(res), len(c.deletes))
				}
				c = newStore(func() []string {
					s := make([]string, maxBatch)
					for i := range s {
						s[i] = fmt.Sprintf("i%d", i+1)
					}
					return s
				}()...)
				res, r := call(t, batchSession(t, c), tc.tool, map[string]any{"ids": ids(maxBatch, "i")})
				if res.IsError || r.Succeeded != maxBatch {
					t.Fatalf("exactly the cap: %v %+v", res.IsError, r.Succeeded)
				}
			})
			t.Run("single form unchanged", func(t *testing.T) {
				c := newStore("a")
				res, r := call(t, batchSession(t, c), tc.tool, map[string]any{"id": "a"})
				if res.IsError || r.Deleted != "a" || r.Results != nil || !strings.HasPrefix(errText0(res), "deleted ") {
					t.Fatalf("%+v %s", r, errText0(res))
				}
				res, _ = call(t, batchSession(t, c), tc.tool, map[string]any{"id": "a"})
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
					res, _ := call(t, batchSession(t, c), tc.tool, args)
					if !res.IsError || len(c.deletes) != 0 {
						t.Fatalf("%s: %v %s", name, res.IsError, errText0(res))
					}
				}
			})
		})
	}
}

func TestBatchDeleteProjectPassesDeleteItemsToEach(t *testing.T) {
	c := newStore("a", "b")
	_, r := call(t, batchSession(t, c), "delete_project", map[string]any{"ids": []any{"a", "b"}, "delete_items": true})
	if r.Succeeded != 2 || len(c.deleteItems) != 2 || !c.deleteItems[0] || !c.deleteItems[1] {
		t.Fatalf("%+v %v", r, c.deleteItems)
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
		if len(c.tasks) != 3 {
			t.Fatalf("%d tasks", len(c.tasks))
		}
		if c.tasks[0].ProjectId != "p1" || c.tasks[1].ProjectId != "p2" || c.tasks[2].ProjectId != "p1" {
			t.Fatalf("project ids: %q %q %q", c.tasks[0].ProjectId, c.tasks[1].ProjectId, c.tasks[2].ProjectId)
		}
		if c.tasks[0].Space != pb.Space_SPACE_WORK || len(c.tasks[2].Tags) != 1 || c.tasks[2].Priority != pb.Priority_PRIORITY_HIGH || c.tasks[0].DueTime == nil || c.tasks[1].DueTime != nil {
			t.Fatalf("shared fields: %+v", c.tasks)
		}
	})
	t.Run("one bad item fails alone", func(t *testing.T) {
		c := newStore()
		c.failOn = "bad"
		res, r := call(t, batchSession(t, c), "create_task", map[string]any{"items": []any{
			map[string]any{"title": "ok1"}, map[string]any{"title": "bad"},
			map[string]any{"due": "not a time", "title": "ok2"}, map[string]any{},
			map[string]any{"title": "ok3"},
		}})
		if res.IsError || r.Succeeded != 2 || r.Failed != 3 {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		if !strings.Contains(r.Results[1].Error, "bad title") || !strings.Contains(r.Results[2].Error, "cannot read") || !strings.Contains(r.Results[3].Error, "title is required") {
			t.Fatalf("%+v", r.Results)
		}
		if len(c.tasks) != 2 {
			t.Fatalf("%d tasks created", len(c.tasks))
		}
	})
	t.Run("events", func(t *testing.T) {
		c := newStore()
		res, r := call(t, batchSession(t, c), "create_event", map[string]any{
			"project_id": "p1", "location": "Office",
			"items": []any{
				map[string]any{"title": "A", "start": "2030-03-05T09:00:00+08:00"},
				map[string]any{"title": "B"},
				map[string]any{"title": "C", "start": "2030-03-06T09:00:00+08:00", "location": "Cafe"},
			},
		})
		if res.IsError || r.Succeeded != 2 || r.Failed != 1 || !strings.Contains(r.Results[1].Error, "start is required") {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		if len(c.events) != 2 || c.events[0].Location != "Office" || c.events[1].Location != "Cafe" || c.events[1].ProjectId != "p1" || c.events[0].TimeZone != "Asia/Shanghai" {
			t.Fatalf("%+v", c.events)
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
			if !res.IsError || !strings.Contains(errText0(res), "at most 200") || len(c.tasks)+len(c.events)+len(c.notes) != 0 {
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
		if res.IsError || r.ID != "t1" || r.Title != "Solo" || r.Results != nil || !strings.Contains(errText0(res), `"id":  "t1"`) {
			t.Fatalf("%+v %s", r, errText0(res))
		}
		if len(c.tasks) != 1 || c.tasks[0].ProjectId != "p1" {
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
		if !strings.Contains(tl.Description, field) || !strings.Contains(tl.Description, "not atomic") || !strings.Contains(string(raw), `"`+field+`"`) {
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
