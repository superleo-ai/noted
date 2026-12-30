package ai

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/liliang-cn/agent-go/v3/pkg/agent"
)

// resolve_datetime is Agent-Go's deterministic date tool with one addition: a
// period. Asked for "this week" the library's tool can only give single days,
// and a weekday of the current week that is already past rolls forward a week
// (right for "schedule it on Friday", wrong for "what is on this week"): on a
// Saturday, Monday-to-Friday of this week came back as next week's. A period
// is computed here instead, as the calendar day, week (Monday through Sunday)
// or month, days already past included.

const dateToolDescription = `Turn a relative time into an absolute one (RFC 3339). Do not pass natural language: work out the meaning first and fill in the fields. Never do the date arithmetic yourself.
Two uses:
1. A period, for looking things up ("this week", "next week", "last month", "tomorrow's schedule"): set range to day, week or month, with day_offset, week_offset or month_offset (0 current, 1 next, -1 last). It returns from (inclusive) and to (exclusive); pass them as the window. A week is the calendar week, Monday through Sunday; "this week" (week_offset 0) is the one containing today and includes the days already past.
2. A moment, for scheduling something (omit range): today=day_offset:0, tomorrow:1, the day after:2; a weekday with week_offset (this week 0, next week 1, last week -1); next month=month_offset:1 with day_of_month. With week_offset 0 a weekday that has already passed this week rolls to next week, which is right for something new; to mean the past day of this week, set avoid_past to false. Returns rfc3339 and the matching weekday.`

func dateToolSchema() map[string]any {
	return schema(map[string]any{
		"range":        map[string]any{"type": "string", "enum": []string{"day", "week", "month"}, "description": "Ask for a whole period instead of a moment: the calendar day, week (Monday through Sunday) or month. Returns from and to."},
		"base":         str("Anchor date: today (default) or YYYY-MM-DD"),
		"day_offset":   num("Days to add to the anchor: today 0, tomorrow 1, yesterday -1"),
		"weekday":      str("Target weekday for a moment: monday..sunday"),
		"week_offset":  num("Week offset: this week 0, next week 1, last week -1"),
		"month_offset": num("Month offset: this month 0, next month 1, last month -1"),
		"day_of_month": num("Day of month (1-31), for phrases like 'the 3rd of next month'"),
		"avoid_past":   flag("Moments only. Default true: a weekday already past in the current week rolls to the next one. False keeps the day of this week even when it is past."),
		"time":         str("Moments only. Time of day HH:MM; defaults to 09:00"),
	})
}

// dateRange is a whole calendar period: [From, To).
type dateRange struct {
	Range        string `json:"range"`
	From         string `json:"from"` // RFC 3339, inclusive
	To           string `json:"to"`   // RFC 3339, exclusive
	FirstDay     string `json:"first_day"`
	FirstWeekday string `json:"first_weekday"`
	LastDay      string `json:"last_day"`
	LastWeekday  string `json:"last_weekday"`
}

// weekOf is the Monday 00:00 that starts the calendar week containing t, in
// t's zone.
func weekOf(t time.Time) time.Time {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func intArg(q args, k string) int {
	if n, ok := q.integer(k); ok {
		return n
	}
	n, _ := strconv.Atoi(q.str(k))
	return n
}

// resolvePeriod computes the day, week or month the arguments name, counted
// from now in now's zone.
func resolvePeriod(now time.Time, q args) (dateRange, error) {
	loc := now.Location()
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if s := q.str("base"); s != "" && !strings.EqualFold(s, "today") {
		t, err := time.ParseInLocation("2006-01-02", s, loc)
		if err != nil {
			return dateRange{}, fmt.Errorf("bad base %q (want today or YYYY-MM-DD)", s)
		}
		base = t
	}
	days, weeks, months := intArg(q, "day_offset"), intArg(q, "week_offset"), intArg(q, "month_offset")
	kind := strings.ToLower(q.str("range"))
	var from, to time.Time
	switch kind {
	case "day":
		from = base.AddDate(0, months, weeks*7+days)
		to = from.AddDate(0, 0, 1)
	case "week":
		from = weekOf(base.AddDate(0, 0, days)).AddDate(0, 0, weeks*7)
		to = from.AddDate(0, 0, 7)
	case "month":
		from = time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, months, 0)
		to = from.AddDate(0, 1, 0)
	default:
		return dateRange{}, fmt.Errorf("unknown range %q (want day, week or month)", kind)
	}
	last := to.AddDate(0, 0, -1)
	return dateRange{
		Range: kind, From: from.Format(time.RFC3339), To: to.Format(time.RFC3339),
		FirstDay: from.Format("2006-01-02"), FirstWeekday: from.Weekday().String(),
		LastDay: last.Format("2006-01-02"), LastWeekday: last.Weekday().String(),
	}, nil
}

// resolveDate answers one resolve_datetime call: a period when range is set,
// otherwise a moment, which Agent-Go's arithmetic computes.
func resolveDate(now time.Time, q args) (any, error) {
	if q.str("range") != "" {
		return resolvePeriod(now, q)
	}
	a := agent.ResolveDateTimeArgs{
		Base: q.str("base"), DayOffset: intArg(q, "day_offset"), Weekday: q.str("weekday"),
		WeekOffset: intArg(q, "week_offset"), MonthOffset: intArg(q, "month_offset"),
		DayOfMonth: intArg(q, "day_of_month"), Time: q.str("time"),
	}
	if v, ok := q["avoid_past"].(bool); ok {
		a.AvoidPast = &v
	}
	return agent.ResolveDateTime(now, a)
}

func (a *Agent) registerDateTool() {
	a.svc.AddToolWithMetadata("resolve_datetime", dateToolDescription, dateToolSchema(),
		func(ctx context.Context, in map[string]any) (any, error) {
			res, err := resolveDate(time.Now().In(a.loc), args(in))
			if err != nil {
				return fail(err), nil
			}
			return ok(res), nil
		}, agent.ToolMetadata{ReadOnly: true, ConcurrencySafe: true, InterruptBehavior: agent.InterruptBehaviorCancel})
}
