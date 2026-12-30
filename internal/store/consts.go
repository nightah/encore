package store

import (
	"time"
)

// FileName is the database file's name within the data directory.
const FileName = "encore.db"

const aliasColumns = `id, kodi_instance_id, media_kind, media_id, alias, normalised, created_at`

const deviceColumns = `id, alexa_device_id, display_name, room_id, kodi_instance_id, first_seen, last_seen, request_count`

const kodiColumns = `id, name, scheme, host, port, path, username, password_secret_ref, ws_port, mac, broadcast_addr, is_default_for_unlinked, language, timezone, shutdown_quits, preferred_quality, search_mode, skin_profile, screen_width, screen_height, library_group_id, created_at, updated_at`

// Library group states.
const (
	// GroupSolo is a group of one instance.
	GroupSolo LibraryGroupState = "solo"
	// GroupLikelyShared means sampled library items agree across the members.
	GroupLikelyShared LibraryGroupState = "likely_shared"
	// GroupConfirmedShared means a playback change on one member was seen on the others.
	GroupConfirmedShared LibraryGroupState = "confirmed_shared"
	// GroupManual means the user or the config file grouped the members.
	GroupManual LibraryGroupState = "manual"
)

const libraryGroupColumns = `id, name, source_instance_id, state, manual, evidence, created_at, updated_at`

// Request log retention defaults.
const (
	DefaultRequestLogMaxEntries = 500
	DefaultRequestLogMaxAge     = 7 * 24 * time.Hour
)

// unmatchedLookback is how far back a fallback or a question Alexa gave up on looks for the request whose words it takes: a session's turns are seconds apart.
const unmatchedLookback = 2 * time.Minute

// Reasons a request is listed among the phrases that didn't match.
const (
	// UnmatchedNotFound is a title that matched nothing.
	UnmatchedNotFound = "not_found"
	// UnmatchedLowConfidence is a title too close to call, so Alexa asked which was meant.
	UnmatchedLowConfidence = "low_confidence"
	// UnmatchedFallback is an utterance Alexa couldn't map to any of the skill's intents.
	UnmatchedFallback = "fallback"
	// UnmatchedReprompts is a question Alexa gave up on after asking it again (EXCEEDED_MAX_REPROMPTS).
	UnmatchedReprompts = "reprompts"
)

// fallbackNote is the request log note on an answer given outside a question that Encore couldn't act on, which is answered like AMAZON.FallbackIntent but carries its own words.
const fallbackNote = "fallback"

// unmatchedAnswer marks such an answer inside unmatchedQuery, so it keeps its own words; it is listed as UnmatchedFallback.
const unmatchedAnswer = "answer"

// foldFunc is the SQL function that folds a phrase for grouping, since SQLite's lower() folds only ASCII.
const foldFunc = "encore_fold"

const requestLogColumns = `id, ts, request_id, device_id, locale, intent, slots, match_info, kodi_calls, timing, speech, outcome, duration_ms, simulated`

// Spoken name kinds.
const (
	// SpokenRoom is another name for the room, said as "in the lounge room".
	SpokenRoom SpokenKind = "room"
	// SpokenDevice names a device in the room, said as "on the TV".
	SpokenDevice SpokenKind = "device"
)

const roomColumns = `id, name, kodi_instance_id, created_at, updated_at`

const secretColumns = `id, key_id, nonce, ciphertext, created_at, updated_at` //nolint:gosec // column names, not a credential

const sessionColumns = `id_hash, username, created_at, expires_at, last_seen_at`

// Request stats defaults.
const (
	// DefaultStatsTop is how many intents and titles Stats returns when the query doesn't say.
	DefaultStatsTop = 10
	// StatsQuarter is the slice of time Stats counts requests in. Every time zone's offset from UTC is a whole number of quarter hours, so quarters add up to local hours and days in any of them.
	StatsQuarter = 15 * time.Minute
)

// unmatchedSources finds the requests that went wrong and, as src, the request each takes its words and target from. A fallback or a question Alexa gave up on carries none of its own, so it takes them from the question the same device was asked shortly before it, unless that exchange has since ended: something else was answered, or the question was cancelled or its session closed. ?1 is unmatchedLookback in milliseconds.
const unmatchedSources = `
WITH flagged AS (
	SELECT r.id, r.ts, r.device_id,
		CASE
			WHEN r.intent = 'AMAZON.FallbackIntent' THEN '` + UnmatchedFallback + `'
			WHEN json_extract(r.match_info, '$.note') = '` + fallbackNote + `' THEN '` + unmatchedAnswer + `'
			WHEN r.intent = 'SessionEndedRequest' THEN '` + UnmatchedReprompts + `'
			WHEN r.outcome = 'not_found' OR json_extract(r.match_info, '$.decision') = 'not_found' THEN '` + UnmatchedNotFound + `'
			ELSE '` + UnmatchedLowConfidence + `'
		END AS reason
	FROM request_log r
	WHERE r.simulated = 0 AND (
		r.outcome = 'not_found'
		OR r.intent = 'AMAZON.FallbackIntent'
		OR json_extract(r.match_info, '$.decision') IN ('ask', 'not_found')
		OR json_extract(r.match_info, '$.note') = '` + fallbackNote + `'
		OR (r.intent = 'SessionEndedRequest' AND json_extract(r.match_info, '$.note') LIKE 'session ended: EXCEEDED_MAX_REPROMPTS%')
	)
),
sourced AS (
	SELECT f.id, f.ts, CASE WHEN f.reason = '` + unmatchedAnswer + `' THEN '` + UnmatchedFallback + `' ELSE f.reason END AS reason,
		CASE WHEN f.reason IN ('` + UnmatchedFallback + `', '` + UnmatchedReprompts + `') THEN (
			SELECT p.id FROM request_log p
			WHERE p.device_id = f.device_id AND p.ts BETWEEN f.ts - ?1 AND f.ts AND p.id < f.id
				AND coalesce(json_extract(p.match_info, '$.normalized'), '') <> ''
				AND (p.outcome = 'asked' OR json_extract(p.match_info, '$.decision') = 'ask')
				AND NOT EXISTS (
					SELECT 1 FROM request_log e
					WHERE e.device_id = p.device_id AND e.ts BETWEEN p.ts AND f.ts AND e.id > p.id AND e.id < f.id
						AND e.intent <> 'AMAZON.FallbackIntent'
						AND (e.outcome NOT IN ('', 'asked') OR (e.outcome = '' AND e.intent IN ('SessionEndedRequest', 'LaunchRequest', 'AMAZON.CancelIntent', 'AMAZON.StopIntent', 'AMAZON.NoIntent')))
				)
			ORDER BY p.ts DESC, p.id DESC LIMIT 1
		) ELSE f.id END AS src
	FROM flagged f
)`

// unmatchedTargetQuery reads the Kodi instance a request that went wrong was aimed at.
const unmatchedTargetQuery = unmatchedSources + `
SELECT coalesce(json_extract(src.match_info, '$.target'), '')
FROM sourced s LEFT JOIN request_log src ON src.id = s.src
WHERE s.id = ?2`

// unmatchedQuery groups the requests that went wrong by the phrase that was heard; requests that share a source count once. Rows at or before a phrase's dismissal in the listed library are left out, and SQLite fills the bare columns from the row holding MAX(ts).
const unmatchedQuery = unmatchedSources + `,
phrased AS (
	SELECT s.id, s.ts, s.reason, coalesce(s.src, s.id) AS src,
		coalesce(json_extract(src.match_info, '$.target'), '') AS target,
		coalesce(src.locale, '') AS locale,
		coalesce(nullif(json_extract(src.match_info, '$.query'), ''), ` + heardExpr + `) AS heard,
		` + foldFunc + `(coalesce(nullif(json_extract(src.match_info, '$.normalized'), ''), ` + heardExpr + `, '')) AS phrase
	FROM sourced s LEFT JOIN request_log src ON src.id = s.src
),
kept AS (
	SELECT p.* FROM phrased p LEFT JOIN unmatched_dismissals d ON d.phrase = p.phrase AND d.library_id = ?5
	WHERE (d.dismissed_at IS NULL OR p.ts > d.dismissed_at)
		AND (?2 IS NULL OR p.target = '' OR p.target IN (SELECT value FROM json_each(?2)))
)
SELECT phrase, COUNT(DISTINCT src) AS n, MAX(ts) AS last_ts, id, heard, target, locale,
	group_concat(DISTINCT reason) AS reasons
FROM kept
GROUP BY phrase
ORDER BY last_ts DESC, id DESC
LIMIT ?3 OFFSET ?4`

// heardExpr picks the words Alexa heard from a logged request's slots, preferring the slots that hold a title to the artist or album that narrows it.
const heardExpr = `coalesce(nullif(json_extract(src.slots, '$.Movie'), ''), nullif(json_extract(src.slots, '$.Show'), ''), nullif(json_extract(src.slots, '$.Query'), ''),
	nullif(json_extract(src.slots, '$.Title'), ''), nullif(json_extract(src.slots, '$.Song'), ''), nullif(json_extract(src.slots, '$.Album'), ''),
	nullif(json_extract(src.slots, '$.MusicVideo'), ''), nullif(json_extract(src.slots, '$.Artist'), ''), nullif(json_extract(src.slots, '$.Playlist'), ''),
	nullif(json_extract(src.slots, '$.Channel'), ''), nullif(json_extract(src.slots, '$.Answer'), ''))`
