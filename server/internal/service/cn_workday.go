package service

import (
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// WorkdayMarker is an optional leading token in a cron expression that
// restricts firing to mainland-China statutory working days. The rest of
// the expression keeps its normal cron meaning; the marker only filters
// the occurrences it produces: a date listed as a holiday is skipped even
// when it is a weekday, and a weekend date listed as a makeup workday
// (调休补班) fires as normal.
//
// Wire format (produced by the schedule editor's cron mapping):
//
//	TZ=Asia/Shanghai WORKDAY 0 9 * * *
//
// Every server-side evaluation path (dispatch, display next_run_at, the
// editor preview) goes through parseCronSchedule, so the marker is honoured
// everywhere a trigger's cron expression is read. Stored expressions are
// plain text — no schema change; robfig itself never sees the token.
const WorkdayMarker = "WORKDAY"

// OnceMarker is an optional leading token, independent of WorkdayMarker, that
// marks a schedule trigger as single-shot: the scheduler dispatches it at the
// next matching occurrence and then disables the trigger, so it never fires
// again. cron itself cannot express "once", so this marker is the one piece of
// state that tells the dispatch handler to retire the trigger after a
// successful fire. It rides ahead of the five fields exactly like WorkdayMarker
// (wire form: "TZ=Asia/Shanghai ONCE 0 9 * * *") and, like that marker, is
// stripped before robfig ever sees it and stored as plain text.
const OnceMarker = "ONCE"

// workdayScanCap bounds how many calendar days the filtered schedule walks
// forward looking for a working day. The longest real off-day runs
// (Spring Festival plus adjacent weekends) are ~2 weeks; anything beyond
// the cap is treated as "no further occurrence" rather than looping.
const workdayScanCap = 64

// extractScheduleMarkers removes any recognized marker tokens (WORKDAY / ONCE)
// that lead the field list — directly after an optional robfig TZ=/CRON_TZ=
// prefix token, which is the shape the editor emits — and reports which were
// present. Tokens anywhere other than the head are not markers: they stay in the
// expression and fail the field parser as the invalid minute value they are.
// With no marker the input is returned verbatim, so an advanced expression's
// exact whitespace (the very thing that makes a bad one the rejection it is)
// survives to the parser untouched; a marker-bearing expression is rebuilt from
// its tokens, which robfig would re-split on whitespace anyway.
func extractScheduleMarkers(expr string) (fields string, workday bool, once bool) {
	rest := expr
	var prefix string
	if strings.HasPrefix(rest, "TZ=") || strings.HasPrefix(rest, "CRON_TZ=") {
		if i := strings.Index(rest, " "); i != -1 {
			prefix, rest = rest[:i+1], rest[i+1:]
		}
	}
	tokens := strings.Fields(rest)
	for len(tokens) > 0 {
		switch tokens[0] {
		case WorkdayMarker:
			workday = true
		case OnceMarker:
			once = true
		default:
			if !workday && !once {
				return expr, false, false
			}
			return prefix + strings.Join(tokens, " "), workday, once
		}
		tokens = tokens[1:]
	}
	if !workday && !once {
		return expr, false, false
	}
	return prefix, workday, once
}

// HasOnceMarker reports whether a stored trigger's cron expression carries the
// ONCE marker. The dispatch handler consults it to retire a single-shot trigger
// after its first successful fire; it does not need the schedule itself, only
// the marker's presence.
func HasOnceMarker(cronExpr string) bool {
	_, _, once := extractScheduleMarkers(cronExpr)
	return once
}

// embeddedZoneLocation resolves the TZ=/CRON_TZ= zone embedded in an
// already-marker-stripped expression, falling back to the caller's
// location when there is none or the name will not load (robfig reports
// the bad name as a parse error separately — a filter must not invent a
// second, differently-worded failure for the same typo).
func embeddedZoneLocation(fields string, fallback *time.Location) *time.Location {
	if !strings.HasPrefix(fields, "TZ=") && !strings.HasPrefix(fields, "CRON_TZ=") {
		return fallback
	}
	name := fields[strings.Index(fields, "=")+1:]
	i := strings.IndexAny(name, " \t")
	if i == -1 {
		// Guarded upstream (parseCronSchedule rejects a prefix with no
		// fields after it); be defensive rather than zone-less.
		return fallback
	}
	name = name[:i]
	if name == "" {
		// robfig loads "" as UTC; match that reading here.
		name = "UTC"
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return fallback
}

// workdaySchedule wraps a cron.Schedule, skipping occurrences that fall on
// non-working days per the mainland-China calendar below. Working-day
// status is a property of the calendar DATE, so one rejected candidate
// advances the cursor past its whole day — the loop runs over days, not
// over occurrences, and stays cheap even for an every-minute cron.
type workdaySchedule struct {
	inner cron.Schedule
	loc   *time.Location
}

func (s *workdaySchedule) Next(t time.Time) time.Time {
	for i := 0; i < workdayScanCap; i++ {
		next := s.inner.Next(t)
		if next.IsZero() {
			return time.Time{}
		}
		local := next.In(s.loc)
		if isCNWorkday(local) {
			return next
		}
		endOfDay := time.Date(local.Year(), local.Month(), local.Day(), 23, 59, 59, 999999999, s.loc)
		if !endOfDay.After(t) {
			// Cursor cannot move forward — the inner schedule would spin.
			// Treat as end of the search rather than looping.
			return time.Time{}
		}
		t = endOfDay
	}
	return time.Time{}
}

// isCNWorkday reports whether t's calendar date (already in the schedule's
// effective zone) is a working day: false on a statutory holiday, true on
// a designated makeup workday, otherwise the plain Monday–Friday rule.
// Years the embedded dataset does not cover degrade to Monday–Friday.
func isCNWorkday(t time.Time) bool {
	day := t.Format("2006-01-02")
	if _, off := cnStatutoryOffDays[day]; off {
		return false
	}
	if _, work := cnMakeupWorkdays[day]; work {
		return true
	}
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
}

// The two tables below transcribe the State Council's 关于部分节假日安排
// notices for 2025–2027 (via the NateScarlet/holiday-cn dataset generated
// from gov.cn announcements). isOffDay dates (including ones landing on a
// weekend) go in cnStatutoryOffDays; the 补班 weekend dates go in
// cnMakeupWorkdays. When a new year's notice is published, extend both
// tables; unlisted years fall back to plain Monday–Friday.
var cnStatutoryOffDays = map[string]struct{}{
	"2025-01-01": {},
	"2025-01-28": {},
	"2025-01-29": {},
	"2025-01-30": {},
	"2025-01-31": {},
	"2025-02-01": {},
	"2025-02-02": {},
	"2025-02-03": {},
	"2025-02-04": {},
	"2025-04-04": {},
	"2025-04-05": {},
	"2025-04-06": {},
	"2025-05-01": {},
	"2025-05-02": {},
	"2025-05-03": {},
	"2025-05-04": {},
	"2025-05-05": {},
	"2025-05-31": {},
	"2025-06-01": {},
	"2025-06-02": {},
	"2025-10-01": {},
	"2025-10-02": {},
	"2025-10-03": {},
	"2025-10-04": {},
	"2025-10-05": {},
	"2025-10-06": {},
	"2025-10-07": {},
	"2025-10-08": {},
	"2026-01-01": {},
	"2026-01-02": {},
	"2026-01-03": {},
	"2026-02-15": {},
	"2026-02-16": {},
	"2026-02-17": {},
	"2026-02-18": {},
	"2026-02-19": {},
	"2026-02-20": {},
	"2026-02-21": {},
	"2026-02-22": {},
	"2026-02-23": {},
	"2026-04-04": {},
	"2026-04-05": {},
	"2026-04-06": {},
	"2026-05-01": {},
	"2026-05-02": {},
	"2026-05-03": {},
	"2026-05-04": {},
	"2026-05-05": {},
	"2026-06-19": {},
	"2026-06-20": {},
	"2026-06-21": {},
	"2026-09-25": {},
	"2026-09-26": {},
	"2026-09-27": {},
	"2026-10-01": {},
	"2026-10-02": {},
	"2026-10-03": {},
	"2026-10-04": {},
	"2026-10-05": {},
	"2026-10-06": {},
	"2026-10-07": {},
	"2027-01-01": {},
	"2027-01-02": {},
	"2027-01-03": {},
	"2027-02-05": {},
	"2027-02-06": {},
	"2027-02-07": {},
	"2027-02-08": {},
	"2027-02-09": {},
	"2027-02-10": {},
	"2027-02-11": {},
	"2027-02-12": {},
	"2027-02-13": {},
	"2027-04-03": {},
	"2027-04-04": {},
	"2027-04-05": {},
	"2027-05-01": {},
	"2027-05-02": {},
	"2027-05-03": {},
	"2027-05-04": {},
	"2027-05-05": {},
	"2027-06-09": {},
	"2027-09-15": {},
	"2027-10-01": {},
	"2027-10-02": {},
	"2027-10-03": {},
	"2027-10-04": {},
	"2027-10-05": {},
	"2027-10-06": {},
	"2027-10-07": {},
}

var cnMakeupWorkdays = map[string]struct{}{
	"2025-01-26": {},
	"2025-02-08": {},
	"2025-04-27": {},
	"2025-09-28": {},
	"2025-10-11": {},
	"2026-01-04": {},
	"2026-02-14": {},
	"2026-02-28": {},
	"2026-05-09": {},
	"2026-09-20": {},
	"2026-10-10": {},
	"2027-01-31": {},
	"2027-02-14": {},
	"2027-05-08": {},
	"2027-09-26": {},
	"2027-10-09": {},
}
