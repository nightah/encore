import { expect, it } from "vitest";

import type { Match, RequestDetail } from "@api/generated/model";
import { isUnmatched } from "@features/requests/unmatched";

const request: RequestDetail = {
  device_id: 1,
  device_name: "Lounge Echo",
  duration_ms: 1,
  heard: "",
  id: 1,
  intent: "PlayMedia",
  kodi_calls: [],
  locale: "en-AU",
  match: null,
  note: "",
  outcome: "ok",
  simulated: false,
  slots: {},
  speech: "",
  target: "",
  time: "2026-11-12T10:00:00Z",
  timing: null,
  via: null,
};
const match = (decision: Match["decision"]): Match => ({
  candidates: [],
  decision,
  error: "",
  margin: 0,
  normalized: "",
  target: "",
});

it.each<[string, Partial<RequestDetail>, boolean]>([
  ["a title that wasn't found", { outcome: "not_found" }, true],
  ["a match that found nothing", { match: match("not_found") }, true],
  ["a match too close to call", { match: match("ask"), outcome: "asked" }, true],
  ["Amazon's fallback intent", { intent: "AMAZON.FallbackIntent" }, true],
  ["an answer outside a question", { note: "fallback" }, true],
  [
    "a question Alexa gave up on",
    { intent: "SessionEndedRequest", note: "session ended: EXCEEDED_MAX_REPROMPTS" },
    true,
  ],
  ["a session that ended otherwise", { intent: "SessionEndedRequest", note: "session ended: USER_INITIATED" }, false],
  ["a clear match", { match: match("play"), outcome: "played" }, false],
  ["the simulator's request", { outcome: "not_found", simulated: true }, false],
])("tells whether %s is listed", (_, over, want) => {
  expect(isUnmatched({ ...request, ...over })).toBe(want);
});
