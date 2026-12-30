package app

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nightah/encore/internal/backend/kodi/fakekodi"
	"github.com/nightah/encore/internal/config"
	"github.com/nightah/encore/internal/core/media"
	"github.com/nightah/encore/internal/skillmodel"
	"github.com/nightah/encore/internal/store"
)

func slotValue(t *testing.T, values []skillmodel.SlotValue, title string) skillmodel.SlotValue {
	t.Helper()

	var found []skillmodel.SlotValue

	for _, v := range values {
		if v.Value == title {
			found = append(found, v)
		}
	}

	require.Len(t, found, 1, "%q should be in the slot values exactly once", title)

	return found[0]
}

func TestSlotValuesCoverTitlesPlaylistsAndRooms(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		h := newHarness(t, true)
		h.waitIndexed(t)
		ctx := t.Context()
		db := h.app.DB()
		id := h.instance(t).id

		require.NoError(t, db.Aliases().Add(ctx, &store.TitleAlias{KodiInstanceID: id, Media: media.Ref{Kind: media.KindMovie, ID: 6}, Alias: "the cornetto one"}))
		require.NoError(t, db.Aliases().Add(ctx, &store.TitleAlias{KodiInstanceID: id, Media: media.Ref{Kind: media.KindTVShow, ID: 1}, Alias: "lumon"}))

		lounge := store.Room{Name: "Lounge", KodiInstanceID: id}
		require.NoError(t, db.Rooms().Create(ctx, &lounge))
		_, err := db.Rooms().AddAlias(ctx, lounge.ID, "living room", store.SpokenRoom)
		require.NoError(t, err)

		out, err := h.app.SlotValues(ctx)
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{"AMAZON.Movie", "AMAZON.TVSeries", "AMAZON.Musician", "AMAZON.MusicAlbum", "KODI_MUSIC_VIDEO", "KODI_PLAYLIST", "KODI_ROOM"}, slices.Collect(maps.Keys(out)))

		movies := out["AMAZON.Movie"]
		assert.Len(t, movies, 6, "the two films called Dune are one spoken value")
		assert.Equal(t, skillmodel.SlotValue{ID: "movie/6", Value: "Hot Fuzz", Synonyms: []string{"the cornetto one"}}, slotValue(t, movies, "Hot Fuzz"))
		assert.Equal(t, []string{"lumon"}, slotValue(t, out["AMAZON.TVSeries"], "Severance").Synonyms, "an alias of another kind stays with its kind")
		assert.Empty(t, slotValue(t, movies, "Dune").Synonyms, "the show's alias doesn't reach the movie with its ID")

		assert.Equal(t, "musicvideo/1", slotValue(t, out["KODI_MUSIC_VIDEO"], "Bohemian Rhapsody").ID)
		slotValue(t, out["AMAZON.Musician"], "Queen")
		slotValue(t, out["AMAZON.MusicAlbum"], "Abbey Road")
		slotValue(t, out["KODI_PLAYLIST"], "Road Trip")

		assert.Equal(t, []skillmodel.SlotValue{{ID: "room/" + strconv.FormatInt(lounge.ID, 10), Value: "Lounge", Synonyms: []string{"living room"}}}, out["KODI_ROOM"])
	})
}

func TestSlotValuesCountASharedLibraryOnce(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		lib := fakekodi.DefaultLibrary()
		lounge, bedroom := newKodi(t, fakekodi.Options{Library: lib}), newKodi(t, fakekodi.Options{Library: lib})
		a, _ := runApp(t, t.TempDir(), fastTuning(), kodiConfig("Lounge", lounge, "upstairs"), kodiConfig("Bedroom", bedroom, "upstairs"))
		catalog := a.instanceNamed(t, "Lounge").Catalog

		settled(t, func() bool { return catalog.Stats().Counts[media.KindMovie] == 7 })

		// Aliases are saved against whichever member was the source at the time.
		require.NoError(t, a.DB().Aliases().Add(t.Context(), &store.TitleAlias{KodiInstanceID: a.instanceNamed(t, "Bedroom").id, Media: media.Ref{Kind: media.KindMovie, ID: 4}, Alias: "rocky two"}))

		out, err := a.SlotValues(t.Context())
		require.NoError(t, err)

		assert.Len(t, out["AMAZON.Movie"], 6)
		assert.Equal(t, []string{"rocky two"}, slotValue(t, out["AMAZON.Movie"], "Rocky II").Synonyms)
		assert.NotContains(t, out, "KODI_ROOM", "no rooms, no room values")
	})
}

func TestSlotValuesOfSeparateLibrariesAreMerged(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		other := &fakekodi.Library{Movies: []fakekodi.Movie{
			{MovieID: 6, Title: "Arrival", Label: "Arrival", DateAdded: "2026-01-01 10:00:00"},
			{MovieID: 70, Title: "hot fuzz", Label: "hot fuzz", DateAdded: "2026-01-01 10:00:00"},
		}}
		lounge, bedroom := newKodi(t, fakekodi.Options{}), newKodi(t, fakekodi.Options{Library: other})
		a, _ := runApp(t, t.TempDir(), fastTuning(), kodiConfig("Lounge", lounge, "none"), kodiConfig("Bedroom", bedroom, "none"))

		settled(t, func() bool {
			return a.instanceNamed(t, "Lounge").Catalog.Stats().Counts[media.KindMovie] == 7 && a.instanceNamed(t, "Bedroom").Catalog.Stats().Counts[media.KindMovie] == 2
		})

		out, err := a.SlotValues(t.Context())
		require.NoError(t, err)

		movies := out["AMAZON.Movie"]
		assert.Len(t, movies, 7, "Hot Fuzz is in both libraries but spoken once")
		assert.Equal(t, "movie/6", slotValue(t, movies, "Hot Fuzz").ID, "the lowest instance's library is read first")
		assert.Empty(t, slotValue(t, movies, "Arrival").ID, "another library's movie 6 isn't Hot Fuzz, so it gets no ID")
	})
}

func TestSlotValuesWithoutLibraries(t *testing.T) {
	a := newBareApp(t)

	out, err := a.SlotValues(t.Context())
	require.NoError(t, err)
	assert.Empty(t, out)

	require.NoError(t, a.DB().Close())

	_, err = a.SlotValues(t.Context())
	require.Error(t, err, "rooms that can't be read fail the build rather than leave the room slot out")
}

func TestSlotBuilder(t *testing.T) {
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

	b := newSlotBuilder()
	b.add(&media.Item{Kind: media.KindMovie, ID: 1, Title: "Dune", DateAdded: old}, []string{"the spice one"})
	// The same title from a second library merges, keeping the more recent date and both aliases.
	b.add(&media.Item{Kind: media.KindMovie, ID: 9, Title: "dune", DateAdded: old, LastPlayed: recent}, []string{"Dune", "arrakis"})
	// A second library reusing ID 1 for another title gets no ID rather than a wrong one.
	b.add(&media.Item{Kind: media.KindMovie, ID: 1, Title: "Hot Fuzz", DateAdded: old}, nil)
	b.add(&media.Item{Kind: media.KindMovie, ID: 2, Title: "  "}, nil)

	assert.Equal(t, []skillmodel.SlotValue{
		{ID: "movie/1", Value: "Dune", Synonyms: []string{"the spice one", "arrakis"}},
		{Value: "Hot Fuzz"},
	}, b.values(0))

	assert.Equal(t, []skillmodel.SlotValue{{ID: "movie/1", Value: "Dune", Synonyms: []string{"the spice one", "arrakis"}}}, b.values(1), "the cap keeps the most recently played")
}

func TestSlotValuesOverTheCapKeepTheMostRecentlyAddedOrPlayed(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 10, d, 20, 0, 0, 0, time.UTC) }

	b := newSlotBuilder()
	b.add(&media.Item{Kind: media.KindMovie, ID: 1, Title: "Arrival", DateAdded: day(1)}, nil)
	b.add(&media.Item{Kind: media.KindMovie, ID: 2, Title: "Blade Runner", DateAdded: day(5)}, nil)
	b.add(&media.Item{Kind: media.KindMovie, ID: 3, Title: "Zodiac", DateAdded: day(2), LastPlayed: day(20)}, nil)
	b.add(&media.Item{Kind: media.KindMovie, ID: 4, Title: "Contact", DateAdded: day(10)}, nil)

	titles := func(vs []skillmodel.SlotValue) []string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = v.Value
		}

		return out
	}

	testCases := []struct {
		name     string
		have     int
		expected []string
	}{
		{name: "ShouldCountATitlePlayedRecentlyAsRecentThoughAddedLongAgo", have: 1, expected: []string{"Zodiac"}},
		{name: "ShouldKeepByRecencyAndListByTitle", have: 2, expected: []string{"Contact", "Zodiac"}},
		{name: "ShouldKeepTheThreeMostRecent", have: 3, expected: []string{"Blade Runner", "Contact", "Zodiac"}},
		{name: "ShouldKeepThemAllWithACapOfExactlyTheNumberOfTitles", have: 4, expected: []string{"Arrival", "Blade Runner", "Contact", "Zodiac"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, titles(b.values(tc.have)))
		})
	}

	assert.Equal(t, titles(b.values(0)), titles(b.values(10)))
}

func TestSlotValuesSortTitlesIgnoringCase(t *testing.T) {
	b := newSlotBuilder()
	for i, title := range []string{"bluey", "Avatar", "Cars", "alien"} {
		b.add(&media.Item{Kind: media.KindMovie, ID: i + 1, Title: title}, nil)
	}

	var got []string
	for _, v := range b.values(0) {
		got = append(got, v.Value)
	}

	assert.Equal(t, []string{"alien", "Avatar", "bluey", "Cars"}, got)
}

func TestSlotValuesIgnorePlayback(t *testing.T) {
	build := func(dunePlayed time.Time) []skillmodel.SlotValue {
		b := newSlotBuilder()
		b.add(&media.Item{Kind: media.KindMovie, ID: 1, Title: "Dune", DateAdded: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), LastPlayed: dunePlayed}, nil)
		b.add(&media.Item{Kind: media.KindMovie, ID: 2, Title: "Arrival", DateAdded: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)}, nil)

		return b.values(0)
	}

	unplayed := build(time.Time{})
	assert.Equal(t, []string{"Arrival", "Dune"}, []string{unplayed[0].Value, unplayed[1].Value}, "sorted by title")
	assert.Equal(t, unplayed, build(time.Date(2026, 10, 27, 10, 53, 0, 0, time.UTC)), "playing a title doesn't change the model")
}

func TestSlotValuesNameTheChannelsWhenTheSkillPlaysLiveTV(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		pvr := newKodi(t, fakekodi.Options{PVR: fakekodi.AustralianTV(time.Now())})
		same := newKodi(t, fakekodi.Options{PVR: &fakekodi.PVR{Channels: []fakekodi.Channel{{ChannelID: 1, Channel: "seven", ChannelNumber: 71}, {ChannelID: 2, Channel: "Gecko TV", ChannelNumber: 17}}}})
		none := newKodi(t, fakekodi.Options{})
		broken := newKodi(t, fakekodi.Options{PVR: &fakekodi.PVR{Channels: []fakekodi.Channel{{ChannelID: 1, Channel: "Garage TV", ChannelNumber: 5}}}})
		broken.Handle("PVR.GetProperties", func(json.RawMessage) (any, *fakekodi.Error) {
			return nil, &fakekodi.Error{Code: fakekodi.CodeInvalidParams, Message: "Invalid params."}
		})
		a, _ := runApp(t, t.TempDir(), fastTuning(), kodiConfig("Lounge", pvr, "none"), kodiConfig("Bedroom", same, "none"), kodiConfig("Study", none, "none"), kodiConfig("Garage", broken, "none"))

		out, err := a.SlotValues(t.Context())
		require.NoError(t, err)
		assert.NotContains(t, out, "KODI_CHANNEL", "the skill doesn't play live TV until it's turned on")

		a.SetSettings(func(context.Context) (*config.Config, error) {
			eff := *a.cfg
			eff.Alexa.Content = []string{config.ContentMovies, config.ContentLiveTV}

			return &eff, nil
		})

		out, err = a.SlotValues(t.Context())
		require.NoError(t, err)

		var names []string
		for _, v := range out["KODI_CHANNEL"] {
			names = append(names, v.Value)
		}

		assert.Contains(t, names, "9Go!")
		assert.Contains(t, names, "Gecko TV", "every instance with live TV adds its channels")
		assert.NotContains(t, names, "Test Card", "hidden channels are left out")
		assert.NotContains(t, names, "Garage TV", "an instance whose live TV can't be checked adds none, and the rest still do")
		assert.Equal(t, 1, countFold(names, "seven"), "a name two instances have is one value")
		assert.Equal(t, 1, countFold(names, "bbc news"), "and so is a name one instance has twice")
		assert.True(t, slices.IsSortedFunc(names, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) }))

		i := slices.IndexFunc(out["KODI_CHANNEL"], func(v skillmodel.SlotValue) bool { return v.Value == "9Go!" })
		assert.Equal(t, []string{"9 Go!"}, out["KODI_CHANNEL"][i].Synonyms, "a name is also given as it's spoken, so Alexa knows nine go")
	})
}

// playLiveTV turns on live TV for a's skill.
func playLiveTV(a *App) {
	a.SetSettings(func(context.Context) (*config.Config, error) {
		eff := *a.cfg
		eff.Alexa.Content = []string{config.ContentMovies, config.ContentLiveTV}

		return &eff, nil
	})
}

func channelNamesIn(t *testing.T, a *App) []string {
	t.Helper()

	out, err := a.SlotValues(t.Context())
	require.NoError(t, err)

	var names []string
	for _, v := range out["KODI_CHANNEL"] {
		names = append(names, v.Value)
	}

	return names
}

func TestSlotValuesDontWaitForAnOfflineKodi(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		hang := func(json.RawMessage) (any, *fakekodi.Error) {
			time.Sleep(time.Minute)

			return nil, &fakekodi.Error{Code: fakekodi.CodeInvalidParams, Message: "Too late."}
		}

		lounge := newKodi(t, fakekodi.Options{PVR: &fakekodi.PVR{Channels: []fakekodi.Channel{{ChannelID: 1, Channel: "Gecko TV", ChannelNumber: 17}}}})
		study, garage := newKodi(t, fakekodi.Options{}), newKodi(t, fakekodi.Options{})
		study.Handle("PVR.GetProperties", hang)
		garage.Handle("PVR.GetProperties", hang)

		a, _ := runApp(t, t.TempDir(), fastTuning(), kodiConfig("Lounge", lounge, "none"), kodiConfig("Study", study, "none"), kodiConfig("Garage", garage, "none"))
		playLiveTV(a)

		start := time.Now()
		assert.Equal(t, []string{"Gecko TV"}, channelNamesIn(t, a))
		assert.LessOrEqual(t, time.Since(start), channelWait, "the first time, the instances are asked together")

		for range 3 {
			start = time.Now()
			assert.Equal(t, []string{"Gecko TV"}, channelNamesIn(t, a))
			assert.Zero(t, time.Since(start), "an instance that didn't answer isn't waited for again")

			time.Sleep(channelRefresh)
		}
	})
}

func TestSlotValuesKeepAnOfflineKodisChannels(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		pvr := &fakekodi.PVR{Channels: []fakekodi.Channel{{ChannelID: 1, Channel: "Gecko TV", ChannelNumber: 17}}}
		lounge := newKodi(t, fakekodi.Options{PVR: pvr})
		a, _ := runApp(t, t.TempDir(), fastTuning(), kodiConfig("Lounge", lounge, "none"))
		playLiveTV(a)
		require.Equal(t, []string{"Gecko TV"}, channelNamesIn(t, a))

		lounge.Close()

		for range 20 {
			time.Sleep(channelRefresh)
			require.Equal(t, []string{"Gecko TV"}, channelNamesIn(t, a), "switching Kodi off doesn't change the skill model")
		}
	})
}

func countFold(names []string, want string) int {
	n := 0

	for _, s := range names {
		if strings.EqualFold(s, want) {
			n++
		}
	}

	return n
}
