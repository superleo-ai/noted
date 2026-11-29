package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// list_events: filters, paging and the compact mode, with the old answer
// unchanged when none of them is given.
func TestMCPListEventsFiltersAndPages(t *testing.T) {
	e := start(t, nil, false)
	cs := mcpSession(t, e, e.alice)

	out, _ := call(t, cs, "create_project", map[string]any{"title": "Trip", "space": "life"})
	pid := firstID(out)
	long := strings.Repeat("long description ", 100)
	for i := 1; i <= 5; i++ {
		args := map[string]any{"title": fmt.Sprintf("Standup %d", i), "start": fmt.Sprintf("2030-05-0%dT09:00:00+08:00", i), "description": long}
		if i <= 2 {
			args["project_id"] = pid
		}
		if _, isErr := call(t, cs, "create_event", args); isErr {
			t.Fatal("create_event")
		}
	}
	call(t, cs, "create_event", map[string]any{"title": "Dentist", "start": "2030-05-06T09:00:00+08:00", "location": "Main St"})
	if _, isErr := call(t, cs, "create_task", map[string]any{"title": "Pay rent", "due": "2030-05-07T09:00:00+08:00"}); isErr {
		t.Fatal("create_task")
	}
	win := map[string]any{"from": "2030-05-01T00:00:00+08:00", "to": "2030-05-31T00:00:00+08:00"}
	with := func(kv ...any) map[string]any {
		m := map[string]any{}
		for k, v := range win {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}

	// No new parameter: the long text is all there, as before.
	full, sc, _ := callS(t, cs, "list_events", with())
	all := arr(t, sc["items"])
	if len(all) != 7 || !strings.Contains(full, "long description") || sc["nextCursor"] != nil || sc["total"] != nil {
		t.Fatalf("default answer changed: %d items", len(all))
	}

	// kind and project_id.
	_, sc, _ = callS(t, cs, "list_events", with("kind", "task"))
	if its := arr(t, sc["items"]); len(its) != 1 || obj(t, its[0])["title"] != "Pay rent" {
		t.Fatalf("kind task: %v", sc["items"])
	}
	_, sc, _ = callS(t, cs, "list_events", with("kind", "event"))
	if its := arr(t, sc["items"]); len(its) != 6 {
		t.Fatalf("kind event: %d items", len(its))
	}
	_, sc, _ = callS(t, cs, "list_events", with("kind", "alarm"))
	if its := arr(t, sc["items"]); len(its) != 0 {
		t.Fatalf("kind alarm: %v", its)
	}
	_, sc, _ = callS(t, cs, "list_events", with("project_id", pid))
	if its := arr(t, sc["items"]); len(its) != 2 {
		t.Fatalf("project_id: %d items", len(its))
	}
	if _, _, isErr := callS(t, cs, "list_events", with("kind", "bogus")); !isErr {
		t.Fatal("an unknown kind should be a tool error")
	}

	// q looks at title, description and location, any case.
	_, sc, _ = callS(t, cs, "list_events", with("q", "MAIN st"))
	if its := arr(t, sc["items"]); len(its) != 1 || obj(t, its[0])["title"] != "Dentist" {
		t.Fatalf("q on location: %v", sc["items"])
	}

	// compact drops descriptions, and the text is as short as the structure.
	text, sc, _ := callS(t, cs, "list_events", with("compact", true))
	if strings.Contains(text, "long description") || len(arr(t, sc["items"])) != len(all) || len(text) >= len(full)/2 {
		t.Fatalf("compact: %d chars against %d", len(text), len(full))
	}

	// Paging walks every item once.
	var seen []string
	cursor := ""
	for page := 0; page < 10; page++ {
		args := with("limit", 3, "compact", true)
		if cursor != "" {
			args["cursor"] = cursor
		}
		_, sc, isErr := callS(t, cs, "list_events", args)
		if isErr {
			t.Fatal("page failed")
		}
		its := arr(t, sc["items"])
		if len(its) > 3 || sc["total"] != float64(len(all)) {
			t.Fatalf("page %d: %d items, total %v", page, len(its), sc["total"])
		}
		for _, it := range its {
			seen = append(seen, obj(t, it)["id"].(string))
		}
		next, _ := sc["nextCursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != len(all) {
		t.Fatalf("paging saw %d items, want %d", len(seen), len(all))
	}
	for i, it := range all {
		if seen[i] != obj(t, it)["id"] {
			t.Fatalf("paging order differs at %d", i)
		}
	}
	if _, _, isErr := callS(t, cs, "list_events", with("cursor", "x")); !isErr {
		t.Fatal("a bad cursor should be a tool error")
	}
}

// get_project: goals of the project come back at the top level even when they
// belong to an objective, and notes are summarized unless asked in full.
func TestMCPGetProjectGoalsAndNoteDetail(t *testing.T) {
	e := start(t, nil, false)
	cs := mcpSession(t, e, e.alice)

	out, _ := call(t, cs, "create_project", map[string]any{"title": "Fit", "space": "life"})
	pid := firstID(out)
	out, _ = call(t, cs, "create_objective", map[string]any{"title": "Lose weight", "project_id": pid})
	oid := firstID(out)
	out, _ = call(t, cs, "create_goal", map[string]any{"title": "Swim", "period": "week", "target": 2, "objective_id": oid})
	nested := firstID(out)
	out, _ = call(t, cs, "create_goal", map[string]any{"title": "Run", "period": "week", "target": 3})
	run := firstID(out)
	if _, isErr := call(t, cs, "update_goal", map[string]any{"id": run, "project_id": pid}); isErr {
		t.Fatal("update_goal")
	}
	if _, isErr := call(t, cs, "update_goal", map[string]any{"id": nested, "project_id": pid}); isErr {
		t.Fatal("update_goal nested")
	}
	body := strings.Repeat("字", 500)
	call(t, cs, "create_note", map[string]any{"title": "Long", "content": body, "project_id": pid})
	call(t, cs, "create_note", map[string]any{"title": "Short", "content": "tiny", "project_id": pid})

	text, sc, _ := callS(t, cs, "get_project", map[string]any{"id": pid})
	goals := map[string]bool{}
	for _, g := range arr(t, sc["goals"]) {
		goals[obj(t, g)["id"].(string)] = true
	}
	if !goals[run] || !goals[nested] || len(goals) != 2 {
		t.Fatalf("top-level goals: %v", goals)
	}
	// ... and the objective still lists its own.
	found := false
	for _, o := range arr(t, sc["objectives"]) {
		for _, g := range arr(t, obj(t, o)["goals"]) {
			found = found || obj(t, g)["id"] == nested
		}
	}
	if !found {
		t.Fatalf("the objective lost its goal: %v", sc["objectives"])
	}

	// Summary notes by default, in the text as well.
	if strings.Contains(text, body) {
		t.Fatal("the text carries the whole note body")
	}
	for _, n := range arr(t, sc["notes"]) {
		m := obj(t, n)
		c := m["content"].(string)
		switch m["title"] {
		case "Long":
			if m["contentTruncated"] != true || len([]rune(c)) > 201 || !strings.HasPrefix(c, "字字") || m["id"] == "" {
				t.Fatalf("long note: %v", m)
			}
		case "Short":
			if c != "tiny" || m["contentTruncated"] != nil {
				t.Fatalf("short note: %v", m)
			}
		}
	}

	// full is the old behaviour.
	text, sc, _ = callS(t, cs, "get_project", map[string]any{"id": pid, "detail": "full"})
	if !strings.Contains(text, body) {
		t.Fatal("detail full lost the body")
	}
	for _, n := range arr(t, sc["notes"]) {
		if m := obj(t, n); m["title"] == "Long" && (m["content"] != body || m["contentTruncated"] != nil) {
			t.Fatalf("full note: %v", m)
		}
	}
	if _, _, isErr := callS(t, cs, "get_project", map[string]any{"id": pid, "detail": "x"}); !isErr {
		t.Fatal("an unknown detail should be a tool error")
	}
}
