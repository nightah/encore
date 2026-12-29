package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nightah/encore/internal/adapter/alexa"
	"github.com/nightah/encore/internal/store"
)

func (a *API) registerRequestStats(api huma.API) {
	huma.Register(api, protected(huma.Operation{
		OperationID: "getRequestStats", Method: http.MethodGet, Path: Prefix + "/requests/stats", Tags: []string{"requests"},
		Summary:     "Usage stats from the request log",
		Description: "Counts the requests Echos sent over the last days of the request log: per hour or day, per hour of the day, per outcome, intent, title, Echo device and room. Days and hours are the configured time zone's. The simulator's requests during deploy smoke tests are left out. The log keeps at most 500 requests, so a busy household's older days may be cut short.",
	}),
		func(ctx context.Context, in *struct {
			// The log keeps a week (store.DefaultRequestLogMaxAge), so a longer range would only ever read empty days.
			Days int `query:"days" default:"7" minimum:"1" maximum:"7" doc:"How many days to count. 1 counts the last 24 hours by the hour; more count whole days by the day, today included"`
		},
		) (*body[RequestStats], error) {
			s, err := a.requestStats(ctx, in.Days)

			return &body[RequestStats]{Body: s}, a.problemFor(ctx, err)
		})
}

func (a *API) requestStats(ctx context.Context, days int) (RequestStats, error) {
	loc, now := a.location(ctx), a.now()
	starts, bucket := statsBuckets(now, loc, days)

	raw, err := a.app.DB().RequestLog().Stats(ctx, store.RequestStatsQuery{From: starts[0], To: now, TitleSlots: statsTitleSlots, UnlinkedError: alexa.ErrUnlinked.Error()})
	if err != nil {
		return RequestStats{}, err
	}

	devs, err := a.deviceIndex(ctx)
	if err != nil {
		return RequestStats{}, err
	}

	rooms, err := a.app.DB().Rooms().List(ctx)
	if err != nil {
		return RequestStats{}, err
	}

	roomNames := make(map[int64]string, len(rooms))
	for _, r := range rooms {
		roomNames[r.ID] = r.Name
	}

	s := foldStats(raw, starts, loc, devs, roomNames)
	s.Days, s.Bucket, s.To = days, bucket, now

	return s, nil
}

// location is the configured time zone, else the server's.
func (a *API) location(ctx context.Context) *time.Location {
	if l, err := a.localeSettings(ctx); err == nil && l.Timezone != "" {
		if z, err := time.LoadLocation(l.Timezone); err == nil {
			return z
		}
	}

	return time.Local
}

// statsBuckets returns the starts of the hours (one day) or days (more) the stats count, oldest first, in loc, and which of the two they are.
func statsBuckets(now time.Time, loc *time.Location, days int) ([]time.Time, string) {
	now = now.In(loc)

	if days <= 1 {
		// Taken back from now rather than built with time.Date, which can't tell which of an hour a clock change repeats is meant.
		hour := now.Add(-time.Duration(now.Minute())*time.Minute - time.Duration(now.Second())*time.Second - time.Duration(now.Nanosecond()))
		out := make([]time.Time, statsHours)

		// Stepping by an hour of elapsed time keeps the hours a clock change repeats or skips.
		for i := range out {
			out[i] = hour.Add(time.Duration(i-statsHours+1) * time.Hour)
		}

		return out, bucketHour
	}

	out := make([]time.Time, days)
	for i := range out {
		out[i] = time.Date(now.Year(), now.Month(), now.Day()-days+1+i, 0, 0, 0, 0, loc)
	}

	return out, bucketDay
}

// foldStats adds the store's quarter hours up into the buckets that start at starts and into hours of the day in loc, and names the Echo devices and rooms.
func foldStats(raw store.RequestStats, starts []time.Time, loc *time.Location, devs map[string]store.EchoDevice, rooms map[int64]string) RequestStats {
	s := RequestStats{
		Timezone: zoneName(loc, starts[len(starts)-1]), From: starts[0],
		OverTime: make([]StatsBucket, len(starts)), HourOfDay: make([]StatsHour, statsHours),
		Outcomes: make([]StatsOutcome, 0, len(raw.Outcomes)), Intents: namedCounts(raw.Intents), Titles: namedCounts(raw.Titles),
		Devices: []StatsDevice{}, Rooms: []StatsRoom{},
	}

	for i, start := range starts {
		s.OverTime[i].Start, s.OverTime[i].Local = start, start.In(loc).Format(statsLocalLayout)
	}

	for h := range s.HourOfDay {
		s.HourOfDay[h].Hour = h
	}

	for _, q := range raw.Quarters {
		i := sort.Search(len(starts), func(i int) bool { return starts[i].After(q.Start) }) - 1
		if i < 0 {
			continue
		}

		s.OverTime[i].Total += q.Total
		s.OverTime[i].Failed += q.Failed
		h := &s.HourOfDay[q.Start.In(loc).Hour()]
		h.Total += q.Total
		h.Failed += q.Failed
		s.Total += q.Total
		s.Failed += q.Failed
	}

	for _, o := range raw.Outcomes {
		s.Outcomes = append(s.Outcomes, StatsOutcome{Outcome: o.Key, Total: o.Total})
	}

	s.Devices, s.Rooms = deviceUsage(raw.Devices, devs, rooms)

	return s
}

// zoneName names loc for people. Go calls a server zone it was given no name for "Local", which no browser knows, so that one is named by its offset from UTC at at.
func zoneName(loc *time.Location, at time.Time) string {
	if name := loc.String(); name != "Local" {
		return name
	}

	return at.In(loc).Format(statsOffsetLayout)
}

func namedCounts(in []store.StatCount) []StatsCount {
	out := make([]StatsCount, len(in))
	for i, c := range in {
		out[i] = StatsCount{Name: c.Key, Total: c.Total, Failed: c.Failed}
	}

	return out
}

// deviceUsage names the Echo devices counted and adds them up by room. Devices Encore no longer knows count as one, as do Echos in no room.
func deviceUsage(counts []store.StatCount, devs map[string]store.EchoDevice, roomNames map[int64]string) ([]StatsDevice, []StatsRoom) {
	var (
		devices []StatsDevice
		forgot  StatsDevice
		byRoom  = map[int64]*StatsRoom{}
	)

	for _, c := range counts {
		d, ok := devs[c.Key]
		if !ok {
			forgot.Total += c.Total
			forgot.Failed += c.Failed

			continue
		}

		dev := StatsDevice{DeviceID: &d.ID, Name: d.DisplayName, Room: roomNames[d.RoomID], Total: c.Total, Failed: c.Failed}
		if d.RoomID != 0 {
			dev.RoomID = &d.RoomID
		}

		devices = append(devices, dev)

		r, ok := byRoom[d.RoomID]
		if !ok {
			r = &StatsRoom{RoomID: dev.RoomID, Name: dev.Room}
			byRoom[d.RoomID] = r
		}

		r.Total += c.Total
		r.Failed += c.Failed
	}

	if forgot.Total > 0 {
		devices = append(devices, forgot)

		r, ok := byRoom[0]
		if !ok {
			r = &StatsRoom{}
			byRoom[0] = r
		}

		r.Total += forgot.Total
		r.Failed += forgot.Failed
	}

	rooms := make([]StatsRoom, 0, len(byRoom))
	for _, r := range byRoom {
		rooms = append(rooms, *r)
	}

	// Most used first; ties by name, with no room last.
	slices.SortFunc(rooms, func(x, y StatsRoom) int {
		return cmp.Or(cmp.Compare(y.Total, x.Total), cmp.Compare(noRoom(x), noRoom(y)), cmp.Compare(x.Name, y.Name))
	})
	// The devices Encore forgot join the others in order of use.
	slices.SortStableFunc(devices, func(x, y StatsDevice) int { return cmp.Compare(y.Total, x.Total) })

	return append([]StatsDevice{}, devices...), append([]StatsRoom{}, rooms...)
}

func noRoom(r StatsRoom) int {
	if r.RoomID == nil {
		return 1
	}

	return 0
}
