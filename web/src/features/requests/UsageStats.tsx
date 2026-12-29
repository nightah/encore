import { useTranslation } from "react-i18next";

import type { RequestStats, StatsHour } from "@api/generated/model";
import { useRequestStats } from "@api/requests";
import { outcomeChip } from "@components/status";
import { type Bar, BarChart, RankList } from "@components/ui/BarChart";
import { Section } from "@components/ui/Card";
import { Chip, ToggleChip, type Tone } from "@components/ui/Chip";
import { SegmentBar } from "@components/ui/Meter";
import { EmptyState, ErrorState, LoadingBlock } from "@components/ui/States";
import { STATS_RANGES, type StatsRange } from "@features/requests/statsRanges";
import { formatBucket, formatHour, formatNumber, formatPercent } from "@lib/format";

/** Each chip tone's colour as a bar segment. */
const SEGMENT_TONES: Record<Tone, string> = {
  ask: "bg-ask",
  bad: "bg-bad",
  info: "bg-info",
  link: "bg-link",
  neutral: "bg-neutral",
  ok: "bg-ok",
  outline: "bg-line",
  warn: "bg-warn",
};

/** The range picker: one toggle per range. */
export function RangePicker({ days, onChange }: { days: StatsRange; onChange: (days: StatsRange) => void }) {
  const { t } = useTranslation("requests");
  const labels: Record<StatsRange, string> = {
    1: t("stats.range.day"),
    3: t("stats.range.threeDays"),
    7: t("stats.range.week"),
  };
  return (
    // biome-ignore lint/a11y/useSemanticElements: a group of toggle buttons, not a form fieldset
    <div role="group" aria-label={t("stats.range.label")} className="flex flex-wrap gap-2">
      {STATS_RANGES.map((range) => (
        <ToggleChip key={range} pressed={range === days} onClick={() => onChange(range)}>
          {labels[range]}
        </ToggleChip>
      ))}
    </div>
  );
}

/** The hour of the day with the most requests, the earliest of a tie. The server always sends all 24. */
function busiestHour(hours: StatsHour[]): StatsHour {
  return hours.reduce((best, hour) => (hour.total > best.total ? hour : best));
}

/** The usage stats for `days`: totals, charts over time and by hour, outcomes, and what was asked for, where. */
export function UsageStats({ days }: { days: StatsRange }) {
  const { t } = useTranslation("requests");
  const { data, error, refetch, isPending } = useRequestStats(days);

  if (isPending) return <LoadingBlock label={t("stats.loading")} />;
  return (
    <>
      {error ? <ErrorState error={error} onRetry={() => refetch()} /> : null}
      {data?.total === 0 ? <EmptyState title={t("stats.empty.title")}>{t("stats.empty.body")}</EmptyState> : null}
      {data?.total ? <StatsBody stats={data} /> : null}
    </>
  );
}

function StatsBody({ stats }: { stats: RequestStats }) {
  const { t } = useTranslation("requests");
  const chart = {
    failedLabel: t("stats.chart.failed"),
    totalLabel: t("stats.chart.requests"),
  };
  const overTime: Bar[] = stats.over_time.map((bucket) => ({
    axisLabel: stats.bucket === "day" ? formatBucket(bucket.local, "day", true) : undefined,
    failed: bucket.failed,
    key: bucket.start,
    label: formatBucket(bucket.local, stats.bucket),
    total: bucket.total,
  }));
  const byHour: Bar[] = stats.hour_of_day.map((hour) => ({
    failed: hour.failed,
    key: String(hour.hour),
    label: formatHour(hour.hour),
    total: hour.total,
  }));
  const busiest = busiestHour(stats.hour_of_day);
  const share = (total: number) => t("stats.share", { total: stats.total, value: total });
  const outcomes = stats.outcomes.map((outcome) => ({
    ...outcome,
    chip: outcomeChip({ intent: "", outcome: outcome.outcome, target: "" }),
  }));

  return (
    <>
      <p className="text-muted text-sm">{t("stats.zone", { timezone: stats.timezone })}</p>
      <dl className="m-0 grid grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-3">
        {[
          { label: t("stats.requests"), value: formatNumber(stats.total) },
          { label: t("stats.success"), value: formatPercent((stats.total - stats.failed) / stats.total) },
          { label: t("stats.failed"), value: formatNumber(stats.failed) },
          { label: t("stats.busiestHour"), value: formatHour(busiest.hour) },
        ].map((tile) => (
          <div key={tile.label} className="flex flex-col gap-1 rounded-xl border border-line bg-surface px-4 py-3">
            <dt className="font-mono text-[11px] text-muted uppercase tracking-[0.06em]">{tile.label}</dt>
            <dd className="m-0 font-display font-semibold text-2xl text-ink">{tile.value}</dd>
          </div>
        ))}
      </dl>

      <div className="grid gap-4.5 min-[1000px]:grid-cols-2">
        <Section id="stats-time" title={t("stats.overTime")}>
          <BarChart
            bars={overTime}
            caption={t("stats.overTime")}
            periodLabel={t("stats.chart.period")}
            labelEvery={stats.bucket === "hour" ? 6 : 1}
            {...chart}
          />
        </Section>
        <Section id="stats-hour" title={t("stats.hourOfDay.title")}>
          <BarChart
            bars={byHour}
            caption={t("stats.hourOfDay.title")}
            periodLabel={t("stats.hourOfDay.hour")}
            labelEvery={6}
            {...chart}
          />
        </Section>
      </div>

      <Section id="stats-outcomes" title={t("stats.outcomes")}>
        <SegmentBar
          label={outcomes.map((outcome) => `${outcome.chip.label}: ${formatNumber(outcome.total)}`).join(", ")}
          segments={outcomes.map((outcome) => ({
            className: SEGMENT_TONES[outcome.chip.tone],
            value: outcome.total,
          }))}
        />
        <ul className="flex flex-wrap gap-2.5">
          {outcomes.map((outcome) => (
            <li key={outcome.outcome} className="flex items-center gap-1.5 text-sm">
              <Chip tone={outcome.chip.tone}>{outcome.chip.label}</Chip>
              <span className="font-mono text-[13px] text-muted">{formatNumber(outcome.total)}</span>
            </li>
          ))}
        </ul>
      </Section>

      <div className="grid gap-4.5 min-[1000px]:grid-cols-2">
        <Section id="stats-titles" title={t("stats.titles")}>
          <RankList
            label={t("stats.titles")}
            shareLabel={share}
            items={stats.titles.map((title) => ({ ...title, key: title.name }))}
          />
        </Section>
        <Section id="stats-intents" title={t("stats.intents")}>
          <RankList
            label={t("stats.intents")}
            shareLabel={share}
            items={stats.intents.map((intent) => ({ ...intent, key: intent.name }))}
          />
        </Section>
        <Section id="stats-devices" title={t("stats.devices.title")}>
          <RankList
            label={t("stats.devices.title")}
            shareLabel={share}
            items={stats.devices.map((device) => ({
              failed: device.failed,
              key: String(device.device_id),
              muted: device.device_id === null,
              name:
                device.device_id === null
                  ? t("stats.devices.forgotten")
                  : [device.name || t("stats.devices.unnamed"), device.room].filter(Boolean).join(" · "),
              total: device.total,
            }))}
          />
        </Section>
        <Section id="stats-rooms" title={t("stats.rooms.title")}>
          <RankList
            label={t("stats.rooms.title")}
            shareLabel={share}
            items={stats.rooms.map((room) => ({
              failed: room.failed,
              key: String(room.room_id),
              muted: room.room_id === null,
              name: room.room_id === null ? t("stats.rooms.none") : room.name,
              total: room.total,
            }))}
          />
        </Section>
      </div>
    </>
  );
}
