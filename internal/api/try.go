package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nightah/encore/internal/adapter/alexa"
	"github.com/nightah/encore/internal/smapi"
	"github.com/nightah/encore/internal/smapi/lwa"
	"github.com/nightah/encore/internal/store"
)

func (a *API) registerTry(api huma.API) {
	s := a.skill

	huma.Register(api, protected(huma.Operation{
		OperationID: "tryPhrase", Method: http.MethodPost, Path: Prefix + "/skill/try", Tags: []string{"skill"},
		Summary:     "Try a phrase against the deployed skill",
		Description: "Asks Amazon's NLU (SMAPI profileNlu, which never calls the skill's endpoint) how the deployed skill's model in `locale` reads `text`, then runs the intent it selected through Encore's voice handler as a dry run: the matched titles and the reply come from the live index, and the commands it would send to Kodi are recorded instead of sent. 409 when Encore isn't connected to Amazon or hasn't deployed its skill, or Amazon has no model for the locale yet; 429, with Retry-After, when phrases come faster than one every " + tryInterval.String() + ", which keeps clear of Amazon's limit for a developer account, or when Amazon throttles the phrase; 502 when Amazon fails or can't be reached. 503 when this build can't dry-run, before Amazon is asked.",
	}),
		func(ctx context.Context, in *struct {
			Body struct {
				Text   string `json:"text" minLength:"1" maxLength:"500" doc:"The phrase, as it would be said after the invocation name"`
				Locale string `json:"locale,omitempty" doc:"A locale the skill was deployed with; empty for the default locale from Settings"`
			}
		},
		) (*body[PhraseTrial], error) {
			out, err := s.tryPhrase(ctx, in.Body.Text, in.Body.Locale)

			return &body[PhraseTrial]{Body: out}, err
		})
}

// tryPhrase profiles text in locale against the deployed skill and dry-runs what Alexa heard.
func (s *skillService) tryPhrase(ctx context.Context, text, locale string) (PhraseTrial, error) {
	a := s.a

	if a.opts.Speech == nil || a.opts.Actions == nil {
		return PhraseTrial{}, huma.Error503ServiceUnavailable("trying a phrase is not available in this build")
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return PhraseTrial{}, fieldError("body.text", "must contain words", text)
	}

	locale, err := s.tryLocale(ctx, locale)
	if err != nil {
		return PhraseTrial{}, a.problemFor(ctx, err)
	}

	client, skillID, err := s.tryClient(ctx)
	if err != nil {
		return PhraseTrial{}, a.problemFor(ctx, err)
	}

	if wait, ok := s.tryAllowed(); !ok {
		secs := int(math.Ceil(wait.Seconds()))

		return PhraseTrial{}, huma.ErrorWithHeaders(huma.Error429TooManyRequests("wait a moment before trying another phrase"), http.Header{"Retry-After": {strconv.Itoa(secs)}})
	}

	profile, err := client.ProfileNLU(ctx, skillID, locale, text)
	if err != nil {
		if errors.Is(err, lwa.ErrReauthorise) {
			_ = a.app.DB().Settings().Set(context.WithoutCancel(ctx), reauthKey, true)
		}

		return PhraseTrial{}, s.tryProblem(ctx, locale, err)
	}

	out := PhraseTrial{Locale: locale, Heard: heardOf(profile)}

	if out.Heard.Intent == "" || profile.SessionEnded {
		return out, nil
	}

	in := alexa.Intent{Name: out.Heard.Intent, Slots: map[string]alexa.Slot{}}
	for name, slot := range profile.Selected.Slots {
		in.Slots[name] = skillSlot(name, slot)
	}

	out.DryRun = Some(a.dryRun(ctx, in, locale, "", "try"))

	return out, nil
}

// tryLocale is locale when Encore ships it, or the default locale when it's empty. A locale the deployed skill lacks is Amazon's to refuse, which tryProblem explains.
func (s *skillService) tryLocale(ctx context.Context, locale string) (string, error) {
	if locale == "" {
		l, err := s.a.localeSettings(ctx)

		return l.DefaultLocale, err
	}

	if !slices.Contains(s.a.opts.Sources.LocaleNames(), locale) {
		return "", fieldError("body.locale", "is not a locale Encore ships", locale)
	}

	return locale, nil
}

// tryClient is a SMAPI client authorised by the stored Login with Amazon token, and the deployed skill's ID.
func (s *skillService) tryClient(ctx context.Context) (*smapi.Client, string, error) {
	lc, err := s.lwaClient(ctx, "")
	if errors.Is(err, errNoLWACredentials) {
		return nil, "", errNotConnected
	}

	if err != nil {
		return nil, "", err
	}

	tok, err := s.tokens().Load(ctx)
	if err != nil {
		return nil, "", err
	}

	reauth, err := store.Setting(ctx, s.a.app.DB().Settings(), reauthKey, false)
	if err != nil {
		return nil, "", err
	}

	if tok == nil || reauth {
		return nil, "", errNotConnected
	}

	state, err := s.deployState(ctx)
	if err != nil {
		return nil, "", err
	}

	skillID := cmp.Or(state.SkillID, s.storedSkillID())
	if skillID == "" {
		return nil, "", errNotDeployed
	}

	// New fails only without a token source, and lc always gives one.
	client, _ := smapi.New(lc.TokenSource(s.tokens()), s.a.opts.SMAPI)

	return client, skillID, nil
}

// tryAllowed reports whether a phrase may be profiled now and, when not, how long until one may.
func (s *skillService) tryAllowed() (wait time.Duration, ok bool) {
	now := s.a.now()

	s.tryMu.Lock()
	defer s.tryMu.Unlock()

	if now.Before(s.tryNext) {
		return s.tryNext.Sub(now), false
	}

	s.tryNext = now.Add(tryInterval)

	return 0, true
}

func (s *skillService) tryProblem(ctx context.Context, locale string, err error) error {
	var se *smapi.Error

	switch {
	case errors.Is(err, lwa.ErrReauthorise), errors.Is(err, lwa.ErrInvalidClient):
		return s.a.lwaProblem(ctx, err)
	case errors.As(err, &se) && se.StatusCode == http.StatusNotFound:
		return huma.Error409Conflict("Amazon has no built model for " + locale + " in the deployed skill; deploy the skill with this locale first")
	case errors.As(err, &se) && se.StatusCode == http.StatusTooManyRequests:
		return huma.ErrorWithHeaders(huma.Error429TooManyRequests("Amazon is busy; wait a moment before trying another phrase"), http.Header{"Retry-After": {strconv.Itoa(int(tryInterval.Seconds()))}})
	case errors.As(err, &se):
		return huma.Error502BadGateway("Amazon couldn't read the phrase: " + cmp.Or(se.Message, http.StatusText(se.StatusCode)))
	case errors.Is(err, context.Canceled):
		return s.a.problemFor(ctx, err)
	case errors.As(err, new(*url.Error)), errors.Is(err, context.DeadlineExceeded):
		return huma.Error502BadGateway("couldn't reach Amazon: " + err.Error())
	case errors.Is(err, smapi.ErrResponse), errors.As(err, new(*lwa.RequestError)):
		return huma.Error502BadGateway("Amazon's response couldn't be used: " + err.Error())
	}

	return s.a.problemFor(ctx, err)
}

// heardOf is what profileNlu heard: the selected intent and the slots it filled, by name.
func heardOf(p *smapi.NLUProfile) HeardPhrase {
	out := HeardPhrase{Intent: p.Intent(), Slots: []HeardSlot{}, Considered: []string{}, SessionEnded: p.SessionEnded}

	if p.Selected != nil {
		for _, name := range slices.Sorted(maps.Keys(p.Selected.Slots)) {
			slot := p.Selected.Slots[name]
			if slot.Value == "" {
				continue
			}

			out.Slots = append(out.Slots, HeardSlot{Name: name, Value: slot.Value, Resolved: slot.Resolved()})
		}
	}

	for _, c := range p.Considered {
		out.Considered = append(out.Considered, c.Name)
	}

	return out
}

// skillSlot is a profiled slot as a skill request carries it, its resolutions under value whichever way Amazon wrote them.
func skillSlot(name string, s smapi.NLUSlot) alexa.Slot {
	if s.Resolutions != nil {
		// Copy what's rewritten below, so the profile the slot came from keeps Amazon's shape.
		r := *s.Resolutions
		r.PerAuthority = slices.Clone(r.PerAuthority)

		for i := range r.PerAuthority {
			r.PerAuthority[i].Values = slices.Clone(r.PerAuthority[i].Values)
		}

		s.Resolutions = &r

		for i := range s.Resolutions.PerAuthority {
			for j, v := range s.Resolutions.PerAuthority[i].Values {
				if v.Value == nil {
					s.Resolutions.PerAuthority[i].Values[j].Value = &struct {
						Name string `json:"name"`
						ID   string `json:"id"`
					}{Name: v.Name, ID: v.ID}
				}
			}
		}
	}

	s.Name = name

	// Both shapes are plain JSON with the same fields, so neither step can fail.
	raw, _ := json.Marshal(s)

	var out alexa.Slot

	_ = json.Unmarshal(raw, &out)

	return out
}
