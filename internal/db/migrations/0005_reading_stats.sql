-- Track when a book was started and completed, and allow hiding a book from
-- the "Continue reading" shelf without losing its saved page position.
ALTER TABLE progress
    ADD COLUMN started_at      BIGINT,
    ADD COLUMN finished_at     BIGINT,
    ADD COLUMN continue_hidden BOOLEAN NOT NULL DEFAULT FALSE;

-- Backfill started_at from the earliest reading session, falling back to updated_at.
UPDATE progress p
SET started_at = COALESCE(
    (SELECT MIN(rs.started_at) FROM reading_sessions rs WHERE rs.user_id = p.user_id AND rs.book_id = p.book_id),
    p.updated_at
)
WHERE p.started_at IS NULL;

-- Backfill finished_at for books already marked finished.
UPDATE progress
SET finished_at = updated_at
WHERE finished AND finished_at IS NULL;

CREATE INDEX progress_user_finished_idx ON progress(user_id, finished_at DESC) WHERE finished;
CREATE INDEX reading_sessions_user_started_idx ON reading_sessions(user_id, started_at DESC);
