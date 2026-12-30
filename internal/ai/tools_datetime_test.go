package ai

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/liliang-cn/agent-go/v3/pkg/agent"
	"github.com/liliang-cn/noted/internal/plan"
)

func shanghai(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	return loc
}

// Asked on Saturday 2026-11-14 for "this week", the assistant answered with
// Monday 16 to Friday 20: a weekday of this week that is already past rolls
// to the next one. A week asked for as a period is the calendar week
// containing today, past days included.
func TestThisWeekIsTheWeekContainingToday(t *testing.T) {
	loc := shanghai(t)
	sat := time.Date(2026, 11, 14, 10, 30, 0, 0, loc)

	// What went wrong: the only way to ask was a weekday at a time.
	old, err := agent.ResolveDateTime(sat, agent.ResolveDateTimeArgs{Weekday: "monday"})
	if err != nil || old.Date != "2026-11-16" {
		t.Fatalf("expected the library to roll a past Monday forward, got %+v %v", old, err)
	}

	got, err := resolvePeriod(sat, args{"range": "week"})
	if err != nil {
		t.Fatal(err)
	}
	want := dateRange{Range: "week", From: "2026-11-09T00:00:00+08:00", To: "2026-11-16T00:00:00+08:00",
		FirstDay: "2026-11-09", FirstWeekday: "Monday", LastDay: "2026-11-15", LastWeekday: "Sunday"}
	if got != want {
		t.Fatalf("this week on a Saturday:\n got %+v\nwant %+v", got, want)
	}

	for name, c := range map[string]struct {
		now      time.Time
		q        args
		from, to string
	}{
		"monday morning":    {time.Date(2026, 11, 9, 0, 5, 0, 0, loc), args{"range": "week"}, "2026-11-09", "2026-11-16"},
		"sunday night":      {time.Date(2026, 11, 15, 23, 50, 0, 0, loc), args{"range": "week"}, "2026-11-09", "2026-11-16"},
		"next week":         {sat, args{"range": "week", "week_offset": 1.0}, "2026-11-16", "2026-11-23"},
		"last week":         {sat, args{"range": "week", "week_offset": -1.0}, "2026-11-02", "2026-11-09"},
		"week of a date":    {sat, args{"range": "week", "base": "2026-12-31"}, "2026-12-28", "2027-01-04"},
		"today":             {sat, args{"range": "day"}, "2026-11-14", "2026-11-15"},
		"tomorrow":          {sat, args{"range": "day", "day_offset": 1.0}, "2026-11-15", "2026-11-16"},
		"this month":        {sat, args{"range": "month"}, "2026-11-01", "2026-12-01"},
		"next month":        {sat, args{"range": "month", "month_offset": 1.0}, "2026-12-01", "2027-01-01"},
		"the user's monday": {time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC).In(loc), args{"range": "week"}, "2026-11-09", "2026-11-16"}, // Sunday in UTC, Monday 01:00 in Shanghai
	} {
		r, err := resolvePeriod(c.now, c.q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.From != c.from+"T00:00:00+08:00" || r.To != c.to+"T00:00:00+08:00" {
			t.Errorf("%s: got %s .. %s, want %s .. %s", name, r.From, r.To, c.from, c.to)
		}
	}
	if _, err := resolvePeriod(sat, args{"range": "fortnight"}); err == nil {
		t.Error("an unknown range must be refused")
	}
}

func TestResolveDateKeepsMoments(t *testing.T) {
	loc := shanghai(t)
	sat := time.Date(2026, 11, 14, 10, 30, 0, 0, loc)
	moment := func(q args) string {
		t.Helper()
		v, err := resolveDate(sat, q)
		if err != nil {
			t.Fatal(err)
		}
		return v.(agent.DateTimeResult).RFC3339
	}
	if got := moment(args{"day_offset": 1.0, "time": "15:00"}); got != "2026-11-15T15:00:00+08:00" {
		t.Errorf("tomorrow 3pm: %s", got)
	}
	// Scheduling something for "Friday" on a Saturday means the coming one.
	if got := moment(args{"weekday": "friday"}); got != "2026-11-20T09:00:00+08:00" {
		t.Errorf("friday: %s", got)
	}
	// Looking back at this week's Monday keeps it.
	if got := moment(args{"weekday": "monday", "avoid_past": false}); got != "2026-11-09T09:00:00+08:00" {
		t.Errorf("this week's monday: %s", got)
	}
	if v, err := resolveDate(sat, args{"range": "week"}); err != nil || v.(dateRange).FirstDay != "2026-11-09" {
		t.Errorf("range: %+v %v", v, err)
	}
}

func TestNowLineNamesTheWeekAndTheAppLanguage(t *testing.T) {
	loc := shanghai(t)
	sat := time.Date(2026, 11, 14, 10, 30, 0, 0, loc)
	plain := nowLine(context.Background(), sat, "all")
	if plain != "[Now: 2026-11-14 10:30 Saturday, zone Asia/Shanghai, this week: Monday 2026-11-09 to Sunday 2026-11-15, mode: all]" {
		t.Errorf("no language named: %s", plain)
	}
	de := nowLine(plan.WithLocale(context.Background(), plan.DE), sat, "work")
	if !strings.HasSuffix(de, "mode: work, app language: German]") {
		t.Errorf("German app: %s", de)
	}
}

func TestPromptsFollowTheRequestLanguage(t *testing.T) {
	for _, want := range []string{"language the user wrote their latest message in", "app language", "simple Markdown (bold, lists)", "Monday through Sunday"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the assistant's prompt lacks %q", want)
		}
	}
	old := briefingPrompt(context.Background())
	if !strings.Contains(old, "Use the language the items are written in") || !strings.Contains(old, "no markdown") {
		t.Errorf("briefing for a request that names no language: %s", old)
	}
	for l, name := range map[plan.Locale]string{plan.ZH: "Simplified Chinese", plan.EN: "English", plan.DE: "German", plan.FR: "French",
		plan.IT: "Italian", plan.ES: "Spanish", plan.JA: "Japanese", plan.KO: "Korean"} {
		p := briefingPrompt(plan.WithLocale(context.Background(), l))
		if !strings.Contains(p, "Write it in "+name+",") || strings.Contains(p, "language the items are written in") || !strings.Contains(p, "**bold** is allowed") {
			t.Errorf("%s briefing: %s", l, p)
		}
	}
}
