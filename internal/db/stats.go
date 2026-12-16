package db

import "context"

// BookStat is a book's reading progress and aggregated session metrics for a user.
type BookStat struct {
	BookID         int64   `json:"book_id"`
	LibraryID      int64   `json:"library_id"`
	Title          string  `json:"title"`
	Author         string  `json:"author"`
	Format         string  `json:"format"`
	PageCount      int     `json:"page_count"`
	CoverETag      *string `json:"cover_etag"`
	Page           int     `json:"page"`
	Percent        float64 `json:"percent"`
	Finished       bool    `json:"finished"`
	ContinueHidden bool    `json:"continue_hidden"`
	StartedAt      *int64  `json:"started_at"`
	FinishedAt     *int64  `json:"finished_at"`
	LastReadAt     int64   `json:"last_read_at"`
	ReadingMS      int64   `json:"reading_ms"`
	SessionCount   int     `json:"session_count"`
}

// SessionSpan is a lightweight session start + duration used for period totals and monthly buckets.
type SessionSpan struct {
	StartedAt  int64
	DurationMS int64
}

// BookStats returns every book with progress for the user in the active libraries,
// together with its total reading time and session count.
func (d *DB) BookStats(ctx context.Context, userID int64, libraryIDs []int64) ([]BookStat, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT b.id, b.library_id, b.title, b.author, b.format, b.page_count, c.etag,
		       p.page, p.percent, p.finished, p.continue_hidden,
		       LEAST(p.started_at, s.first_start), p.finished_at, p.updated_at,
		       COALESCE(s.reading_ms, 0), COALESCE(s.session_count, 0)
		FROM progress p
		JOIN books b ON b.id = p.book_id
		LEFT JOIN covers c ON c.book_id = b.id
		LEFT JOIN (
			SELECT book_id,
			       MIN(started_at) AS first_start,
			       SUM(GREATEST(ended_at - started_at, 0)) AS reading_ms,
			       COUNT(*) AS session_count
			FROM reading_sessions
			WHERE user_id = $1
			GROUP BY book_id
		) s ON s.book_id = p.book_id
		WHERE p.user_id = $1 AND b.library_id = ANY($2)
		  AND (p.finished OR b.status <> 'missing')
		ORDER BY COALESCE(p.finished_at, p.updated_at) DESC, p.updated_at DESC`, userID, libraryIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BookStat{}
	for rows.Next() {
		var s BookStat
		if err := rows.Scan(&s.BookID, &s.LibraryID, &s.Title, &s.Author, &s.Format, &s.PageCount, &s.CoverETag,
			&s.Page, &s.Percent, &s.Finished, &s.ContinueHidden,
			&s.StartedAt, &s.FinishedAt, &s.LastReadAt,
			&s.ReadingMS, &s.SessionCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SessionSpans returns reading session start times and durations since the given
// epoch ms (0 means all time) for active libraries.
func (d *DB) SessionSpans(ctx context.Context, userID int64, libraryIDs []int64, since int64) ([]SessionSpan, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT rs.started_at, GREATEST(rs.ended_at - rs.started_at, 0)
		FROM reading_sessions rs
		JOIN books b ON b.id = rs.book_id
		WHERE rs.user_id = $1 AND b.library_id = ANY($2) AND ($3::bigint = 0 OR rs.started_at >= $3)
		ORDER BY rs.started_at`, userID, libraryIDs, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionSpan{}
	for rows.Next() {
		var sp SessionSpan
		if err := rows.Scan(&sp.StartedAt, &sp.DurationMS); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}
