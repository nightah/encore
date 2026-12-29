import type {
  Device,
  RequestDetail,
  RequestStats,
  Room,
  StatsCount,
  StatsDevice,
  StatsOutcome,
  StatsRoom,
} from "@api/generated/model";

const HOUR = 3_600_000;

/** The slots the server looks for a title in, in its order. */
const TITLE_SLOTS = ["Movie", "Show", "Query", "Title", "Artist", "Album", "Song", "Playlist", "Channel"];

function bump<T extends { total: number; failed?: number }>(
  map: Map<string, T>,
  key: string,
  make: () => T,
  failed: boolean,
) {
  const entry = map.get(key) ?? make();
  entry.total++;
  if (failed && entry.failed !== undefined) entry.failed++;
  map.set(key, entry);
}

function ranked<T extends { total: number }>(map: Map<string, T>, limit = Infinity): T[] {
  return [...map.values()].sort((a, b) => b.total - a.total).slice(0, limit);
}

/** `at` as the browser's wall clock, "2026-11-12T14:00", as the server sends a bucket's start. */
function wallClock(at: number): string {
  const d = new Date(at);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** The usage stats the server would count from `requests`, in the browser's time zone. */
export function requestStats(
  requests: RequestDetail[],
  devices: Device[],
  rooms: Room[],
  days: number,
  now = Date.now(),
): RequestStats {
  const today = new Date(now);
  const starts =
    days === 1
      ? Array.from({ length: 24 }, (_, i) => {
          const hour = new Date(now);
          hour.setMinutes(0, 0, 0);
          return hour.getTime() - (23 - i) * HOUR;
        })
      : Array.from({ length: days }, (_, i) =>
          new Date(today.getFullYear(), today.getMonth(), today.getDate() - days + 1 + i).getTime(),
        );
  const over = starts.map((start) => ({
    failed: 0,
    local: wallClock(start),
    start: new Date(start).toISOString(),
    total: 0,
  }));
  const hours = Array.from({ length: 24 }, (_, hour) => ({ failed: 0, hour, total: 0 }));
  const outcomes = new Map<string, StatsOutcome>();
  const intents = new Map<string, StatsCount>();
  const titles = new Map<string, StatsCount>();
  const byDevice = new Map<string, StatsDevice>();
  const byRoom = new Map<string, StatsRoom>();
  let total = 0;
  let failed = 0;

  for (const r of requests) {
    const at = new Date(r.time).getTime();
    if (r.simulated || at < (starts[0] ?? 0) || at > now) continue;
    const bucket = over.findLastIndex((_, i) => (starts[i] ?? 0) <= at);
    const fail = r.outcome === "error" || r.outcome === "unlinked";
    const slot = over[bucket];
    const hour = hours[new Date(at).getHours()];
    if (slot) {
      slot.total++;
      if (fail) slot.failed++;
    }
    if (hour) {
      hour.total++;
      if (fail) hour.failed++;
    }
    total++;
    if (fail) failed++;
    bump(outcomes, r.outcome, () => ({ outcome: r.outcome, total: 0 }), false);
    bump(intents, r.intent, () => ({ failed: 0, name: r.intent, total: 0 }), fail);
    const asked = TITLE_SLOTS.map((slot) => r.slots[slot]).find(Boolean);
    const title = r.outcome === "played" ? (r.match?.candidates[0]?.title ?? asked) : asked;
    if (title && r.outcome !== "asked")
      bump(titles, title.toLowerCase(), () => ({ failed: 0, name: title, total: 0 }), fail);
    const device = devices.find((d) => d.id === r.device_id);
    const room = rooms.find((x) => x.id === device?.room_id);
    bump(
      byDevice,
      String(device?.id ?? null),
      () => ({
        device_id: device?.id ?? null,
        failed: 0,
        name: device?.name ?? "",
        room: room?.name ?? "",
        room_id: room?.id ?? null,
        total: 0,
      }),
      fail,
    );
    bump(
      byRoom,
      String(room?.id ?? null),
      () => ({ failed: 0, name: room?.name ?? "", room_id: room?.id ?? null, total: 0 }),
      fail,
    );
  }

  return {
    bucket: days === 1 ? "hour" : "day",
    days,
    devices: ranked(byDevice),
    failed,
    from: new Date(starts[0] ?? now).toISOString(),
    hour_of_day: hours,
    intents: ranked(intents, 10),
    outcomes: ranked(outcomes),
    over_time: over,
    rooms: ranked(byRoom),
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    titles: ranked(titles, 10),
    to: new Date(now).toISOString(),
    total,
  };
}
