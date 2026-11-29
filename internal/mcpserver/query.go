package mcpserver

// Keeping list_events and get_project answers small enough for an agent's
// tool output: filters, paging and a compact mode for the schedule, a summary
// mode for the notes of a project. All of it lives here in the MCP layer; the
// gRPC API (and so the apps) answers exactly as before.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// listEventsDoc documents the parameters list_events grew; it follows the
// tool's own description.
const listEventsDoc = " To keep the answer small (a 4-week window can run to tens of thousands of characters): " +
	"kind (event, task or alarm) and project_id keep only such items, q keeps those whose title, description or location contains the text (case-insensitive), " +
	"compact true drops descriptions, notes and original text, and limit with cursor pages through the items (the answer's nextCursor, when present, is the next call's cursor; total counts all matches). " +
	"All are optional; without them every item of the window comes back."

// eventQuery is what list_events filters and pages by.
type eventQuery struct {
	kind, projectID, q string
	compact            bool
	limit, offset      int
}

func (q eventQuery) active() bool {
	return q.kind != "" || q.projectID != "" || q.q != "" || q.compact || q.limit > 0 || q.offset > 0
}

func newEventQuery(in listEventsIn) (eventQuery, error) {
	q := eventQuery{kind: strings.ToLower(strings.TrimSpace(in.Kind)), projectID: in.ProjectID,
		q: strings.ToLower(strings.TrimSpace(in.Q)), compact: in.Compact, limit: int(in.Limit)}
	switch q.kind {
	case "", "event", "task", "alarm":
	default:
		return q, fmt.Errorf("kind %q is unknown: use event, task or alarm", in.Kind)
	}
	if in.Limit < 0 {
		return q, fmt.Errorf("limit must not be negative")
	}
	if in.Cursor != "" {
		n, err := strconv.Atoi(in.Cursor)
		if err != nil || n < 0 {
			return q, fmt.Errorf("cursor %q is not one this tool gave out", in.Cursor)
		}
		q.offset = n
	}
	return q, nil
}

func hasText(q string, fields ...string) bool {
	if q == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func (q eventQuery) keepEvent(e *pb.Event) bool {
	if e == nil {
		return false
	}
	switch q.kind {
	case "task":
		if e.Source != "task" {
			return false
		}
	case "alarm":
		if e.Source != "alarm" {
			return false
		}
	case "event":
		if e.Source == "task" || e.Source == "alarm" {
			return false
		}
	}
	if q.projectID != "" && e.ProjectId != q.projectID {
		return false
	}
	return hasText(q.q, e.Title, e.Description, e.Location)
}

func (q eventQuery) keepTask(k *pb.Task) bool {
	if q.kind != "" && q.kind != "task" {
		return false
	}
	if q.projectID != "" && k.ProjectId != q.projectID {
		return false
	}
	return hasText(q.q, k.Title, k.Notes)
}

// pageEvents filters and pages the occurrences of r and the unscheduled
// to-dos, returning what to show and the cursor of the next page ("" at the end).
func (q eventQuery) pageEvents(r *pb.ListEventsResponse) (occ []*pb.Occurrence, unsched []*pb.Task, total int, next string) {
	var all []*pb.Occurrence
	for _, o := range r.Occurrences {
		if q.keepEvent(o.Event) {
			all = append(all, o)
		}
	}
	total = len(all)
	occ = all
	if q.offset >= len(occ) {
		occ = nil
	} else {
		occ = occ[q.offset:]
	}
	if q.limit > 0 && len(occ) > q.limit {
		occ = occ[:q.limit]
		next = strconv.Itoa(q.offset + q.limit)
	}
	if q.offset == 0 { // the unscheduled column belongs to the first page
		for _, k := range r.Unscheduled {
			if q.keepTask(k) {
				unsched = append(unsched, k)
			}
		}
	}
	return occ, unsched, total, next
}

// replyJSON gives out as the text too, for answers whose text must carry what
// a protobuf message cannot (a cursor, the filtering done).
func replyJSON[T any](v T) (*mcp.CallToolResult, T, error) {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		var zero T
		return nil, zero, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, v, nil
}

// compactEvents drops the long free text of the schedule items.
func compactEvents(out *eventsOut) {
	for _, e := range out.Items {
		e.Description, e.OriginalText = "", ""
	}
	for _, k := range out.Unscheduled {
		k.Notes = ""
	}
}

// ---- get_project ----

// Note detail levels of get_project.
const (
	detailSummary = "summary"
	detailFull    = "full"
	summaryRunes  = 200
)

// getProjectDoc documents get_project's detail parameter.
const getProjectDoc = " detail (default summary) says how much of each note comes back: summary gives its title, id and the first 200 characters of its body (contentTruncated says when there is more; get_note has the whole note), full gives every body in full."

func checkDetail(d string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "", detailSummary:
		return detailSummary, nil
	case detailFull:
		return detailFull, nil
	}
	return "", fmt.Errorf("detail %q is unknown: use summary or full", d)
}

// summarize cuts s to its first n characters; the bool says whether it cut.
func summarize(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:n]), " \t\r\n") + "…", true
}

// projectGoals puts every goal whose project is id at the top level of the
// detail. The service lists only the stand-alone ones (the apps show a goal
// of an objective under it, and want it only there); an agent asking for the
// project's goals wants them all, and the goals of objectives stay nested too.
func (t *tools) projectGoals(ctx context.Context, d *pb.ProjectDetail, id string) error {
	gs, err := t.goals.ListGoals(ctx, &pb.ListGoalsRequest{})
	if err != nil {
		return err
	}
	d.Goals = nil
	for _, g := range gs.Goals {
		if g.ProjectId == id {
			d.Goals = append(d.Goals, g)
		}
	}
	return nil
}

// summarizeNotes cuts the note bodies of d to their start.
func summarizeNotes(d *pb.ProjectDetail) map[string]bool {
	cut := map[string]bool{}
	for _, n := range d.Notes {
		if c, did := summarize(n.Content, summaryRunes); did {
			n.Content = c
			cut[n.Id] = true
		}
	}
	return cut
}

type getProjectIn struct {
	ID     string `json:"id"`
	Detail string `json:"detail,omitempty" jsonschema:"summary (default): notes come back as title, id and their first 200 characters; full: whole note bodies"`
}
