package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nightah/encore/internal/store"
)

func TestUnmatchedPhrases(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, mutate: func(o *Options) {
		o.Libraries = stubLibraries{list: []Library{
			{ID: 7, Members: []LibraryMember{{InstanceID: 1, Name: "Lounge"}, {InstanceID: 2, Name: "Den"}}},
			{ID: 8, Members: []LibraryMember{{InstanceID: 3, Name: "Bedroom"}}},
		}}
	}})
	c := h.admin()
	ctx := t.Context()

	entries := []store.RequestLogEntry{
		{DeviceID: "amzn1.ask.device.DEN", Intent: "WatchMovie", Slots: json.RawMessage(`{"Movie":"Hot Fuz"}`), Outcome: "not_found", Match: json.RawMessage(`{"target":"Den","normalized":"hot fuz","decision":"not_found"}`)},
		{DeviceID: "amzn1.ask.device.BED", Intent: "WatchShow", Slots: json.RawMessage(`{"Show":"Bluey"}`), Outcome: "asked", Match: json.RawMessage(`{"target":"Bedroom","normalized":"bluey","decision":"ask"}`)},
		{DeviceID: "amzn1.ask.device.ATTIC", Intent: "WatchShow", Slots: json.RawMessage(`{"Show":"Severence"}`), Outcome: "not_found", Match: json.RawMessage(`{"target":"Attic","normalized":"severence","decision":"not_found"}`)},
		{DeviceID: "amzn1.ask.device.DEN", Intent: "WatchMovie", Slots: json.RawMessage(`{"Movie":"Up"}`), Outcome: "played", Match: json.RawMessage(`{"target":"Den","normalized":"up","decision":"play"}`)},
	}

	for i := range entries {
		require.NoError(t, h.app.DB().RequestLog().Insert(ctx, &entries[i]))
	}

	var page UnmatchedPage

	c.json(http.MethodGet, "/api/v1/requests/unmatched", nil, http.StatusOK, &page)
	require.Len(t, page.Items, 3)
	assert.Nil(t, page.NextOffset)

	got := page.Items[2]
	assert.Equal(t, "hot fuz", got.Phrase)
	assert.Equal(t, "Hot Fuz", got.Heard)
	assert.Equal(t, 1, got.Count)
	assert.Equal(t, entries[0].ID, got.LastRequestID)
	assert.Equal(t, []string{"not_found"}, got.Reasons)
	require.NotNil(t, got.LibraryID)
	assert.Equal(t, int64(7), *got.LibraryID, "the library of the instance it was aimed at")
	assert.Nil(t, page.Items[0].LibraryID, "an instance in no library has none")
	assert.Equal(t, []string{"low_confidence"}, page.Items[1].Reasons)

	c.json(http.MethodGet, "/api/v1/requests/unmatched?library_id=7", nil, http.StatusOK, &page)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "hot fuz", page.Items[0].Phrase)

	c.json(http.MethodGet, "/api/v1/requests/unmatched?limit=2", nil, http.StatusOK, &page)
	require.Len(t, page.Items, 2)
	require.NotNil(t, page.NextOffset)
	assert.Equal(t, 2, *page.NextOffset)

	c.json(http.MethodGet, "/api/v1/requests/unmatched?limit=2&offset=2", nil, http.StatusOK, &page)
	require.Len(t, page.Items, 1)
	assert.Nil(t, page.NextOffset)

	assert.Equal(t, http.StatusNotFound, c.do(http.MethodGet, "/api/v1/requests/unmatched?library_id=99", nil).status)

	for _, q := range []string{"?limit=0", "?limit=101", "?offset=-1"} {
		assert.Equal(t, http.StatusUnprocessableEntity, c.do(http.MethodGet, "/api/v1/requests/unmatched"+q, nil).status, q)
	}

	assert.Equal(t, http.StatusNoContent, c.do(http.MethodPost, "/api/v1/requests/unmatched/dismiss", map[string]any{"phrase": "bluey", "library_id": 0}).status)

	c.json(http.MethodGet, "/api/v1/requests/unmatched", nil, http.StatusOK, &page)
	assert.Len(t, page.Items, 2, "a dismissed phrase is hidden")

	// Dismissing in one list leaves the other lists alone.
	c.json(http.MethodGet, "/api/v1/requests/unmatched?library_id=8", nil, http.StatusOK, &page)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "bluey", page.Items[0].Phrase, "dismissed from every library's list, still in library 8's")

	assert.Equal(t, http.StatusNoContent, c.do(http.MethodPost, "/api/v1/requests/unmatched/dismiss", map[string]any{"phrase": "bluey", "library_id": 8}).status)
	c.json(http.MethodGet, "/api/v1/requests/unmatched?library_id=8", nil, http.StatusOK, &page)
	assert.Empty(t, page.Items)

	fallback := store.RequestLogEntry{DeviceID: "amzn1.ask.device.BED", Intent: "AMAZON.FallbackIntent"}
	require.NoError(t, h.app.DB().RequestLog().Insert(ctx, &fallback))

	wordless := store.RequestLogEntry{DeviceID: "amzn1.ask.device.DEN", Intent: "AMAZON.FallbackIntent"}
	require.NoError(t, h.app.DB().RequestLog().Insert(ctx, &wordless))

	testCases := []struct {
		name     string
		have     int64
		expected Nullable[string]
	}{
		{name: "ShouldNameTheInstanceOfAMiss", have: entries[0].ID, expected: Some("Den")},
		{name: "ShouldTakeTheInstanceOfTheQuestionBeforeAFallback", have: fallback.ID, expected: Some("Bedroom")},
		{name: "ShouldNameNoInstanceForAFallbackWithoutAQuestion", have: wordless.ID, expected: Some("")},
		{name: "ShouldBeNullForARequestThatPlayed", have: entries[3].ID},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var got RequestDetail

			c.json(http.MethodGet, "/api/v1/requests/"+strconv.FormatInt(tc.have, 10), nil, http.StatusOK, &got)
			assert.Equal(t, tc.expected, got.UnmatchedTarget)
		})
	}

	// The request log's own routes still take an ID.
	var detail RequestDetail

	c.json(http.MethodGet, "/api/v1/requests/"+strconv.FormatInt(entries[0].ID, 10), nil, http.StatusOK, &detail)
	assert.Equal(t, entries[0].ID, detail.ID)

	// The libraries still answer, so the request log is what fails.
	require.NoError(t, h.app.DB().Close())

	_, err := h.api.listUnmatched(ctx, 20, 0, 0)
	require.ErrorContains(t, err, "grouping unmatched phrases")
}

func TestUnmatchedPhrasesWithoutLibraries(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, mutate: func(o *Options) {
		o.Libraries = stubLibraries{err: errors.New("catalog unavailable")}
	}})

	assert.Equal(t, http.StatusInternalServerError, h.admin().do(http.MethodGet, "/api/v1/requests/unmatched", nil).status)
}
