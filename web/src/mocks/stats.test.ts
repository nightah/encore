import { expect, it } from "vitest";

import type { RequestDetail } from "@api/generated/model";
import { requestStats } from "@mocks/stats";

const NOW = Date.UTC(2026, 10, 12, 2);

function request(over: Partial<RequestDetail>): RequestDetail {
  return {
    device_id: null,
    device_name: "",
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
    time: new Date(NOW - 60_000).toISOString(),
    timing: null,
    unmatched_target: null,
    via: null,
    ...over,
  };
}

function titles(over: Partial<RequestDetail>) {
  return requestStats([request(over)], [], [], 7, NOW).titles.map((title) => title.name);
}

it("counts the title a request's slots hold, as the server does, not all that was heard", () => {
  expect(titles({ heard: "pause" })).toEqual([]);
  expect(titles({ heard: "play hot fuzzy", outcome: "not_found", slots: { Title: "hot fuzzy" } })).toEqual([
    "hot fuzzy",
  ]);
});
