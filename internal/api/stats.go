package api

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/n25tech/bookman/internal/db"
)

type StatsSummary struct {
	CompletedCount int   `json:"completed_count"`
	ReadingCount   int   `json:"reading_count"`
	PagesCompleted int   `json:"pages_completed"`
	ReadingMS      int64 `json:"reading_ms"`
	SessionCount   int   `json:"session_count"`
}

type MonthlyStats struct {
	Month          string `json:"month"` // YYYY-MM in the caller's timezone
	CompletedCount int    `json:"completed_count"`
	ReadingMS      int64  `json:"reading_ms"`
}

type StatsResponse struct {
	Range      string         `json:"range"`
	Since      *int64         `json:"since"`
	Summary    StatsSummary   `json:"summary"`
	Monthly    []MonthlyStats `json:"monthly"`
	Completed  []db.BookStat  `json:"completed"`
	InProgress []db.BookStat  `json:"in_progress"`
}

// parseStatsRange resolves the requested range key into a normalized key and start timestamp (ms, 0 for all time).
func parseStatsRange(now time.Time, raw string) (string, int64) {
	switch raw {
	case "30d":
		return "30d", now.AddDate(0, 0, -30).UnixMilli()
	case "6m":
		return "6m", now.AddDate(0, -6, 0).UnixMilli()
	case "1y":
		return "1y", now.AddDate(-1, 0, 0).UnixMilli()
	case "all":
		return "all", 0
	default:
		return "3m", now.AddDate(0, -3, 0).UnixMilli()
	}
}

func effectiveFinishedAt(b db.BookStat) int64 {
	if b.FinishedAt != nil {
		return *b.FinishedAt
	}
	return b.LastReadAt
}

// BuildStats aggregates book completion and session metrics for the requested range.
func BuildStats(now time.Time, rangeKey string, books []db.BookStat, sessions []db.SessionSpan) StatsResponse {
	key, since := parseStatsRange(now, rangeKey)
	loc := now.Location()

	completed := []db.BookStat{}
	inProgress := []db.BookStat{}
	pagesCompleted := 0
	for _, b := range books {
		if b.Finished {
			fin := effectiveFinishedAt(b)
			if since == 0 || fin >= since {
				completed = append(completed, b)
				pagesCompleted += b.PageCount
			}
		} else {
			inProgress = append(inProgress, b)
		}
	}
	sort.SliceStable(completed, func(i, j int) bool {
		return effectiveFinishedAt(completed[i]) > effectiveFinishedAt(completed[j])
	})
	sort.SliceStable(inProgress, func(i, j int) bool {
		return inProgress[i].LastReadAt > inProgress[j].LastReadAt
	})

	var readingMS int64
	sessionCount := 0
	for _, sp := range sessions {
		if since != 0 && sp.StartedAt < since {
			continue
		}
		readingMS += sp.DurationMS
		sessionCount++
	}

	// Build continuous monthly buckets in the caller's timezone.
	endMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	var startMonth time.Time
	if since != 0 {
		st := time.UnixMilli(since).In(loc)
		startMonth = time.Date(st.Year(), st.Month(), 1, 0, 0, 0, 0, loc)
	} else {
		earliest := int64(0)
		for _, b := range completed {
			fin := effectiveFinishedAt(b)
			if earliest == 0 || fin < earliest {
				earliest = fin
			}
		}
		for _, sp := range sessions {
			if earliest == 0 || sp.StartedAt < earliest {
				earliest = sp.StartedAt
			}
		}
		if earliest == 0 {
			startMonth = endMonth
		} else {
			et := time.UnixMilli(earliest).In(loc)
			startMonth = time.Date(et.Year(), et.Month(), 1, 0, 0, 0, 0, loc)
			// Keep the chart readable if history spans more than 24 months.
			floor := endMonth.AddDate(0, -23, 0)
			if startMonth.Before(floor) {
				startMonth = floor
			}
		}
	}

	monthly := []MonthlyStats{}
	byMonth := map[string]int{}
	for m := startMonth; !m.After(endMonth); m = m.AddDate(0, 1, 0) {
		k := m.Format("2006-01")
		byMonth[k] = len(monthly)
		monthly = append(monthly, MonthlyStats{Month: k})
	}
	for _, b := range completed {
		k := time.UnixMilli(effectiveFinishedAt(b)).In(loc).Format("2006-01")
		if idx, ok := byMonth[k]; ok {
			monthly[idx].CompletedCount++
		}
	}
	for _, sp := range sessions {
		if since != 0 && sp.StartedAt < since {
			continue
		}
		k := time.UnixMilli(sp.StartedAt).In(loc).Format("2006-01")
		if idx, ok := byMonth[k]; ok {
			monthly[idx].ReadingMS += sp.DurationMS
		}
	}

	var sincePtr *int64
	if since != 0 {
		sincePtr = &since
	}
	return StatsResponse{
		Range: key,
		Since: sincePtr,
		Summary: StatsSummary{
			CompletedCount: len(completed),
			ReadingCount:   len(inProgress),
			PagesCompleted: pagesCompleted,
			ReadingMS:      readingMS,
			SessionCount:   sessionCount,
		},
		Monthly:    monthly,
		Completed:  completed,
		InProgress: inProgress,
	}
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tzMin := 0
	if raw := q.Get("tz"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= -14*60 && v <= 14*60 {
			tzMin = v
		}
	}
	loc := time.FixedZone("", -tzMin*60)
	now := time.Now().In(loc)
	rangeKey, since := parseStatsRange(now, q.Get("range"))

	uid := userFrom(r).ID
	libIDs := s.Scanner.LibraryIDs()
	books, err := s.DB.BookStats(r.Context(), uid, libIDs)
	if err != nil {
		serverError(w, r, err)
		return
	}
	sessions, err := s.DB.SessionSpans(r.Context(), uid, libIDs, since)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, BuildStats(now, rangeKey, books, sessions))
}
