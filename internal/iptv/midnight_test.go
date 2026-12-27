package iptv

import (
	"testing"
	"time"
)

func TestMergeMidnight(t *testing.T) {
	day := time.Date(2026, 12, 27, 0, 0, 0, 0, time.Local)
	start := day.Add(-8 * time.Minute).UnixMilli()
	end := day.Add(34 * time.Minute).UnixMilli()
	list := []Programme{
		{Title: "Movie (4)", Start: start, Stop: day.UnixMilli()},
		{Title: "Movie (4)", Start: day.UnixMilli(), Stop: end},
		{Title: "Movie (5)", Start: end, Stop: end + 41*60*1000},
	}
	got := mergeMidnight(list)
	if len(got) != 2 || got[0].Title != "Movie (4)" || got[0].Start != start || got[0].Stop != end {
		t.Fatalf("midnight split not merged: %+v", got)
	}
	if got[1].Title != "Movie (5)" || got[1].Start != end {
		t.Fatalf("next programme changed: %+v", got[1])
	}
	// Same title back to back away from midnight stays two programmes.
	noon := day.Add(12 * time.Hour).UnixMilli()
	sep := []Programme{
		{Title: "News", Start: noon, Stop: noon + 30*60*1000},
		{Title: "News", Start: noon + 30*60*1000, Stop: noon + 60*60*1000},
	}
	if got := mergeMidnight(sep); len(got) != 2 {
		t.Fatalf("daytime programmes merged: %+v", got)
	}
	// Different titles at midnight stay apart.
	diff := []Programme{
		{Title: "A", Start: day.Add(-5 * time.Minute).UnixMilli(), Stop: day.UnixMilli()},
		{Title: "B", Start: day.UnixMilli(), Stop: day.Add(25 * time.Minute).UnixMilli()},
	}
	if got := mergeMidnight(diff); len(got) != 2 {
		t.Fatalf("different titles merged: %+v", got)
	}
}
