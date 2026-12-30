package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nightah/encore/internal/adapter/alexa"
	"github.com/nightah/encore/internal/backend/kodi/fakekodi"
	"github.com/nightah/encore/internal/store"
	"github.com/nightah/encore/internal/testkit"
)

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation(name)
	require.NoError(t, err)

	return loc
}

func TestStatsBuckets(t *testing.T) {
	t.Parallel()

	melbourne := mustZone(t, "Australia/Melbourne")

	// Clocks in Melbourne went forward an hour at 2am on 4 October 2026.
	now := time.Date(2026, 10, 4, 12, 40, 0, 0, melbourne)

	hours, bucket := statsBuckets(now, melbourne, 1)
	assert.Equal(t, bucketHour, bucket)
	require.Len(t, hours, statsHours)
	assert.Equal(t, time.Date(2026, 10, 4, 12, 0, 0, 0, melbourne), hours[23], "the last hour is the current one")
	assert.Equal(t, time.Date(2026, 10, 3, 12, 0, 0, 0, melbourne), hours[0], "24 hours of elapsed time, though the clocks skipped one")

	for _, h := range hours {
		assert.Zero(t, h.Minute(), "each starts on the hour")
	}

	days, bucket := statsBuckets(now.AddDate(0, 0, 1), melbourne, 7)
	assert.Equal(t, bucketDay, bucket)
	require.Len(t, days, 7)
	assert.Equal(t, time.Date(2026, 9, 29, 0, 0, 0, 0, melbourne), days[0])
	assert.Equal(t, time.Date(2026, 10, 5, 0, 0, 0, 0, melbourne), days[6], "today is the last day")
	assert.Equal(t, 23*time.Hour, days[6].Sub(days[5]), "the day the clocks went forward is shorter")
}

func TestStatsBucketsInARepeatedHour(t *testing.T) {
	t.Parallel()

	// Clocks in Melbourne went back an hour at 3am on 5 April 2026, so 2am to 3am came twice.
	testCases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{name: "ShouldEndInTheFirstOccurrence", now: time.Date(2026, 4, 4, 15, 30, 0, 0, time.UTC), want: time.Date(2026, 4, 4, 15, 0, 0, 0, time.UTC)},
		{name: "ShouldEndInTheSecondOccurrence", now: time.Date(2026, 4, 4, 16, 30, 0, 0, time.UTC), want: time.Date(2026, 4, 4, 16, 0, 0, 0, time.UTC)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hours, _ := statsBuckets(tc.now, mustZone(t, "Australia/Melbourne"), 1)
			assert.Equal(t, tc.want, hours[23].UTC())
			assert.Equal(t, tc.want.Add(-23*time.Hour), hours[0].UTC())
		})
	}
}

func TestFoldStats(t *testing.T) {
	t.Parallel()

	// Kolkata is half an hour off the hour from UTC, so quarter hours add up to its hours where whole UTC hours would not.
	kolkata := mustZone(t, "Asia/Kolkata")
	now := time.Date(2026, 11, 12, 10, 20, 0, 0, kolkata)
	starts, _ := statsBuckets(now, kolkata, 2)
	quarter := func(h, m, total, failed int) store.StatCount {
		return store.StatCount{Start: time.Date(2026, 11, 12, h, m, 0, 0, kolkata).UTC(), Total: total, Failed: failed}
	}

	lounge, kitchen, den := int64(1), int64(2), int64(3)
	devs := map[string]store.EchoDevice{
		"echo-lounge":  {ID: 10, DisplayName: "Lounge Echo", RoomID: lounge},
		"echo-show":    {ID: 11, DisplayName: "Lounge Show", RoomID: lounge},
		"echo-kitchen": {ID: 12, DisplayName: "Kitchen Echo", RoomID: kitchen},
		"echo-den":     {ID: 13, DisplayName: "", RoomID: den},
		"echo-spare":   {ID: 14, DisplayName: "Spare"},
	}
	rooms := map[int64]string{lounge: "Lounge", kitchen: "Kitchen", den: "Den"}

	got := foldStats(store.RequestStats{
		Quarters: []store.StatCount{
			// Before the first day: left out.
			{Start: starts[0].Add(-store.StatsQuarter), Total: 9},
			{Start: time.Date(2026, 11, 11, 23, 45, 0, 0, kolkata).UTC(), Total: 1},
			quarter(0, 0, 2, 0),
			quarter(9, 30, 1, 0),
			quarter(9, 45, 3, 1),
		},
		Intents:  []store.StatCount{{Key: "WatchMovie", Total: 4, Failed: 1}},
		Titles:   []store.StatCount{{Key: "Bluey", Total: 2}},
		Outcomes: []store.StatCount{{Key: "played", Total: 5}, {Key: "error", Total: 2, Failed: 2}},
		Devices: []store.StatCount{
			{Key: "echo-kitchen", Total: 3, Failed: 1},
			{Key: "echo-lounge", Total: 2},
			{Key: "echo-gone", Total: 1},
			{Key: "", Total: 1, Failed: 1},
			{Key: "echo-show", Total: 1},
			{Key: "echo-spare", Total: 1},
			{Key: "echo-den", Total: 1},
		},
	}, starts, kolkata, devs, rooms)

	assert.Equal(t, "Asia/Kolkata", got.Timezone)
	assert.Equal(t, starts[0], got.From)
	assert.Equal(t, []StatsBucket{{Start: starts[0], Local: "2026-11-11T00:00", Total: 1}, {Start: starts[1], Local: "2026-11-12T00:00", Total: 6, Failed: 1}}, got.OverTime)
	assert.Equal(t, 7, got.Total)
	assert.Equal(t, 1, got.Failed)
	require.Len(t, got.HourOfDay, statsHours)
	assert.Equal(t, StatsHour{Hour: 23, Total: 1}, got.HourOfDay[23])
	assert.Equal(t, StatsHour{Hour: 0, Total: 2}, got.HourOfDay[0])
	assert.Equal(t, StatsHour{Hour: 9, Total: 4, Failed: 1}, got.HourOfDay[9], "9:30 and 9:45 in Kolkata are both its 9 o'clock")
	assert.Equal(t, []StatsOutcome{{Outcome: "played", Total: 5}, {Outcome: "error", Total: 2}}, got.Outcomes)
	assert.Equal(t, []StatsCount{{Name: "WatchMovie", Total: 4, Failed: 1}}, got.Intents)
	assert.Equal(t, []StatsCount{{Name: "Bluey", Total: 2}}, got.Titles)

	id := func(v int64) *int64 { return &v }

	assert.Equal(t, []StatsDevice{
		{DeviceID: id(12), Name: "Kitchen Echo", RoomID: &kitchen, Room: "Kitchen", Total: 3, Failed: 1},
		{DeviceID: id(10), Name: "Lounge Echo", RoomID: &lounge, Room: "Lounge", Total: 2},
		{Total: 2, Failed: 1},
		{DeviceID: id(11), Name: "Lounge Show", RoomID: &lounge, Room: "Lounge", Total: 1},
		{DeviceID: id(14), Name: "Spare", Total: 1},
		{DeviceID: id(13), RoomID: &den, Room: "Den", Total: 1},
	}, got.Devices, "the Echos Encore doesn't know count as one, placed by use")
	assert.Equal(t, []StatsRoom{
		{RoomID: &kitchen, Name: "Kitchen", Total: 3, Failed: 1},
		{RoomID: &lounge, Name: "Lounge", Total: 3},
		{Total: 3, Failed: 1},
		{RoomID: &den, Name: "Den", Total: 1},
	}, got.Rooms, "ties go by name, no room after the named ones; the Echos in no room and those forgotten count together")
}

func TestFoldStatsEmpty(t *testing.T) {
	t.Parallel()

	starts, _ := statsBuckets(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC), time.UTC, 1)
	got := foldStats(store.RequestStats{}, starts, time.UTC, nil, nil)

	body, err := json.Marshal(got)
	require.NoError(t, err)

	for _, key := range []string{`"outcomes":[]`, `"intents":[]`, `"titles":[]`, `"devices":[]`, `"rooms":[]`} {
		assert.Contains(t, string(body), key, "empty lists are arrays, not null")
	}
}

func TestRequestStatsEndpoint(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true})
	c := h.admin()
	ctx := t.Context()
	db := h.app.DB()

	room := store.Room{Name: "Lounge"}
	require.NoError(t, db.Rooms().Create(ctx, &room))

	dev, err := db.EchoDevices().Seen(ctx, "amzn1.ask.device.LOUNGE")
	require.NoError(t, err)

	dev.DisplayName, dev.RoomID = "Lounge Echo", room.ID
	require.NoError(t, db.EchoDevices().Update(ctx, &dev))

	c.json(http.MethodPatch, "/api/v1/settings", map[string]any{"locale": map[string]any{"timezone": "Australia/Melbourne"}}, http.StatusOK, nil)

	now := time.Now()
	unlinked, err := json.Marshal(map[string]string{"error": "resolving target: " + alexa.ErrUnlinked.Error()})
	require.NoError(t, err)

	for _, e := range []store.RequestLogEntry{
		{Time: now.Add(-time.Minute), DeviceID: dev.AlexaDeviceID, Intent: "WatchShow", Slots: json.RawMessage(`{"Show":"bluey"}`), Outcome: "played", Match: json.RawMessage(`{"candidates":[{"title":"Bluey","score":1}]}`)},
		{Time: now.Add(-2 * time.Minute), DeviceID: "amzn1.ask.device.OTHER", Intent: "WatchShow", Slots: json.RawMessage(`{"Show":"Bluey"}`), Outcome: "error", Match: unlinked},
		{Time: now.Add(-3 * time.Minute), DeviceID: dev.AlexaDeviceID, Intent: "LaunchRequest", Simulated: true},
		{Time: now.Add(-48 * time.Hour), DeviceID: dev.AlexaDeviceID, Intent: "Pause"},
	} {
		require.NoError(t, db.RequestLog().Insert(ctx, &e))
	}

	var day RequestStats

	c.json(http.MethodGet, "/api/v1/requests/stats?days=1", nil, http.StatusOK, &day)
	assert.Equal(t, 1, day.Days)
	assert.Equal(t, bucketHour, day.Bucket)
	assert.Equal(t, "Australia/Melbourne", day.Timezone)
	assert.Len(t, day.OverTime, statsHours)
	assert.Equal(t, 2, day.Total, "the simulator's and the one two days ago are left out")
	assert.Equal(t, 1, day.Failed)
	assert.Equal(t, 2, day.OverTime[23].Total+day.OverTime[22].Total, "both land in the last hours")
	assert.Equal(t, []StatsOutcome{{Outcome: "played", Total: 1}, {Outcome: "unlinked", Total: 1}}, day.Outcomes)
	assert.Equal(t, []StatsCount{{Name: "Bluey", Total: 2, Failed: 1}}, day.Titles)
	assert.Equal(t, []StatsCount{{Name: "WatchShow", Total: 2, Failed: 1}}, day.Intents)
	require.Len(t, day.Devices, 2)
	assert.Equal(t, "Lounge Echo", day.Devices[0].Name)
	assert.Equal(t, "Lounge", day.Devices[0].Room)
	require.Len(t, day.Rooms, 2)
	assert.Equal(t, "Lounge", day.Rooms[0].Name)
	assert.Nil(t, day.Rooms[1].RoomID)

	var week RequestStats

	c.json(http.MethodGet, "/api/v1/requests/stats", nil, http.StatusOK, &week)
	assert.Equal(t, 7, week.Days, "a week by default")
	assert.Equal(t, bucketDay, week.Bucket)
	assert.Len(t, week.OverTime, 7)
	assert.Equal(t, 3, week.Total)

	testCases := []struct {
		name string
		have string
	}{
		{name: "ShouldRejectNoDays", have: "0"},
		{name: "ShouldRejectMoreDaysThanTheLogKeeps", have: "8"},
		{name: "ShouldRejectDaysThatAreNotANumber", have: "x"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, http.StatusUnprocessableEntity, c.do(http.MethodGet, "/api/v1/requests/stats?days="+tc.have, nil).status)
		})
	}
}

func TestRequestStatsCountsAnAnsweredQuestionOnce(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.loungeID()
	h.kodi.Update(func(l *fakekodi.Library) {
		l.Episodes = append(l.Episodes, fakekodi.Episode{EpisodeID: 301, TVShowID: 3, ShowTitle: "The Office (US)", Season: 1, Episode: 1, Title: "Pilot", Label: "1x01. Pilot", Runtime: 1380})
	})

	voice := &alexa.Handler{Service: h.api.opts.Actions, Speech: h.api.opts.Speech, Targets: h.app, Recorder: h.app.Recorder(), Log: h.api.log}

	logged := make(chan struct{}, 2)
	t.Cleanup(h.app.DB().RequestLog().Subscribe(func(store.RequestLogEntry) { logged <- struct{}{} }))

	var session map[string]any

	say := func(intent, slot, value string) string {
		t.Helper()

		env := alexa.RequestEnvelope{Version: "1.0", Session: alexa.Session{New: session == nil, Attributes: session}}
		env.Context.System.Device.DeviceID = "amzn1.ask.device.LOUNGE"
		env.Request = alexa.Request{Type: alexa.TypeIntent, RequestID: intent, Locale: "en-AU", Intent: alexa.Intent{Name: intent, Slots: map[string]alexa.Slot{slot: {Name: slot, Value: value}}}}

		body, err := json.Marshal(env)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		voice.ServeBody(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/alexa", nil), body)

		var resp alexa.ResponseEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.NotNil(t, resp.Response.OutputSpeech)

		session = resp.SessionAttributes

		return resp.Response.OutputSpeech.Text
	}

	assert.Contains(t, say("PlayMedia", "Query", "the office"), "Did you mean The Office")
	assert.Contains(t, say("ChooseMatch", "Which", "newer"), "Playing The Office (US)")

	<-logged
	<-logged

	var got RequestStats

	h.admin().json(http.MethodGet, "/api/v1/requests/stats?days=1", nil, http.StatusOK, &got)
	assert.ElementsMatch(t, []StatsOutcome{{Outcome: "asked", Total: 1}, {Outcome: "played", Total: 1}}, got.Outcomes)
	assert.Equal(t, []StatsCount{{Name: "The Office (US)", Total: 1}}, got.Titles)
}

func TestRequestStatsDatabaseErrors(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, harnessOpts{noKodi: true, env: []string{"ENCORE_DATA_DIR=" + dir}})
	c := h.admin()
	faults := testkit.NewFaults(t, filepath.Join(dir, store.FileName))

	testCases := []struct {
		name  string
		table string
	}{
		{name: "ShouldReportReadingTheRequestLog", table: "request_log"},
		{name: "ShouldReportReadingTheEchoDevices", table: "echo_devices"},
		{name: "ShouldReportReadingTheRooms", table: "rooms"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			faults.Inject(testkit.Fault{Op: testkit.Read, Table: tc.table})
			defer faults.Clear()

			assert.Equal(t, http.StatusInternalServerError, c.do(http.MethodGet, "/api/v1/requests/stats", nil).status)
		})
	}

	assert.Equal(t, http.StatusOK, c.do(http.MethodGet, "/api/v1/requests/stats", nil).status)
}

func TestFoldStatsNamesTheServersZone(t *testing.T) {
	t.Parallel()

	// Go names a server zone it was given no name for "Local"; browsers can't read that, so the offset names it and each bucket carries its own wall clock.
	local := time.FixedZone("Local", -7*60*60)
	starts, _ := statsBuckets(time.Date(2026, 11, 12, 10, 0, 0, 0, local), local, 2)

	got := foldStats(store.RequestStats{}, starts, local, nil, nil)

	assert.Equal(t, "UTC-07:00", got.Timezone)
	assert.Equal(t, "2026-11-11T00:00", got.OverTime[0].Local, "midnight where the server is, though 07:00 in UTC")
	assert.Equal(t, "2026-11-11T07:00:00Z", got.OverTime[0].Start.UTC().Format(time.RFC3339))
	assert.Equal(t, "Australia/Melbourne", zoneName(mustZone(t, "Australia/Melbourne"), starts[0]))
}

func TestZoneNameKeepsTheNameTZGives(t *testing.T) {
	server := time.Local

	t.Cleanup(func() { time.Local = server })

	// Go names the server's zone after TZ when it is set.
	time.Local = mustZone(t, "Australia/Melbourne")

	assert.Equal(t, "Australia/Melbourne", zoneName(time.Local, time.Now()))
}

func TestLocationFallsBackToTheServers(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true})
	require.NoError(t, h.app.DB().Close())

	assert.Equal(t, time.Local, h.api.location(t.Context()), "settings that can't be read leave the server's zone")
}
