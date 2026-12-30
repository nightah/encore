import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";

import type { RequestStats } from "@api/generated/model";
import { FakeEventSource } from "@test/eventSource";
import { server } from "@test/server";
import { failWith, recordRequests, renderApp } from "@test/utils";

const DAY = 86_400_000;

/** Three days counted in Melbourne, its time 13:00 UTC being midnight there. */
function stats(days: number): RequestStats {
  const hourly = days === 1;
  const over = hourly
    ? Array.from({ length: 24 }, (_, i) => ({
        failed: i === 23 ? 1 : 0,
        local: `2026-11-12T${String(i).padStart(2, "0")}:00`,
        start: new Date(Date.UTC(2026, 10, 11, 13 + i)).toISOString(),
        total: i === 23 ? 3 : 0,
      }))
    : Array.from({ length: days }, (_, i) => ({
        failed: i === days - 1 ? 2 : 0,
        local: `2026-11-${String(13 - days + i).padStart(2, "0")}T00:00`,
        start: new Date(Date.UTC(2026, 10, 12 - days, 13) + i * DAY).toISOString(),
        total: i === days - 1 ? 8 : 2,
      }));
  const total = over.reduce((sum, bucket) => sum + bucket.total, 0);
  const failed = over.reduce((sum, bucket) => sum + bucket.failed, 0);
  return {
    bucket: hourly ? "hour" : "day",
    days,
    devices: [
      { device_id: 1, failed: 1, name: "Lounge Echo Show", room: "Lounge", room_id: 1, total: 6 },
      { device_id: 4, failed: 0, name: "", room: "", room_id: null, total: 3 },
      { device_id: null, failed: 1, name: "", room: "", room_id: null, total: total - 9 },
    ],
    failed,
    from: over[0]?.start ?? "",
    hour_of_day: Array.from({ length: 24 }, (_, hour) => ({
      failed: hour === 20 ? failed : 0,
      hour,
      total: hour === 20 ? total - 2 : hour === 7 ? 2 : 0,
    })),
    intents: [
      { failed: 1, name: "WatchShow", total: 7 },
      { failed: 0, name: "Pause", total: 3 },
    ],
    outcomes: [
      { outcome: "played", total: total - failed - 1 },
      { outcome: "error", total: failed },
      { outcome: "asked", total: 1 },
    ],
    over_time: over,
    rooms: [
      { failed: 1, name: "Lounge", room_id: 1, total: 6 },
      { failed: 1, name: "", room_id: null, total: total - 6 },
    ],
    timezone: "Australia/Melbourne",
    titles: [
      { failed: 0, name: "Bluey", total: 5 },
      { failed: 1, name: "Severance", total: 2 },
    ],
    to: new Date(Date.UTC(2026, 10, 12, 13, 30)).toISOString(),
    total,
  };
}

function serveStats(make: (days: number) => RequestStats = stats) {
  server.use(
    http.get("*/api/v1/requests/stats", ({ request }) =>
      HttpResponse.json(make(Number(new URL(request.url).searchParams.get("days")))),
    ),
  );
}

const request = {
  device_id: 1,
  device_name: "Lounge Echo Show",
  duration_ms: 120,
  heard: "pause",
  intent: "Pause",
  locale: "en-AU",
  outcome: "ok",
  simulated: false,
  target: "Lounge",
  time: new Date().toISOString(),
};

describe("Usage stats", () => {
  it("counts the week by default once the stats arrive", async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/api/v1/requests/stats", async () => {
        await held;
        return HttpResponse.json(stats(7));
      }),
    );
    const log = recordRequests();
    renderApp("/request-log/stats");

    expect(await screen.findByRole("heading", { level: 1, name: "Usage stats" })).toBeInTheDocument();
    expect(await screen.findByText("Counting requests…")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "7 days" })).toHaveAttribute("aria-pressed", "true");

    release();

    expect(await screen.findByText("Days and hours are in Australia/Melbourne time.")).toBeInTheDocument();
    expect(log.some((r) => r.path === "/requests/stats?days=7")).toBe(true);

    const tiles = screen.getByText("Success rate").closest("dl");
    if (!(tiles instanceof HTMLElement)) throw new Error("no tiles");
    // 20 requests, 2 failed.
    expect(within(tiles).getByText("20")).toBeInTheDocument();
    expect(within(tiles).getByText("90%")).toBeInTheDocument();
    expect(within(tiles).getByText("2")).toBeInTheDocument();
    expect(within(tiles).getByText("20:00")).toBeInTheDocument();

    // The charts read out as tables, days named in the zone they were counted in.
    const overTime = screen.getByRole("table", { name: "Requests over time" });
    expect(within(overTime).getAllByRole("row")).toHaveLength(8);
    expect(within(overTime).getByRole("row", { name: "Thu 12 Nov 8 2" })).toBeInTheDocument();
    expect(within(overTime).getByRole("row", { name: "Fri 6 Nov 2 0" })).toBeInTheDocument();
    const byHour = screen.getByRole("table", { name: "By hour of day" });
    expect(within(byHour).getByRole("row", { name: "20:00 18 2" })).toBeInTheDocument();

    expect(screen.getByRole("img", { name: "Played: 17, Error: 2, Asked which one: 1" })).toBeInTheDocument();

    const titles = screen.getByRole("list", { name: "Most requested titles" });
    expect(
      within(titles)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Bluey5", "Severance2"]);
    const intents = screen.getByRole("list", { name: "Most used intents" });
    expect(within(intents).getAllByRole("listitem")[0]).toHaveTextContent("WatchShow7");
    const devices = screen.getByRole("list", { name: "Echo devices" });
    expect(
      within(devices)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Lounge Echo Show · Lounge6", "Unnamed Echo3", "Forgotten Echos11"]);
    const rooms = screen.getByRole("list", { name: "Rooms" });
    expect(
      within(rooms)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Lounge6", "No room14"]);
  });

  it("counts the last 24 hours by the hour", async () => {
    serveStats();
    const log = recordRequests();
    const user = userEvent.setup();
    const { router } = renderApp("/request-log/stats");
    await screen.findByRole("table", { name: "Requests over time" });

    await user.click(screen.getByRole("button", { name: "24 hours" }));

    const overTime = await screen.findByRole("table", { name: "Requests over time" });
    await waitFor(() => expect(within(overTime).getAllByRole("row")).toHaveLength(25));
    // 13:00 UTC is midnight in Melbourne.
    expect(within(overTime).getByRole("row", { name: "00:00 0 0" })).toBeInTheDocument();
    expect(within(overTime).getByRole("row", { name: "00:00 0 0" }).previousElementSibling).toBeNull();
    expect(within(overTime).getByRole("row", { name: "23:00 3 1" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "24 hours" })).toHaveAttribute("aria-pressed", "true");
    expect(router.state.location.search).toEqual({ days: 1 });
    expect(log.some((r) => r.path === "/requests/stats?days=1")).toBe(true);
  });

  it("reads a range it doesn't offer as the week", async () => {
    serveStats();
    const log = recordRequests();
    renderApp("/request-log/stats?days=5");

    await screen.findByRole("table", { name: "Requests over time" });
    expect(screen.getByRole("button", { name: "7 days" })).toHaveAttribute("aria-pressed", "true");
    expect(log.some((r) => r.path === "/requests/stats?days=5")).toBe(false);
  });

  it("says when nothing was asked", async () => {
    serveStats((days) => ({ ...stats(days), total: 0 }));
    renderApp("/request-log/stats?days=3");

    expect(await screen.findByText("No requests yet")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "3 days" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows why the stats couldn't be counted, and counts again on retry", async () => {
    failWith("get", "/requests/stats", 500, "database is locked");
    renderApp("/request-log/stats");

    expect(await screen.findByText(/database is locked/)).toBeInTheDocument();

    serveStats();
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));

    expect(await screen.findByText("Bluey")).toBeInTheDocument();
    expect(screen.queryByText(/database is locked/)).not.toBeInTheDocument();
  });

  it("counts again when an Echo's request arrives, but not the simulator's", async () => {
    let served = 0;
    server.use(
      http.get("*/api/v1/requests/stats", () => {
        served++;
        const s = stats(7);
        return HttpResponse.json({ ...s, failed: 0, total: s.total + served });
      }),
    );
    renderApp("/request-log/stats");
    const tiles = (await screen.findByText("Success rate")).closest("dl");
    if (!(tiles instanceof HTMLElement)) throw new Error("no tiles");
    expect(within(tiles).getByText("21")).toBeInTheDocument();

    FakeEventSource.emit("request", { ...request, id: 9100, simulated: true });
    FakeEventSource.emit("request", { ...request, id: 9101 });

    expect(await within(tiles).findByText("22")).toBeInTheDocument();
    expect(served).toBe(2);
  });

  it("counts a request that arrives while the first count is on its way", async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let counted = () => {};
    const firstCount = new Promise<void>((resolve) => {
      counted = resolve;
    });
    let served = 0;
    server.use(
      http.get("*/api/v1/requests/stats", async () => {
        const total = 20 + ++served;
        if (served === 1) {
          counted();
          await held;
        }
        return HttpResponse.json({ ...stats(7), total });
      }),
    );
    renderApp("/request-log/stats");
    expect(await screen.findByText("Counting requests…")).toBeInTheDocument();
    await firstCount;

    FakeEventSource.emit("request", { ...request, id: 9100 });
    release();

    expect(await screen.findByText("22")).toBeInTheDocument();
  });

  it("keeps the last count on screen when counting again fails", async () => {
    serveStats();
    renderApp("/request-log/stats");
    await screen.findByText("Bluey");

    failWith("get", "/requests/stats", 500, "database is locked");
    FakeEventSource.emit("request", { ...request, id: 9100 });

    expect(await screen.findByText(/database is locked/)).toBeInTheDocument();
    expect(screen.getByText("Bluey")).toBeInTheDocument();
  });

  it("opens from the request log", async () => {
    serveStats();
    const user = userEvent.setup();
    renderApp("/request-log");

    await user.click(await screen.findByRole("link", { name: "Usage stats" }));

    expect(await screen.findByRole("heading", { level: 1, name: "Usage stats" })).toBeInTheDocument();
    await user.click(within(screen.getByRole("main")).getByRole("link", { name: "Request log" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Request log" })).toBeInTheDocument();
  });
});
