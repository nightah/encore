package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Unmatched returns the phrases that went wrong recently, grouped by phrase, the most recent first. It returns one more group than q.Limit when there are more, so the caller can tell.
func (r RequestLog) Unmatched(ctx context.Context, q UnmatchedQuery) ([]UnmatchedPhrase, error) {
	if q.Limit <= 0 {
		q.Limit = 50
	}

	var targets sql.NullString
	if q.Targets != nil {
		raw, _ := json.Marshal(q.Targets)
		targets = sql.NullString{String: string(raw), Valid: true}
	}

	out, err := queryAll(ctx, r.db.read, scanUnmatched, unmatchedQuery, unmatchedLookback.Milliseconds(), targets, q.Limit+1, max(q.Offset, 0), q.LibraryID)
	if err != nil {
		return nil, fmt.Errorf("grouping unmatched phrases: %w", err)
	}

	return out, nil
}

func scanUnmatched(s scanner) (UnmatchedPhrase, error) {
	var (
		p       UnmatchedPhrase
		ts      int64
		heard   sql.NullString
		reasons string
	)

	err := s.Scan(&p.Phrase, &p.Count, &ts, &p.LastRequestID, &heard, &p.Target, &p.Locale, &reasons)
	p.LastSeen = fromMillis(ts)
	p.Heard = heard.String
	p.Reasons = strings.Split(reasons, ",")
	slices.Sort(p.Reasons)

	return p, err
}

// DismissUnmatched hides phrase from Unmatched for libraryID (0 for the list of every library) until it goes wrong again.
func (r RequestLog) DismissUnmatched(ctx context.Context, phrase string, libraryID int64) error {
	_, err := r.db.write.ExecContext(ctx, `INSERT INTO unmatched_dismissals (phrase, library_id, dismissed_at) VALUES (?1, ?2, ?3)
		ON CONFLICT (phrase, library_id) DO UPDATE SET dismissed_at = excluded.dismissed_at`, phrase, libraryID, toMillis(r.db.stamp()))
	if err != nil {
		return fmt.Errorf("dismissing unmatched phrase: %w", mapErr(err))
	}

	return nil
}
