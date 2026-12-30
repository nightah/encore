package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func logged(device, intent, outcome string, slots map[string]string, match map[string]any) *RequestLogEntry {
	e := &RequestLogEntry{DeviceID: device, Intent: intent, Outcome: outcome, Locale: "en-AU"}
	if slots != nil {
		e.Slots, _ = json.Marshal(slots)
	}

	if match != nil {
		e.Match, _ = json.Marshal(match)
	}

	return e
}

func insertAt(t *testing.T, repo RequestLog, clk *clock, step time.Duration, e *RequestLogEntry) int64 {
	t.Helper()
	clk.Advance(step)
	require.NoError(t, repo.Insert(t.Context(), e))

	return e.ID
}

func TestUnmatchedGroupsWhatWentWrong(t *testing.T) {
	db, clk := openTest(t, Options{})
	ctx := t.Context()
	repo := db.RequestLog()

	notFound := map[string]any{"target": "Lounge", "normalized": "the matrx", "decision": "not_found"}
	insertAt(t, repo, clk, time.Minute, logged("echo-1", "PlayMovieIntent", "not_found", map[string]string{"Movie": "The Matrx"}, notFound))
	lastMatrix := insertAt(t, repo, clk, time.Minute, logged("echo-2", "PlayMovieIntent", "not_found", map[string]string{"Movie": "the Matrx"}, notFound))

	// A title too close to call, then an answer Alexa couldn't map and a session it gave up on: all three are about "bluey".
	asked := map[string]any{"target": "Bedroom", "normalized": "bluey", "decision": "ask"}
	insertAt(t, repo, clk, time.Minute, logged("echo-1", "PlayShowIntent", "asked", map[string]string{"Show": "Bluey"}, asked))
	insertAt(t, repo, clk, 5*time.Second, logged("echo-1", "AMAZON.FallbackIntent", "ok", nil, nil))
	lastBluey := insertAt(t, repo, clk, 5*time.Second, logged("echo-1", "SessionEndedRequest", "ok", nil, map[string]any{"note": "session ended: EXCEEDED_MAX_REPROMPTS"}))

	// What went fine, a session the user ended, and the simulator's requests are left out.
	insertAt(t, repo, clk, time.Minute, logged("echo-1", "PlayMovieIntent", "played", map[string]string{"Movie": "Up"}, map[string]any{"target": "Lounge", "normalized": "up", "decision": "play"}))
	insertAt(t, repo, clk, time.Second, logged("echo-1", "SessionEndedRequest", "ok", nil, map[string]any{"note": "session ended: USER_INITIATED"}))
	sim := logged("echo-1", "PlayMovieIntent", "not_found", nil, map[string]any{"normalized": "simulated", "decision": "not_found"})
	sim.Simulated = true
	insertAt(t, repo, clk, time.Second, sim)

	// A fallback long after the device's last request has no words to borrow.
	lastFallback := insertAt(t, repo, clk, time.Hour, logged("echo-1", "AMAZON.FallbackIntent", "ok", nil, nil))

	got, err := repo.Unmatched(ctx, UnmatchedQuery{})
	require.NoError(t, err)
	require.Len(t, got, 3)

	assert.Equal(t, UnmatchedPhrase{Phrase: "", Count: 1, LastSeen: clk.Now(), LastRequestID: lastFallback, Locale: "", Reasons: []string{UnmatchedFallback}}, got[0])

	assert.Equal(t, "bluey", got[1].Phrase)
	assert.Equal(t, "Bluey", got[1].Heard)
	assert.Equal(t, 1, got[1].Count, "one exchange counts once")
	assert.Equal(t, lastBluey, got[1].LastRequestID)
	assert.Equal(t, "Bedroom", got[1].Target)
	assert.Equal(t, "en-AU", got[1].Locale)
	assert.Equal(t, []string{UnmatchedFallback, UnmatchedLowConfidence, UnmatchedReprompts}, got[1].Reasons)

	assert.Equal(t, "the matrx", got[2].Phrase)
	assert.Equal(t, "the Matrx", got[2].Heard, "the words as last heard")
	assert.Equal(t, 2, got[2].Count)
	assert.Equal(t, lastMatrix, got[2].LastRequestID)
	assert.Equal(t, []string{UnmatchedNotFound}, got[2].Reasons)

	target, err := repo.UnmatchedTarget(ctx, lastBluey)
	require.NoError(t, err)
	assert.Equal(t, "Bedroom", target, "the question's instance")

	_, err = repo.UnmatchedTarget(ctx, sim.ID)
	require.ErrorIs(t, err, ErrNotFound)

	only, err := repo.Unmatched(ctx, UnmatchedQuery{Targets: []string{"Lounge"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"", "the matrx"}, phrases(only), "phrases aimed at no instance are kept")

	none, err := repo.Unmatched(ctx, UnmatchedQuery{Targets: []string{}})
	require.NoError(t, err)
	assert.Equal(t, []string{""}, phrases(none))

	page, err := repo.Unmatched(ctx, UnmatchedQuery{Limit: 1, Offset: 1})
	require.NoError(t, err)
	assert.Equal(t, []string{"bluey", "the matrx"}, phrases(page), "one more than the limit says there are more")
}

func TestUnmatchedFallbackBorrowsOnlyFromAQuestion(t *testing.T) {
	db, clk := openTest(t, Options{})
	repo := db.RequestLog()

	insertAt(t, repo, clk, time.Second, logged("echo-1", "PlayMovieIntent", "played", map[string]string{"Movie": "Up"}, map[string]any{"target": "Lounge", "normalized": "up", "decision": "play"}))
	insertAt(t, repo, clk, 5*time.Second, logged("echo-1", "AMAZON.FallbackIntent", "ok", nil, nil))

	got, err := repo.Unmatched(t.Context(), UnmatchedQuery{})
	require.NoError(t, err)
	assert.Equal(t, []string{""}, phrases(got), "a title that played has nothing to do with the fallback after it")
}

func TestUnmatchedFallbackAfterAnEndedExchange(t *testing.T) {
	question := logged("echo-1", "PlayMovieIntent", "asked", map[string]string{"Movie": "Dune"}, map[string]any{"target": "Lounge", "normalized": "dune", "decision": "ask"})
	testCases := []struct {
		name     string
		have     *RequestLogEntry
		expected []string
	}{
		{name: "ShouldNotBorrowOnceTheQuestionWasAnswered", have: logged("echo-1", "ChooseMatch", "played", map[string]string{"Which": "first"}, map[string]any{"target": "Lounge", "played": "Dune"}), expected: []string{"", "dune"}},
		{name: "ShouldNotBorrowOnceTheSessionEnded", have: logged("echo-1", "SessionEndedRequest", "ok", nil, map[string]any{"note": "session ended: USER_INITIATED"}), expected: []string{"", "dune"}},
		{name: "ShouldNotBorrowOnceTheQuestionWasCancelled", have: logged("echo-1", "AMAZON.CancelIntent", "", nil, nil), expected: []string{"", "dune"}},
		{name: "ShouldBorrowAcrossAnotherFallback", have: logged("echo-1", "AMAZON.FallbackIntent", "", nil, nil), expected: []string{"dune"}},
		{name: "ShouldBorrowWhenTheQuestionWasAskedAgain", have: logged("echo-1", "AMAZON.HelpIntent", "", nil, nil), expected: []string{"dune"}},
		{name: "ShouldBorrowWhenAnotherEchoWasAskedSomething", have: logged("echo-2", "PlayMovieIntent", "played", map[string]string{"Movie": "Up"}, nil), expected: []string{"dune"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, clk := openTest(t, Options{})
			repo := db.RequestLog()

			asked := *question
			insertAt(t, repo, clk, time.Second, &asked)
			insertAt(t, repo, clk, 5*time.Second, tc.have)
			insertAt(t, repo, clk, 5*time.Second, logged("echo-1", "AMAZON.FallbackIntent", "", nil, nil))

			got, err := repo.Unmatched(t.Context(), UnmatchedQuery{})
			require.NoError(t, err)
			assert.Equal(t, tc.expected, phrases(got))
		})
	}
}

func TestUnmatchedGroupsAccentedCaseVariants(t *testing.T) {
	db, clk := openTest(t, Options{})
	repo := db.RequestLog()

	for _, answer := range []string{"Écho", "écho", "e\u0301cho"} {
		insertAt(t, repo, clk, time.Second, logged("echo-1", "ChooseMatch", "ok", map[string]string{"Answer": answer}, map[string]any{"note": "fallback"}))
	}

	got, err := repo.Unmatched(t.Context(), UnmatchedQuery{})
	require.NoError(t, err)
	require.Equal(t, []string{"écho"}, phrases(got))
	assert.Equal(t, 3, got[0].Count)

	clk.Advance(time.Second)
	require.NoError(t, repo.DismissUnmatched(t.Context(), got[0].Phrase, 0))

	got, err = repo.Unmatched(t.Context(), UnmatchedQuery{})
	require.NoError(t, err)
	assert.Empty(t, got, "one dismissal hides every spelling")
}

func TestUnmatchedHeardIsTheTitleAskedFor(t *testing.T) {
	testCases := []struct {
		name     string
		slots    map[string]string
		match    map[string]any
		expected string
	}{
		{name: "ShouldPreferASongToItsArtistAndAlbum", slots: map[string]string{"Song": "Yesterday", "Artist": "Queen", "Album": "Help"}, expected: "Yesterday"},
		{name: "ShouldPreferAnAlbumToItsArtist", slots: map[string]string{"Album": "Abbey Road", "Artist": "Queen"}, expected: "Abbey Road"},
		{name: "ShouldPreferAMusicVideoToItsArtist", slots: map[string]string{"MusicVideo": "Thriller", "Artist": "Queen"}, expected: "Thriller"},
		{name: "ShouldLeaveOutARoomTheSearchDid", slots: map[string]string{"Query": "Fuzz in the bedroom"}, match: map[string]any{"query": "Fuzz", "normalized": "fuzz", "decision": "not_found"}, expected: "Fuzz"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, clk := openTest(t, Options{})
			repo := db.RequestLog()
			insertAt(t, repo, clk, time.Second, logged("echo-1", "PlayMedia", "not_found", tc.slots, tc.match))

			got, err := repo.Unmatched(t.Context(), UnmatchedQuery{})
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tc.expected, got[0].Heard)
			assert.Equal(t, strings.ToLower(tc.expected), got[0].Phrase)
		})
	}
}

func TestUnmatchedAnswerOutsideAQuestionIsAFallback(t *testing.T) {
	db, clk := openTest(t, Options{})
	repo := db.RequestLog()

	insertAt(t, repo, clk, time.Second, logged("echo-1", "ChooseMatch", "ok", map[string]string{"Answer": "Blorp"}, map[string]any{"note": "fallback"}))
	insertAt(t, repo, clk, time.Second, logged("echo-1", "PlayChannelIntent", "not_found", map[string]string{"Channel": "Channel Nine"}, nil))
	insertAt(t, repo, clk, time.Second, logged("echo-1", "PlayMusicVideoIntent", "not_found", map[string]string{"MusicVideo": "Thriller"}, nil))

	got, err := repo.Unmatched(t.Context(), UnmatchedQuery{})
	require.NoError(t, err)
	assert.Equal(t, []string{"thriller", "channel nine", "blorp"}, phrases(got))
	assert.Equal(t, []string{UnmatchedFallback}, got[2].Reasons)
	assert.Equal(t, "Blorp", got[2].Heard)
}

func TestUnmatchedPhraseWithoutNormalizedFallsBackToSlot(t *testing.T) {
	db, clk := openTest(t, Options{})
	repo := db.RequestLog()

	insertAt(t, repo, clk, time.Second, logged("echo-1", "PlaySongIntent", "not_found", map[string]string{"Song": "  Dancing Queen "}, nil))

	got, err := repo.Unmatched(t.Context(), UnmatchedQuery{Limit: -1, Offset: -3})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "dancing queen", got[0].Phrase)
}

func TestDismissUnmatchedHidesUntilItGoesWrongAgain(t *testing.T) {
	db, clk := openTest(t, Options{})
	ctx := t.Context()
	repo := db.RequestLog()
	miss := func() *RequestLogEntry {
		return logged("echo-1", "PlayMovieIntent", "not_found", map[string]string{"Movie": "Dune"}, map[string]any{"normalized": "dune", "decision": "not_found"})
	}

	insertAt(t, repo, clk, time.Second, miss())
	insertAt(t, repo, clk, time.Second, miss())

	clk.Advance(time.Second)
	require.NoError(t, repo.DismissUnmatched(ctx, "dune", 0))

	got, err := repo.Unmatched(ctx, UnmatchedQuery{})
	require.NoError(t, err)
	assert.Empty(t, got)

	insertAt(t, repo, clk, time.Second, miss())

	got, err = repo.Unmatched(ctx, UnmatchedQuery{})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].Count, "only what went wrong since the dismissal counts")

	// Dismissing again moves the dismissal forward rather than failing.
	clk.Advance(time.Second)
	require.NoError(t, repo.DismissUnmatched(ctx, "dune", 0))

	got, err = repo.Unmatched(ctx, UnmatchedQuery{})
	require.NoError(t, err)
	assert.Empty(t, got)

	// A dismissal applies to one library's list only.
	require.NoError(t, repo.DismissUnmatched(ctx, "dune", 7))

	got, err = repo.Unmatched(ctx, UnmatchedQuery{LibraryID: 8})
	require.NoError(t, err)
	assert.Equal(t, []string{"dune"}, phrases(got), "dismissed in library 7, not in library 8")

	got, err = repo.Unmatched(ctx, UnmatchedQuery{LibraryID: 7})
	require.NoError(t, err)
	assert.Empty(t, got)

	// Dismissals age out with the requests they hid.
	clk.Advance(DefaultRequestLogMaxAge + time.Hour)
	require.NoError(t, repo.Prune(ctx))

	var n int
	require.NoError(t, db.read.QueryRowContext(ctx, `SELECT COUNT(*) FROM unmatched_dismissals`).Scan(&n))
	assert.Zero(t, n)
}

func TestUnmatchedFailures(t *testing.T) {
	db, _ := openTest(t, Options{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := db.RequestLog().Unmatched(ctx, UnmatchedQuery{})
	require.ErrorContains(t, err, "grouping unmatched phrases")

	err = db.RequestLog().DismissUnmatched(ctx, "dune", 0)
	require.ErrorContains(t, err, "dismissing unmatched phrase")

	_, err = db.RequestLog().UnmatchedTarget(ctx, 1)
	require.ErrorContains(t, err, "finding the target of unmatched request 1")

	require.NoError(t, db.Close())

	_, err = db.RequestLog().Unmatched(t.Context(), UnmatchedQuery{})
	require.Error(t, err)
}

func phrases(ps []UnmatchedPhrase) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Phrase
	}

	return out
}

// seedLargeLog fills the request log with n requests from 20 Echo devices, a third of which went wrong across 500 phrases.
func seedLargeLog(b *testing.B, db *DB, n int) {
	b.Helper()

	start := time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC).UnixMilli()

	tx, err := db.write.BeginTx(b.Context(), nil)
	require.NoError(b, err)

	stmt, err := tx.PrepareContext(b.Context(), `INSERT INTO request_log (ts, device_id, locale, intent, slots, match_info, outcome) VALUES (?, ?, 'en-AU', ?, ?, ?, ?)`)
	require.NoError(b, err)

	for i := range n {
		var (
			intent, outcome = "PlayMovieIntent", "played"
			slots, match    sql.NullString
		)

		phrase := fmt.Sprintf("title %d", i%500)
		slots = sql.NullString{String: fmt.Sprintf(`{"Movie":%q}`, phrase), Valid: true}

		switch i % 9 {
		case 0:
			outcome = "not_found"
			match = sql.NullString{String: fmt.Sprintf(`{"target":"Lounge","normalized":%q,"decision":"not_found"}`, phrase), Valid: true}
		case 1:
			outcome = "asked"
			match = sql.NullString{String: fmt.Sprintf(`{"target":"Lounge","normalized":%q,"decision":"ask"}`, phrase), Valid: true}
		case 2:
			intent, outcome, slots = "AMAZON.FallbackIntent", "ok", sql.NullString{}
		default:
			match = sql.NullString{String: fmt.Sprintf(`{"target":"Lounge","normalized":%q,"decision":"play"}`, phrase), Valid: true}
		}

		_, err := stmt.ExecContext(b.Context(), start+int64(i)*1000, fmt.Sprintf("echo-%d", i%20), intent, slots, match, outcome)
		require.NoError(b, err)
	}

	require.NoError(b, stmt.Close())
	require.NoError(b, tx.Commit())
}

func BenchmarkUnmatched(b *testing.B) {
	for _, n := range []int{500, 50_000} {
		b.Run(fmt.Sprintf("log=%d", n), func(b *testing.B) {
			db, err := Open(b.Context(), Options{Path: b.TempDir() + "/" + FileName, RequestLog: RequestLogRetention{MaxEntries: n}})
			require.NoError(b, err)
			b.Cleanup(func() { _ = db.Close() })

			seedLargeLog(b, db, n)

			for b.Loop() {
				got, err := db.RequestLog().Unmatched(b.Context(), UnmatchedQuery{Limit: 50, Targets: []string{"Lounge"}})
				if err != nil || len(got) == 0 {
					b.Fatal(err, len(got))
				}
			}
		})
	}
}
