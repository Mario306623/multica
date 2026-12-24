package service

import (
	"testing"
	"time"
)

// TestExtractScheduleMarkers pins the marker-token grammar the schedule editor
// writes (WORKDAY / ONCE riding ahead of the five fields, after an optional
// TZ= token) and the server reads back off before robfig sees the fields.
func TestExtractScheduleMarkers(t *testing.T) {
	cases := []struct {
		name       string
		expr       string
		wantFields string
		wantWork   bool
		wantOnce   bool
	}{
		{"no marker", "0 9 * * *", "0 9 * * *", false, false},
		{"workday", "WORKDAY 0 9 * * *", "0 9 * * *", true, false},
		{"once", "ONCE 0 9 * * *", "0 9 * * *", false, true},
		{"once after tz prefix", "TZ=Asia/Shanghai ONCE 0 9 * * *", "TZ=Asia/Shanghai 0 9 * * *", false, true},
		{"workday after tz prefix", "TZ=Asia/Shanghai WORKDAY 0 9 * * *", "TZ=Asia/Shanghai 0 9 * * *", true, false},
		{"both markers", "WORKDAY ONCE 0 9 * * *", "0 9 * * *", true, true},
		// A token anywhere but the head is not a marker: it stays and the field
		// parser rejects it, exactly as an unrecognised minute value would.
		{"marker not at head", "0 ONCE * * *", "0 ONCE * * *", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fields, workday, once := extractScheduleMarkers(tc.expr)
			if fields != tc.wantFields || workday != tc.wantWork || once != tc.wantOnce {
				t.Fatalf("extractScheduleMarkers(%q) = (%q, %v, %v), want (%q, %v, %v)",
					tc.expr, fields, workday, once, tc.wantFields, tc.wantWork, tc.wantOnce)
			}
		})
	}
}

// TestHasOnceMarker checks the dispatch handler's single-shot probe.
func TestHasOnceMarker(t *testing.T) {
	if !HasOnceMarker("TZ=Asia/Shanghai ONCE 0 9 * * *") {
		t.Fatal("expected the ONCE marker to be detected")
	}
	if HasOnceMarker("0 9 * * *") {
		t.Fatal("plain cron must not read as a single-shot schedule")
	}
	// ONCE mid-expression is a field, not a marker.
	if HasOnceMarker("0 ONCE * * *") {
		t.Fatal("only a head token is a marker")
	}
}

// TestParseCronScheduleOnceMarker verifies an ONCE-bearing expression still
// parses to an ordinary schedule: the marker carries no day-filtering meaning
// (unlike WORKDAY), so occurrences are not restricted to workdays.
func TestParseCronScheduleOnceMarker(t *testing.T) {
	// 09:00 daily. 2026-01-03 is a Saturday; a WORKDAY filter would skip it, an
	// ONCE marker must not.
	after := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	got, err := NextOccurrenceAfterUTC("ONCE 0 9 * * *", "UTC", after)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s (ONCE must not filter to workdays)",
			got.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}
