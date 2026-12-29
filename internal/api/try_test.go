package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/nightah/encore/internal/smapi"
	"github.com/nightah/encore/internal/smapi/smapitest"
)

// deployedSkill connects Encore to the fake Amazon and deploys its skill in en-AU, so profileNlu has a skill to read phrases with.
func deployedSkill(t *testing.T, h *harness) *client {
	t.Helper()

	c := h.admin()
	connectAmazon(t, h, c)
	c.json(http.MethodPut, "/api/v1/skill/settings", deployableSettings(), http.StatusOK, nil)

	var acc Accepted

	c.json(http.MethodPost, "/api/v1/skill/deploy", map[string]any{}, http.StatusAccepted, &acc)
	require.Equal(t, "succeeded", waitForDeploy(t, c, acc.ID).State)

	return c
}

// nextTry moves the API's clock past the spacing between tried phrases.
func (h *harness) nextTry() { h.skew.Add(int64(tryInterval)) }

func TestTryPhrase(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.loungeID()
	c := deployedSkill(t, h)

	h.smapi.Profile("en-AU", "play hot fuzz", smapitest.NLUAnswer{
		Intent: "WatchMovie", Slots: map[string]string{"Movie": "hot fuzz", "Room": ""}, Resolved: map[string]string{"Movie": "movie-6"}, Considered: []string{"PlayMedia"},
	})

	calls := len(h.kodi.CallsTo("Player.Open"))

	var got PhraseTrial

	c.json(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "  play hot fuzz ", "locale": "en-AU"}, http.StatusOK, &got)
	assert.Equal(t, "en-AU", got.Locale)
	assert.Equal(t, HeardPhrase{
		Intent:     "WatchMovie",
		Slots:      []HeardSlot{{Name: "Movie", Value: "hot fuzz", Resolved: []string{"hot fuzz", "movie-6"}}},
		Considered: []string{"PlayMedia"},
	}, got.Heard)
	require.NotNil(t, got.DryRun.V, "an intent is dry-run")
	assert.Equal(t, "Playing Hot Fuzz.", got.DryRun.V.Speech)
	require.NotNil(t, got.DryRun.V.Match.V)
	assert.Equal(t, "play", got.DryRun.V.Match.V.Decision)
	require.Len(t, got.DryRun.V.WouldCall, 1)
	assert.Equal(t, "Player.Open", got.DryRun.V.WouldCall[0].Method)
	assert.Len(t, h.kodi.CallsTo("Player.Open"), calls, "a tried phrase never controls Kodi")
	assert.Equal(t, 1, h.smapi.Profiled("en-AU", "play hot fuzz"), "the phrase is trimmed")

	var page RequestPage

	c.json(http.MethodGet, "/api/v1/requests", nil, http.StatusOK, &page)
	assert.Empty(t, page.Items, "a tried phrase isn't logged as a request")

	h.nextTry()
	c.json(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play hot fuzz"}, http.StatusOK, &got)
	assert.Equal(t, "en-AU", got.Locale, "no locale is the default locale")
}

func TestTryPhraseNamesTheTarget(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	id := h.loungeID()
	c := deployedSkill(t, h)

	c.json(http.MethodPost, "/api/v1/rooms", map[string]any{"name": "Lounge", "kodi_instance_id": id}, http.StatusCreated, nil)

	testCases := []struct {
		name       string
		have       string
		normalized string
		via        Nullable[Via]
	}{
		{name: "ShouldTakeTheRoomOffTheQuery", have: "hot fuzz in the lounge", normalized: "hot fuzz", via: Some(Via{Spoken: "Lounge", Kind: "room", Room: "Lounge"})},
		{name: "ShouldUseTheDefaultInstanceWithoutARoom", have: "hot fuzz", normalized: "hot fuzz"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h.nextTry()
			h.smapi.Profile("en-AU", "play "+tc.have, smapitest.NLUAnswer{Intent: "PlayMedia", Slots: map[string]string{"Query": tc.have}})

			var got PhraseTrial

			c.json(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play " + tc.have, "locale": "en-AU"}, http.StatusOK, &got)
			require.NotNil(t, got.DryRun.V)
			require.NotNil(t, got.DryRun.V.Match.V)
			assert.Equal(t, tc.normalized, got.DryRun.V.Match.V.Normalized)
			assert.Equal(t, "Lounge", got.DryRun.V.Target)
			assert.Equal(t, tc.via, got.DryRun.V.Via)
		})
	}
}

func TestTryPhraseWithoutAnIntent(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, frozen: true})
	c := deployedSkill(t, h)

	var got PhraseTrial

	c.json(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "flibbertigibbet"}, http.StatusOK, &got)
	assert.Equal(t, HeardPhrase{Slots: []HeardSlot{}, Considered: []string{}}, got.Heard)
	assert.Nil(t, got.DryRun.V, "nothing to dry-run")

	raw := c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "flibbertigibbet"})
	assert.Equal(t, http.StatusTooManyRequests, raw.status, "phrases are spaced out")
	assert.Equal(t, "1", raw.header.Get("Retry-After"))

	h.nextTry()
	h.smapi.Profile("en-AU", "stop", smapitest.NLUAnswer{Intent: "AMAZON.StopIntent", SessionEnded: true})
	c.json(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "stop"}, http.StatusOK, &got)
	assert.True(t, got.Heard.SessionEnded)
	assert.Equal(t, "AMAZON.StopIntent", got.Heard.Intent)
	assert.Nil(t, got.DryRun.V, "a phrase that leaves the skill never reaches it")
}

func TestTryPhraseRefused(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true})
	c := h.admin()

	try := func(body map[string]string) problem {
		t.Helper()

		h.nextTry()

		return c.do(http.MethodPost, "/api/v1/skill/try", body).problem(t)
	}

	p := try(map[string]string{"text": "play bluey"})
	assert.Equal(t, http.StatusConflict, p.Status)
	assert.Contains(t, p.Detail, "connect Encore to Amazon", "without a security profile")

	o := h.smapi.Options()
	c.json(http.MethodPut, "/api/v1/skill/amazon/credentials", map[string]string{"client_id": o.ClientID, "client_secret": o.ClientSecret}, http.StatusNoContent, nil)

	p = try(map[string]string{"text": "play bluey"})
	assert.Equal(t, http.StatusConflict, p.Status)
	assert.Contains(t, p.Detail, "connect Encore to Amazon", "without a token")

	c.json(http.MethodPost, "/api/v1/skill/amazon/paste", map[string]string{"refresh_token": smapitest.DefaultRefreshToken}, http.StatusNoContent, nil)

	p = try(map[string]string{"text": "play bluey"})
	assert.Equal(t, http.StatusConflict, p.Status)
	assert.Contains(t, p.Detail, "deploy the skill first")

	require.NoError(t, h.app.DB().Settings().Set(t.Context(), reauthKey, true))

	p = try(map[string]string{"text": "play bluey"})
	assert.Equal(t, http.StatusConflict, p.Status)
	assert.Contains(t, p.Detail, "connect Encore to Amazon", "with a token Amazon rejected")

	p = try(map[string]string{"text": "   "})
	assert.Equal(t, http.StatusUnprocessableEntity, p.Status)
	assert.Equal(t, "body.text", p.Errors[0].Location)

	p = try(map[string]string{"text": "play bluey", "locale": "xx-XX"})
	assert.Equal(t, http.StatusUnprocessableEntity, p.Status)
	assert.Equal(t, "body.locale", p.Errors[0].Location)
}

func TestTryPhraseAmazonFailures(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true})
	c := deployedSkill(t, h)

	settings := deployableSettings()
	settings["locales_enabled"] = []string{"en-AU", "en-GB"}
	c.json(http.MethodPut, "/api/v1/skill/settings", settings, http.StatusOK, nil)

	h.smapi.Profile("en-GB", "play bluey", smapitest.NLUAnswer{Status: http.StatusNotFound})

	p := c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey", "locale": "en-GB"}).problem(t)
	assert.Equal(t, http.StatusConflict, p.Status, "a locale enabled since the last deploy")
	assert.Contains(t, p.Detail, "no built model for en-GB")

	h.nextTry()
	h.smapi.Profile("en-AU", "play bluey", smapitest.NLUAnswer{Status: http.StatusBadRequest})

	p = c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
	assert.Equal(t, http.StatusBadGateway, p.Status)
	assert.Contains(t, p.Detail, "Amazon couldn't read the phrase")

	h.nextTry()
	h.smapi.Profile("en-AU", "pause", smapitest.NLUAnswer{Status: http.StatusTooManyRequests})

	resp := c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "pause"})
	p = resp.problem(t)
	assert.Equal(t, http.StatusTooManyRequests, p.Status, "Amazon throttling reads as Encore's own limit")
	assert.Contains(t, p.Detail, "Amazon is busy")
	assert.Equal(t, "1", resp.header.Get("Retry-After"))

	h.nextTry()
	h.smapi.RevokeRefreshToken()
	h.smapi.ExpireAccessTokens()

	p = c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
	assert.Equal(t, http.StatusUnprocessableEntity, p.Status)
	assert.Contains(t, p.Detail, "start again")

	var info SkillInfo

	c.json(http.MethodGet, "/api/v1/skill", nil, http.StatusOK, &info)
	assert.True(t, info.Amazon.NeedsReauthorise)

	h.nextTry()

	p = c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
	assert.Equal(t, http.StatusConflict, p.Status, "Amazon isn't asked again")
}

func TestTryAllowedSpacesPhrases(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, frozen: true})
	s := h.api.skill

	_, ok := s.tryAllowed()
	require.True(t, ok)

	h.skew.Add(int64(tryInterval / 4))

	wait, ok := s.tryAllowed()
	assert.False(t, ok)
	assert.Equal(t, tryInterval*3/4, wait)

	h.nextTry()

	_, ok = s.tryAllowed()
	assert.True(t, ok)
}

func TestSkillSlotNormalisesResolutions(t *testing.T) {
	slot := smapi.NLUSlot{Value: "bluey", Resolutions: &smapi.NLUResolutions{PerAuthority: []smapi.NLUAuthority{{
		Authority: "amzn1.er-authority.echo-sdk.fake.Show",
		Values:    []smapi.NLUValue{{Name: "Bluey", ID: "tvshow-3"}},
	}}}}

	got := skillSlot("Show", slot)
	assert.Equal(t, "Show", got.Name)
	assert.Equal(t, "bluey", got.Value)
	require.NotNil(t, got.Resolutions)
	require.Len(t, got.Resolutions.PerAuthority, 1)
	require.Len(t, got.Resolutions.PerAuthority[0].Values, 1)
	assert.Equal(t, "Bluey", got.Resolutions.PerAuthority[0].Values[0].Value.Name, "Amazon's flat spec shape is read as a skill request's")
	assert.Equal(t, "tvshow-3", got.Resolutions.PerAuthority[0].Values[0].Value.ID)

	assert.Nil(t, slot.Resolutions.PerAuthority[0].Values[0].Value, "the profiled slot is left as Amazon wrote it")
	assert.Nil(t, skillSlot("Show", smapi.NLUSlot{Value: "bluey"}).Resolutions)
}

func TestTryPhraseAmazonUnreachable(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, mutate: func(o *Options) { o.SMAPI.BaseURL = "http://127.0.0.1:1" }})
	connectSkill(t, h)

	p := h.admin().do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
	assert.Equal(t, http.StatusBadGateway, p.Status)
	assert.Contains(t, p.Detail, "couldn't reach Amazon")
}

func TestTryPhraseAmazonResponseUnusable(t *testing.T) {
	testCases := []struct {
		name    string
		expired bool
		length  string
		have    string
	}{
		{name: "ShouldReportMalformedProfile", have: "<html>"},
		{name: "ShouldReportNullProfile", have: "null"},
		{name: "ShouldReportTruncatedProfile", length: "100", have: "{"},
		{name: "ShouldReportMalformedToken", expired: true, have: "<html>"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				if tc.length != "" {
					w.Header().Set("Content-Length", tc.length)
				}

				_, _ = io.WriteString(w, tc.have)
			}))
			t.Cleanup(srv.Close)

			h := newHarness(t, harnessOpts{noKodi: true, mutate: func(o *Options) {
				o.SMAPI.BaseURL = srv.URL
				o.LWAEndpoint = &oauth2.Endpoint{TokenURL: srv.URL}
			}})
			connectSkill(t, h)

			if tc.expired {
				require.NoError(t, secretTokenStore{sec: h.app.Secrets()}.Save(t.Context(), &oauth2.Token{AccessToken: "Atza|access", RefreshToken: "Atzr|refresh", Expiry: time.Now().Add(-time.Hour)}))
			}

			p := h.admin().do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
			assert.Equal(t, http.StatusBadGateway, p.Status)
			assert.Contains(t, p.Detail, "Amazon's response couldn't be used")
		})
	}
}

func TestTryPhraseWithoutTheHandler(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true, mutate: func(o *Options) { o.Speech = nil }})
	c := deployedSkill(t, h)

	h.smapi.Profile("en-AU", "pause", smapitest.NLUAnswer{Intent: "AMAZON.PauseIntent"})

	p := c.do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "pause"}).problem(t)
	assert.Equal(t, http.StatusServiceUnavailable, p.Status)
	assert.Zero(t, h.smapi.Profiled("en-AU", "pause"), "Amazon isn't asked when the dry run can't follow")
}

func TestTryPhraseReportsUnreadableSettings(t *testing.T) {
	testCases := []struct {
		name string
		key  string
	}{
		{name: "ShouldReportLocaleSettings", key: localeSetting},
		{name: "ShouldReportSecurityProfile", key: lwaSettingsKey},
		{name: "ShouldReportDeployState", key: deployStateKey},
		{name: "ShouldReportToken", key: lwaTokenRef},
		{name: "ShouldReportReauthorisation", key: reauthKey},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOpts{noKodi: true})
			connectSkill(t, h)

			if tc.key == lwaTokenRef {
				require.NoError(t, h.app.Secrets().Put(t.Context(), lwaTokenRef, []byte("{not json")))
			} else {
				require.NoError(t, h.app.DB().Settings().Set(t.Context(), tc.key, []int{1}))
			}

			p := h.admin().do(http.MethodPost, "/api/v1/skill/try", map[string]string{"text": "play bluey"}).problem(t)
			assert.Equal(t, http.StatusInternalServerError, p.Status, "%+v", p)
		})
	}
}

func TestTryProblemOtherErrors(t *testing.T) {
	h := newHarness(t, harnessOpts{noKodi: true})

	cancelled := &url.Error{Op: "Post", URL: "https://api.amazonalexa.com", Err: context.Canceled}

	var se huma.StatusError

	require.ErrorAs(t, h.api.skill.tryProblem(t.Context(), "en-AU", cancelled), &se)
	assert.Equal(t, 499, se.GetStatus(), "a cancelled request isn't Amazon being unreachable")

	require.ErrorAs(t, h.api.skill.tryProblem(t.Context(), "en-AU", errors.New("unreadable profile")), &se)
	assert.Equal(t, http.StatusInternalServerError, se.GetStatus())
}
