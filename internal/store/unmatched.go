package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

func init() {
	sqlite.MustRegisterDeterministicScalarFunction(foldFunc, 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		s, _ := args[0].(string)

		return strings.ToLower(norm.NFC.String(strings.TrimSpace(s))), nil
	})
}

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

// UnmatchedTarget returns the Kodi instance that request id, one of those Unmatched groups, was aimed at, or empty for none. It returns ErrNotFound for a request that didn't go wrong.
func (r RequestLog) UnmatchedTarget(ctx context.Context, id int64) (string, error) {
	var target string
	if err := r.db.read.QueryRowContext(ctx, unmatchedTargetQuery, unmatchedLookback.Milliseconds(), id).Scan(&target); err != nil {
		return "", fmt.Errorf("finding the target of unmatched request %d: %w", id, mapErr(err))
	}

	return target, nil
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
