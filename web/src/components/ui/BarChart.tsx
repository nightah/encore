import { cn } from "@components/ui/cn";
import { formatNumber } from "@lib/format";

export interface Bar {
  /** Unique among the bars: a clock change can repeat a label. */
  key: string;
  /** The bar's name in the table and its tooltip: "14:00", "Thu 12 Nov". */
  label: string;
  /** A shorter name for the axis, where the bars sit side by side; the label when unset. */
  axisLabel?: string;
  total: number;
  failed: number;
}

/** Room in the drawing for one bar and the gap after it, in viewBox units. */
const STEP = 10;
const GAP = 2;
const HEIGHT = 100;

/**
 * Column chart of request counts, each bar's failed share drawn in the failure colour at its foot. The drawing is decorative: a table under it, read out but not shown, carries the numbers.
 *
 * The axis shows every `labelEvery`th bar's label, so they don't crowd.
 */
export function BarChart({
  bars,
  caption,
  periodLabel,
  totalLabel,
  failedLabel,
  labelEvery,
}: {
  bars: Bar[];
  caption: string;
  periodLabel: string;
  totalLabel: string;
  failedLabel: string;
  labelEvery: number;
}) {
  const max = Math.max(1, ...bars.map((bar) => bar.total));
  const width = bars.length * STEP;
  return (
    <figure className="m-0 flex flex-col gap-1.5">
      <svg
        aria-hidden="true"
        viewBox={`0 0 ${width} ${HEIGHT}`}
        preserveAspectRatio="none"
        className="h-36 w-full overflow-visible"
      >
        <line x1={0} x2={width} y1={HEIGHT} y2={HEIGHT} className="stroke-line" vectorEffect="non-scaling-stroke" />
        {bars.map((bar, index) => {
          const x = index * STEP + GAP / 2;
          const height = (bar.total / max) * HEIGHT;
          const failed = (bar.failed / max) * HEIGHT;
          return (
            <g key={bar.key}>
              <title>{`${bar.label}: ${formatNumber(bar.total)}`}</title>
              {/* A full-height strip, so the tooltip shows over empty bars too. */}
              <rect x={x} y={0} width={STEP - GAP} height={HEIGHT} className="fill-transparent" />
              <rect x={x} y={HEIGHT - height} width={STEP - GAP} height={height - failed} className="fill-accent" />
              <rect x={x} y={HEIGHT - failed} width={STEP - GAP} height={failed} className="fill-bad" />
            </g>
          );
        })}
      </svg>
      {/* The drawing runs left to right in every language, so its labels do too. */}
      <div aria-hidden="true" dir="ltr" className="flex font-mono text-[11px] text-muted">
        {bars.map((bar, index) => (
          <span key={bar.key} className="min-w-0 flex-1 overflow-visible whitespace-nowrap text-center">
            {index % labelEvery === 0 ? (bar.axisLabel ?? bar.label) : ""}
          </span>
        ))}
      </div>
      <figcaption className="sr-only">{caption}</figcaption>
      <div className="sr-only">
        <table>
          <caption>{caption}</caption>
          <thead>
            <tr>
              <th scope="col">{periodLabel}</th>
              <th scope="col">{totalLabel}</th>
              <th scope="col">{failedLabel}</th>
            </tr>
          </thead>
          <tbody>
            {bars.map((bar) => (
              <tr key={bar.key}>
                <th scope="row">{bar.label}</th>
                <td>{formatNumber(bar.total)}</td>
                <td>{formatNumber(bar.failed)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </figure>
  );
}

/** A ranked list of counts, each with a bar against the largest. The bars are decorative; each item reads as its name and count. */
export function RankList({
  items,
  label,
  shareLabel,
}: {
  items: Array<{ key: string; name: string; total: number; failed: number; muted?: boolean }>;
  label: string;
  /** "3 of 12", for a bar's tooltip. */
  shareLabel: (total: number) => string;
}) {
  const max = Math.max(1, ...items.map((item) => item.total));
  return (
    <ol aria-label={label} className="flex flex-col gap-2.5">
      {items.map((item) => (
        <li key={item.key} className="flex flex-col gap-1">
          <span className="flex items-baseline justify-between gap-3 text-sm">
            <span className={cn("min-w-0 truncate", item.muted && "text-muted italic")}>{item.name}</span>
            <span className="font-mono text-[13px] text-muted">{formatNumber(item.total)}</span>
          </span>
          <span
            aria-hidden="true"
            title={shareLabel(item.total)}
            className="flex h-1.5 overflow-hidden rounded-full bg-track"
          >
            <span
              className="block h-full bg-accent"
              style={{ width: `${((item.total - item.failed) / max) * 100}%` }}
            />
            <span className="block h-full bg-bad" style={{ width: `${(item.failed / max) * 100}%` }} />
          </span>
        </li>
      ))}
    </ol>
  );
}
