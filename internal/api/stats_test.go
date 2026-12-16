package api

import (
	"testing"
	"time"

	"github.com/n25tech/bookman/internal/db"
)

func ptr[T any](v T) *T { return &v }

func TestBuildStatsRangesAndBuckets(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+30*60)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, loc)
	ms := func(y int, m time.Month, d int) int64 {
		return time.Date(y, m, d, 10, 0, 0, 0, loc).UnixMilli()
	}

	books := []db.BookStat{
		{
			BookID: 1, Title: "Recent Book", PageCount: 300, Finished: true,
			StartedAt: ptr(ms(2026, 11, 1)), FinishedAt: ptr(ms(2026, 11, 20)),
			LastReadAt: ms(2026, 11, 20), ReadingMS: 5 * 3_600_000, SessionCount: 8,
		},
		{
			BookID: 2, Title: "December Book", PageCount: 150, Finished: true,
			StartedAt: ptr(ms(2026, 12, 1)), FinishedAt: ptr(ms(2026, 12, 10)),
			LastReadAt: ms(2026, 12, 10), ReadingMS: 2 * 3_600_000, SessionCount: 3,
		},
		{
			BookID: 3, Title: "Old Book", PageCount: 400, Finished: true,
			StartedAt: ptr(ms(2026, 5, 1)), FinishedAt: ptr(ms(2026, 6, 15)),
			LastReadAt: ms(2026, 6, 15), ReadingMS: 9 * 3_600_000, SessionCount: 14,
		},
		{
			BookID: 4, Title: "Reading Now", PageCount: 200, Finished: false,
			StartedAt: ptr(ms(2026, 12, 5)), LastReadAt: ms(2026, 12, 15),
			ReadingMS: 90 * 60_000, SessionCount: 2,
		},
	}
	sessions := []db.SessionSpan{
		{StartedAt: ms(2026, 6, 10), DurationMS: 3_600_000},
		{StartedAt: ms(2026, 11, 15), DurationMS: 2 * 3_600_000},
		{StartedAt: ms(2026, 12, 5), DurationMS: 90 * 60_000},
	}

	// Default 3-month range (Sep 16 .. Dec 16, 2026).
	res := BuildStats(now, "", books, sessions)
	if res.Range != "3m" || res.Since == nil {
		t.Fatalf("range = %q since = %v", res.Range, res.Since)
	}
	if res.Summary.CompletedCount != 2 || res.Summary.ReadingCount != 1 || res.Summary.PagesCompleted != 450 {
		t.Fatalf("unexpected 3m summary: %+v", res.Summary)
	}
	if res.Summary.ReadingMS != 2*3_600_000+90*60_000 || res.Summary.SessionCount != 2 {
		t.Fatalf("unexpected 3m reading time: %+v", res.Summary)
	}
	if len(res.Completed) != 2 || res.Completed[0].BookID != 2 || res.Completed[1].BookID != 1 {
		t.Fatalf("completed order wrong: %+v", res.Completed)
	}
	if len(res.Monthly) != 4 || res.Monthly[0].Month != "2026-09" || res.Monthly[3].Month != "2026-12" {
		t.Fatalf("unexpected monthly buckets: %+v", res.Monthly)
	}
	if res.Monthly[2].CompletedCount != 1 || res.Monthly[2].ReadingMS != 2*3_600_000 {
		t.Fatalf("Nov bucket wrong: %+v", res.Monthly[2])
	}
	if res.Monthly[3].CompletedCount != 1 || res.Monthly[3].ReadingMS != 90*60_000 {
		t.Fatalf("Dec bucket wrong: %+v", res.Monthly[3])
	}

	// All time includes the June book too.
	all := BuildStats(now, "all", books, sessions)
	if all.Since != nil || all.Summary.CompletedCount != 3 || all.Summary.PagesCompleted != 850 {
		t.Fatalf("unexpected all-time summary: %+v", all.Summary)
	}
	if len(all.Monthly) != 7 || all.Monthly[0].Month != "2026-06" {
		t.Fatalf("unexpected all-time months: %+v", all.Monthly)
	}
}
