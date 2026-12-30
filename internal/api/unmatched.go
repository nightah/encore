package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nightah/encore/internal/store"
)

func (a *API) registerUnmatched(api huma.API) {
	huma.Register(api, protected(huma.Operation{
		OperationID: "listUnmatchedPhrases", Method: http.MethodGet, Path: Prefix + "/requests/unmatched", Tags: []string{"requests"},
		Summary:     "List phrases that didn't match",
		Description: "Recent requests that went wrong, grouped by the normalised phrase Alexa heard: titles that matched nothing, titles too close to call, utterances Alexa couldn't map to an intent, and questions Alexa gave up on after asking again. A fallback or an unanswered question takes its words from the same Echo's request just before it; one with none is grouped under an empty phrase. The simulator's requests are left out, and a dismissed phrase is hidden until it goes wrong again. Most recent first.",
	}),
		func(ctx context.Context, in *struct {
			Limit     int   `query:"limit" default:"20" minimum:"1" maximum:"100"`
			Offset    int   `query:"offset" minimum:"0" doc:"Groups to skip, for the next page"`
			LibraryID int64 `query:"library_id" doc:"Only phrases aimed at one of this library's Kodi instances, or at none; 0 for every phrase"`
		},
		) (*body[UnmatchedPage], error) {
			page, err := a.listUnmatched(ctx, in.Limit, in.Offset, in.LibraryID)

			return &body[UnmatchedPage]{Body: page}, a.problemFor(ctx, err)
		})

	huma.Register(api, protected(huma.Operation{
		OperationID: "dismissUnmatchedPhrase", Method: http.MethodPost, Path: Prefix + "/requests/unmatched/dismiss", Tags: []string{"requests"},
		Summary:     "Dismiss a phrase that didn't match",
		Description: "Hides the phrase from one library's list, or from the list of every library, until a request goes wrong with it again.", DefaultStatus: http.StatusNoContent,
	}),
		func(ctx context.Context, in *struct {
			Body struct {
				Phrase    string `json:"phrase" maxLength:"500" doc:"The group's phrase as listed; empty for requests Alexa sent no words for"`
				LibraryID int64  `json:"library_id" minimum:"0" doc:"The library whose list the phrase is hidden from, as passed to the list; 0 for the list of every library"`
			}
		},
		) (*struct{}, error) {
			return nil, a.problemFor(ctx, a.app.DB().RequestLog().DismissUnmatched(ctx, in.Body.Phrase, in.Body.LibraryID))
		})
}

func (a *API) listUnmatched(ctx context.Context, limit, offset int, libraryID int64) (UnmatchedPage, error) {
	libs, err := a.libraries.List(ctx)
	if err != nil {
		return UnmatchedPage{}, err
	}

	q := store.UnmatchedQuery{Limit: limit, Offset: offset, LibraryID: libraryID}
	// Each instance name's library, so a phrase's alias goes to the library its request was aimed at.
	libraryOf := map[string]int64{}

	for _, l := range libs {
		for _, m := range l.Members {
			libraryOf[m.Name] = l.ID
		}

		if l.ID == libraryID {
			q.Targets = []string{}
			for _, m := range l.Members {
				q.Targets = append(q.Targets, m.Name)
			}
		}
	}

	if libraryID != 0 && q.Targets == nil {
		return UnmatchedPage{}, store.ErrNotFound
	}

	rows, err := a.app.DB().RequestLog().Unmatched(ctx, q)
	if err != nil {
		return UnmatchedPage{}, err
	}

	page := UnmatchedPage{Items: []UnmatchedPhrase{}}

	for i, r := range rows {
		if i == limit {
			next := offset + limit
			page.NextOffset = &next

			break
		}

		p := UnmatchedPhrase{
			Phrase: r.Phrase, Heard: r.Heard, Count: r.Count, LastSeen: r.LastSeen, LastRequestID: r.LastRequestID,
			Target: r.Target, Locale: r.Locale, Reasons: r.Reasons,
		}

		if id, ok := libraryOf[r.Target]; ok {
			p.LibraryID = &id
		}

		page.Items = append(page.Items, p)
	}

	return page, nil
}
