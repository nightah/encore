package store

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/cases"
)

// Stats counts the Echo requests logged in [q.From, q.To), leaving out the simulator's. Each breakdown is one grouped query, all read from one snapshot so their totals agree.
func (r RequestLog) Stats(ctx context.Context, q RequestStatsQuery) (RequestStats, error) {
	if q.Top <= 0 {
		q.Top = DefaultStatsTop
	}

	from, to := toMillis(q.From), toMillis(q.To)

	heard := make([]string, len(q.TitleSlots), len(q.TitleSlots)+2)
	titleArgs := make([]any, 0, 2+len(q.TitleSlots))
	titleArgs = append(titleArgs, from, to)

	for i, slot := range q.TitleSlots {
		heard[i] = fmt.Sprintf("NULLIF(slots ->> ?%d, '')", i+3)
		titleArgs = append(titleArgs, "$."+slot)
	}

	// COALESCE takes at least two arguments, however few title slots there are.
	heardExpr := "COALESCE(" + strings.Join(append(heard, "NULL", "NULL"), ", ") + ")"

	var out RequestStats

	queries := []struct {
		dst   *[]StatCount
		query string
		args  []any
	}{
		{&out.Quarters, `SELECT ts / ?3 * ?3, '', COUNT(*), SUM(outcome = 'error') FROM request_log
			WHERE simulated = 0 AND ts >= ?1 AND ts < ?2 GROUP BY 1 ORDER BY 1`, []any{from, to, StatsQuarter.Milliseconds()}},
		{&out.Intents, `SELECT 0, intent, COUNT(*), SUM(outcome = 'error') FROM request_log
			WHERE simulated = 0 AND ts >= ?1 AND ts < ?2 GROUP BY intent ORDER BY 3 DESC, 2 LIMIT ?3`, []any{from, to, q.Top}},
		{&out.Devices, `SELECT 0, device_id, COUNT(*), SUM(outcome = 'error') FROM request_log
			WHERE simulated = 0 AND ts >= ?1 AND ts < ?2 GROUP BY device_id ORDER BY 3 DESC, 2`, []any{from, to}},
		{&out.Outcomes, `SELECT 0, CASE
				WHEN outcome = '' THEN 'ok'
				WHEN outcome = 'error' AND ?3 <> '' AND instr(COALESCE(match_info ->> '$.error', ''), ?3) > 0 THEN 'unlinked'
				ELSE outcome END, COUNT(*), SUM(outcome = 'error') FROM request_log
			WHERE simulated = 0 AND ts >= ?1 AND ts < ?2 GROUP BY 2 ORDER BY 3 DESC, 2`, []any{from, to, q.UnlinkedError}},
	}

	tx, err := r.db.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RequestStats{}, fmt.Errorf("reading request stats: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var titles []titleCount

	reads := make([]func() error, 0, len(queries)+1)
	for _, sq := range queries {
		reads = append(reads, func() (err error) {
			*sq.dst, err = queryAll(ctx, tx, scanStatCount, sq.query, sq.args...)

			return err
		})
	}

	// A played request counts under the title it played; any other under what was heard, but not a question, whose answer is a request of its own. The match logs the title the library matched, else what the action played.
	reads = append(reads, func() (err error) {
		titles, err = queryAll(ctx, tx, scanTitleCount, `SELECT played IS NOT NULL, COALESCE(played, heard) AS title, COUNT(*), SUM(failed) FROM (
				SELECT CASE WHEN outcome = 'played' THEN COALESCE(NULLIF(match_info ->> '$.candidates[0].title', ''), NULLIF(match_info ->> '$.played', '')) END AS played,
					`+heardExpr+` AS heard, outcome = 'error' AS failed
				FROM request_log WHERE simulated = 0 AND ts >= ?1 AND ts < ?2 AND outcome <> 'asked')
			WHERE title IS NOT NULL GROUP BY 1, 2`, titleArgs...)

		return err
	})

	for _, read := range reads {
		if err := read(); err != nil {
			return RequestStats{}, fmt.Errorf("reading request stats: %w", err)
		}
	}

	out.Titles = foldTitles(titles, q.Top)

	return out, nil
}

// foldTitles counts spellings that differ only in case as one title, shown as played if any was, else in the spelling that sorts first, and keeps the top most asked for. SQLite's lower() folds only ASCII, so this is done here; the log is small.
func foldTitles(in []titleCount, top int) []StatCount {
	byKey := make(map[string]int, len(in))
	fold := cases.Fold()

	var out []titleCount

	for _, t := range in {
		key := fold.String(t.Key)

		i, ok := byKey[key]
		if !ok {
			byKey[key] = len(out)
			out = append(out, t)

			continue
		}

		o := &out[i]
		if t.played && !o.played || t.played == o.played && t.Key < o.Key {
			o.Key, o.played = t.Key, t.played
		}

		o.Total += t.Total
		o.Failed += t.Failed
	}

	slices.SortFunc(out, func(x, y titleCount) int { return cmp.Or(cmp.Compare(y.Total, x.Total), cmp.Compare(x.Key, y.Key)) })

	counts := make([]StatCount, 0, min(top, len(out)))
	for _, t := range out[:min(top, len(out))] {
		counts = append(counts, t.StatCount)
	}

	return counts
}

func scanStatCount(s scanner) (StatCount, error) {
	var (
		c       StatCount
		quarter int64
	)

	err := s.Scan(&quarter, &c.Key, &c.Total, &c.Failed)
	c.Start = fromMillis(quarter)

	return c, mapErr(err)
}

func scanTitleCount(s scanner) (titleCount, error) {
	var c titleCount

	err := s.Scan(&c.played, &c.Key, &c.Total, &c.Failed)

	return c, mapErr(err)
}
