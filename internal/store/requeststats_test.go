package store

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var statsTitleSlots = []string{"Movie", "Show", "Query", "Channel"}

func TestRequestLogStats(t *testing.T) {
	db, clk := openTest(t, Options{})
	ctx := t.Context()
	repo := db.RequestLog()
	start := clk.Now()

	played := func(title string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"decision":"auto","candidates":[{"title":%q,"score":0.98}]}`, title))
	}

	for _, e := range []RequestLogEntry{
		{Time: start, DeviceID: "lounge", Intent: "PlayMovieIntent", Slots: json.RawMessage(`{"Movie":"the matrix"}`), Match: played("The Matrix"), Outcome: "played"},
		{Time: start.Add(5 * time.Minute), DeviceID: "lounge", Intent: "PlayMovieIntent", Slots: json.RawMessage(`{"Movie":"THE MATRIX"}`), Outcome: "not_found"},
		{Time: start.Add(20 * time.Minute), DeviceID: "kitchen", Intent: "PlayShowIntent", Slots: json.RawMessage(`{"Movie":"","Show":"bluey"}`), Outcome: "asked"},
		{Time: start.Add(40 * time.Minute), DeviceID: "kitchen", Intent: "PauseIntent", Outcome: ""},
		{Time: start.Add(41 * time.Minute), DeviceID: "", Intent: "PauseIntent", Outcome: "error", Match: json.RawMessage(`{"error":"no kodi instance: echo not linked"}`)},
		{Time: start.Add(42 * time.Minute), DeviceID: "kitchen", Intent: "PlayShowIntent", Slots: json.RawMessage(`{"Show":"Bluey"}`), Outcome: "error", Match: json.RawMessage(`{"error":"kodi unreachable"}`)},
		// A question's answer plays without a library match: the played item's title counts, not the answer's slots.
		{Time: start.Add(43 * time.Minute), DeviceID: "kitchen", Intent: "AMAZON.SelectIntent", Slots: json.RawMessage(`{"Which":"the second one"}`), Match: json.RawMessage(`{"played":"Élite"}`), Outcome: "played"},
		{Time: start.Add(44 * time.Minute), DeviceID: "kitchen", Intent: "PlayShowIntent", Slots: json.RawMessage(`{"Show":"élite"}`), Outcome: "not_found"},
		{Time: start.Add(45 * time.Minute), DeviceID: "kitchen", Intent: "WatchChannelIntent", Slots: json.RawMessage(`{"Channel":"ABC News"}`), Outcome: "not_found"},
		// Left out: the simulator's, one before the range and one at its end.
		{Time: start.Add(10 * time.Minute), DeviceID: "sim", Intent: "PauseIntent", Simulated: true},
		{Time: start.Add(-time.Minute), DeviceID: "lounge", Intent: "PauseIntent"},
		{Time: start.Add(time.Hour), DeviceID: "lounge", Intent: "PauseIntent"},
	} {
		require.NoError(t, repo.Insert(ctx, &e))
	}

	got, err := repo.Stats(ctx, RequestStatsQuery{From: start, To: start.Add(time.Hour), TitleSlots: statsTitleSlots, UnlinkedError: "echo not linked"})
	require.NoError(t, err)

	assert.Equal(t, []StatCount{
		{Start: start, Total: 2},
		{Start: start.Add(15 * time.Minute), Total: 1},
		{Start: start.Add(30 * time.Minute), Total: 5, Failed: 2},
		{Start: start.Add(45 * time.Minute), Total: 1},
	}, got.Quarters, "quarters with no requests are left out")
	assert.Equal(t, []StatCount{
		{Key: "PlayShowIntent", Total: 3, Failed: 1},
		{Key: "PauseIntent", Total: 2, Failed: 1},
		{Key: "PlayMovieIntent", Total: 2},
		{Key: "AMAZON.SelectIntent", Total: 1},
		{Key: "WatchChannelIntent", Total: 1},
	}, got.Intents)
	assert.Equal(t, []StatCount{
		{Key: "kitchen", Total: 6, Failed: 1},
		{Key: "lounge", Total: 2},
		{Key: "", Total: 1, Failed: 1},
	}, got.Devices)
	assert.Equal(t, []StatCount{
		{Key: "not_found", Total: 3},
		{Key: "played", Total: 2},
		{Key: "asked", Total: 1},
		{Key: "error", Total: 1, Failed: 1},
		{Key: "ok", Total: 1},
		{Key: "unlinked", Total: 1, Failed: 1},
	}, got.Outcomes)
	assert.Equal(t, []StatCount{
		{Key: "The Matrix", Total: 2},
		{Key: "Élite", Total: 2},
		{Key: "ABC News", Total: 1},
		{Key: "Bluey", Total: 1, Failed: 1},
	}, got.Titles, "spellings differing in case, accented ones included, count once, under the played title if there is one; a question's title waits for its answer")
}

func TestRequestLogStatsDefaults(t *testing.T) {
	db, clk := openTest(t, Options{})
	ctx := t.Context()
	repo := db.RequestLog()

	for i := range DefaultStatsTop + 2 {
		require.NoError(t, repo.Insert(ctx, &RequestLogEntry{Intent: fmt.Sprintf("Intent%02d", i), Slots: json.RawMessage(`{"Movie":"x"}`), Outcome: "error"}))
	}

	got, err := repo.Stats(ctx, RequestStatsQuery{From: clk.Now().Add(-time.Hour), To: clk.Now().Add(time.Hour)})
	require.NoError(t, err)
	assert.Len(t, got.Intents, DefaultStatsTop, "zero Top takes the default")
	assert.Empty(t, got.Titles, "with no title slots, nothing was heard")
	assert.Equal(t, []StatCount{{Key: "error", Total: DefaultStatsTop + 2, Failed: DefaultStatsTop + 2}}, got.Outcomes, "with no unlinked error, no failure is an unlinked Echo's")
}

func TestRequestLogStatsTitleSlots(t *testing.T) {
	db, clk := openTest(t, Options{})
	ctx := t.Context()
	repo := db.RequestLog()

	require.NoError(t, repo.Insert(ctx, &RequestLogEntry{Slots: json.RawMessage(`{"Movie":"dune"}`), Outcome: "not_found"}))
	require.NoError(t, repo.Insert(ctx, &RequestLogEntry{Slots: json.RawMessage(`{"Show":"bluey"}`), Outcome: "not_found"}))

	testCases := []struct {
		name string
		have []string
		want []StatCount
	}{
		{name: "ShouldHearNothingWithoutSlots", have: nil, want: []StatCount{}},
		{name: "ShouldReadOneSlot", have: []string{"Movie"}, want: []StatCount{{Key: "dune", Total: 1}}},
		{name: "ShouldReadEverySlot", have: []string{"Movie", "Show"}, want: []StatCount{{Key: "bluey", Total: 1}, {Key: "dune", Total: 1}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.Stats(ctx, RequestStatsQuery{From: clk.Now().Add(-time.Hour), To: clk.Now().Add(time.Hour), TitleSlots: tc.have})
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Titles)
		})
	}
}

func TestFoldTitles(t *testing.T) {
	testCases := []struct {
		name string
		have []titleCount
		want []StatCount
	}{
		{name: "ShouldFoldAGreekFinalSigma", have: []titleCount{{StatCount: StatCount{Key: "ΚΌΣΜΟΣ", Total: 1}}, {StatCount: StatCount{Key: "Κόσμος", Total: 2}, played: true}}, want: []StatCount{{Key: "Κόσμος", Total: 3}}},
		{name: "ShouldFoldASharpS", have: []titleCount{{StatCount: StatCount{Key: "Der große Diktator", Total: 1}, played: true}, {StatCount: StatCount{Key: "DER GROSSE DIKTATOR", Total: 1}}}, want: []StatCount{{Key: "Der große Diktator", Total: 2}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, foldTitles(tc.have, DefaultStatsTop))
		})
	}
}

// BenchmarkRequestLogStats counts a large log: a busy household over a long retention window.
func BenchmarkRequestLogStats(b *testing.B) {
	const entries = 100_000

	clk := &clock{t: time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC)}
	db, err := Open(b.Context(), Options{Path: b.TempDir() + "/" + FileName, Now: clk.Now, RequestLog: RequestLogRetention{MaxEntries: entries, MaxAge: 365 * 24 * time.Hour}})
	require.NoError(b, err)
	b.Cleanup(func() { _ = db.Close() })

	start := clk.Now().Add(-30 * 24 * time.Hour)
	intents := []string{"PlayMovieIntent", "PlayShowIntent", "PauseIntent", "ResumeIntent", "WhatsPlayingIntent", "VolumeIntent"}
	outcomes := []string{"played", "ok", "asked", "not_found", "error"}

	tx, err := db.write.BeginTx(b.Context(), nil)
	require.NoError(b, err)

	for i := range entries {
		slots := fmt.Sprintf(`{"Movie":"title %d"}`, i%500)
		match := fmt.Sprintf(`{"decision":"auto","candidates":[{"title":"Title %d","score":0.9}]}`, i%500)
		_, err := tx.ExecContext(b.Context(), `INSERT INTO request_log (ts, device_id, intent, slots, match_info, outcome, simulated) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			toMillis(start.Add(time.Duration(i)*26*time.Second)), fmt.Sprintf("echo-%d", i%8), intents[i%len(intents)], slots, match, outcomes[i%len(outcomes)], i%50 == 0)
		require.NoError(b, err)
	}

	require.NoError(b, tx.Commit())

	q := RequestStatsQuery{From: clk.Now().Add(-7 * 24 * time.Hour), To: clk.Now(), TitleSlots: statsTitleSlots, UnlinkedError: "echo not linked"}

	b.ReportAllocs()

	for b.Loop() {
		if _, err := db.RequestLog().Stats(b.Context(), q); err != nil {
			b.Fatal(err)
		}
	}
}
