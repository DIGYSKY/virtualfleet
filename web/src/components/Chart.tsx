import clsx from "clsx";
import { type CSSProperties, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { niceTop } from "@/lib/scale";

type Values = readonly (number | null | undefined)[];

export type ChartLine = {
  name: string;
  mean: Values;
  /** The highest measure of each point: the wash goes up to it. */
  peak?: Values;
};

export type ChartProps = {
  /** What is drawn, over what time. Read by screen readers. */
  label: string;
  /** One or two. Two lines have a legend. */
  lines: readonly ChartLine[];
  /** Time of the first point. */
  from: string;
  /** Seconds between two points. */
  step: number;
  format: (value: number) => string;
  /** Top of the scale. Follows the data when absent. */
  max?: number;
  /** 1024 for sizes, 1000 for the rest. */
  base?: 1000 | 1024;
  limit?: { value: number; label: string };
  mark?: { at: string; label: string };
  /** Without axes, to go under a key figure. */
  compact?: boolean;
  /** One bar for each point, for what is counted. The second line stands before the first one. */
  bars?: boolean;
  /** Another period is loading. */
  stale?: boolean;
};

const looks = [
  { stroke: "stroke-gauge", key: "bg-gauge" },
  { stroke: "stroke-gauge-second", key: "bg-gauge-second" },
];

/** Consecutive points. A hole is where nothing was measured. */
function runs(values: Values) {
  const out: [number, number][][] = [];
  let open: [number, number][] | undefined;
  values.forEach((v, x) => {
    if (v == null) open = undefined;
    else if (open) open.push([x, v]);
    else {
      open = [[x, v]];
      out.push(open);
    }
  });
  return out;
}

const path = (points: [number, number][]) => points.map(([x, y]) => `${x} ${y}`).join("L");

/** A load over time. The pointer or the arrow keys read the value of any moment. */
export function Chart({
  label,
  lines,
  from,
  step,
  format,
  max,
  base = 1000,
  limit,
  mark,
  compact,
  bars,
  stale,
}: ChartProps) {
  const { t, locale } = useI18n();
  const [at, setAt] = useState<number | null>(null);

  const count = Math.max(0, ...lines.map((l) => l.mean.length));
  const highest = Math.max(0, ...lines.flatMap((l) => [...(l.peak ?? l.mean)].map((v) => v ?? 0)));
  if (!lines.some((l) => l.mean.some((v) => v != null))) {
    return (
      <p className={clsx("m-0 flex items-center text-muted text-sm", compact ? "h-27.5 px-5" : "h-52.5")}>
        {t.chart.empty}
      </p>
    );
  }
  const top = max ?? (limit ? Math.max(limit.value * 1.12, highest * 1.05) : niceTop(highest, base));
  const ticks = limit ? [limit.value, limit.value / 2, 0] : [top, top / 2, 0];
  const right = Math.max(1, count - 1);
  const start = Date.parse(from);
  const y = (v: number) => 100 - (Math.min(v, top) / top) * 100;
  const place = (points: [number, number][]) => points.map(([x, v]): [number, number] => [x, y(v)]);

  /** Where a point stands, in percent. */
  const across = (i: number) => (bars ? ((i + 0.5) / count) * 100 : (i / right) * 100);

  const moment = (i: number) => {
    const date = new Date(start + i * step * 1000);
    if (step < 86_400) return formatMoment(date.toISOString(), locale);
    return new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric" }).format(date);
  };
  const read = (line: ChartLine, i: number) => {
    const [mean, peak] = [line.mean[i], line.peak?.[i]];
    if (mean == null) return t.chart.nothing;
    const shown = format(mean);
    return peak == null || format(peak) === shown ? shown : t.chart.peak(shown, format(peak));
  };
  const current = Math.min(at ?? right, count - 1);
  const values = lines.map((l) => (lines.length > 1 ? `${l.name} ${read(l, current)}` : read(l, current)));
  const marked = mark && ((Date.parse(mark.at) - start) / (step * 1000) / right) * 100;

  const plot = (
    <div
      className={clsx(
        "relative touch-pan-y rounded-sm has-focus-visible:outline-3 has-focus-visible:outline-accent",
        compact ? "h-27.5 has-focus-visible:-outline-offset-3" : "h-52.5 min-w-0 flex-1",
        stale && "opacity-50",
      )}
      onPointerMove={(e) => {
        const box = e.currentTarget.getBoundingClientRect();
        const share = (e.clientX - box.left) / box.width;
        const i = bars ? Math.floor(share * count) : Math.round(share * right);
        setAt(Math.max(0, Math.min(count - 1, i)));
      }}
      onPointerLeave={() => setAt(null)}
    >
      <svg
        aria-hidden
        viewBox={`0 0 ${right} 100`}
        preserveAspectRatio="none"
        className="absolute inset-0 size-full overflow-visible"
      >
        {!compact &&
          ticks.map((v) => (
            <path
              key={v}
              d={`M0 ${y(v)}H${right}`}
              vectorEffect="non-scaling-stroke"
              className="stroke-1 stroke-line"
            />
          ))}
        {!bars &&
          lines.length === 1 &&
          runs(lines[0]?.peak ?? lines[0]?.mean ?? []).map((run) => (
            <path
              key={run[0]?.[0]}
              d={`M${run[0]?.[0]} 100L${path(place(run))}L${run.at(-1)?.[0]} 100z`}
              className="fill-accent-soft"
            />
          ))}
        {limit && (
          <path
            d={`M0 ${y(limit.value)}H${right}`}
            vectorEffect="non-scaling-stroke"
            strokeDasharray="6 5"
            strokeWidth={1.5}
            className="stroke-danger"
          />
        )}
        {lines.map((line, n) =>
          (bars ? [] : runs(line.mean)).map((run) => (
            <path
              key={`${line.name} ${run[0]?.[0]}`}
              // A lone point is a line without length: its round ends draw a dot.
              d={`M${path(place(run))}${run.length === 1 ? "h0" : ""}`}
              fill="none"
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              vectorEffect="non-scaling-stroke"
              className={looks[n]?.stroke}
            />
          )),
        )}
      </svg>
      {bars &&
        lines.map((line, n) =>
          line.mean.map(
            (v, i) =>
              !!v && (
                <span
                  // biome-ignore lint/suspicious/noArrayIndexKey: a bar is its place in time
                  key={`${line.name} ${i}`}
                  className={clsx(
                    "absolute bottom-0 w-[max(1px,min(1.5rem,var(--slot)-2px))] -translate-x-1/2 rounded-t-sm",
                    looks[n]?.key,
                    at !== null && at !== i && "opacity-60",
                  )}
                  style={
                    {
                      "--slot": `${100 / count}%`,
                      left: `${across(i)}%`,
                      height: `max(2px, ${100 - y(v)}%)`,
                    } as CSSProperties
                  }
                />
              ),
          ),
        )}
      {limit && (
        <span
          className="absolute right-0 rounded-sm bg-surface/80 px-1 font-semibold text-danger text-sm"
          style={{ top: `calc(${y(limit.value)}% + 4px)` }}
        >
          {limit.label}
        </span>
      )}
      {mark && marked !== undefined && marked >= 0 && marked <= 100 && (
        <>
          <span className="absolute inset-y-0 w-px bg-muted" style={{ left: `${marked}%` }} />
          <span
            className="absolute top-1/2 rounded-sm bg-surface/80 px-1.5 font-semibold"
            style={marked > 60 ? { right: `${100 - marked}%` } : { left: `${marked}%` }}
          >
            {mark.label}
          </span>
        </>
      )}
      {/* Only heard and focused: it gives every value to the keyboard and to screen readers. */}
      <input
        type="range"
        min={0}
        max={count - 1}
        value={current}
        aria-label={label}
        aria-valuetext={[moment(current), ...values].join(", ")}
        onChange={(e) => setAt(Number(e.target.value))}
        onFocus={() => setAt((now) => now ?? count - 1)}
        onBlur={() => setAt(null)}
        className="absolute inset-0 m-0 size-full cursor-crosshair opacity-0"
      />
      {at !== null && (
        <>
          <span
            aria-hidden
            className="pointer-events-none absolute inset-y-0 w-px bg-ink"
            style={{ left: `${across(current)}%` }}
          />
          <div
            aria-hidden
            className="pointer-events-none absolute top-1 z-10 whitespace-nowrap rounded-md border border-line bg-surface px-2.5 py-1.5 text-sm shadow-popup"
            style={
              current > right / 2
                ? { right: `calc(${100 - across(current)}% + 8px)` }
                : { left: `calc(${across(current)}% + 8px)` }
            }
          >
            <div className="text-muted text-xs">{moment(current)}</div>
            {lines.map((l, n) => (
              <div key={l.name} className="flex items-center gap-1.5">
                {lines.length > 1 && <span className={clsx("h-0.5 w-3", looks[n]?.key)} />}
                <strong className="font-semibold">{read(l, current)}</strong>
                {lines.length > 1 && <span className="text-muted">{l.name}</span>}
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  );
  if (compact) return plot;
  return (
    <div>
      {lines.length > 1 && (
        <ul className="m-0 mb-3 flex list-none flex-wrap gap-x-5 p-0 text-sm">
          {lines.map((l, n) => (
            <li key={l.name} className="flex items-center gap-2">
              <span className={clsx(bars ? "size-2.5 rounded-sm" : "h-0.5 w-4", looks[n]?.key)} />
              {l.name}
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-2.5">
        <div aria-hidden className="relative w-16 flex-none text-right text-muted text-xs">
          {ticks.map((v) => (
            <span key={v} className="absolute right-0 -translate-y-1/2" style={{ top: `${y(v)}%` }}>
              {format(v)}
            </span>
          ))}
        </div>
        {plot}
      </div>
      <div aria-hidden className="mt-2 ml-18.5 flex justify-between gap-3 text-muted text-xs">
        <span>{moment(0)}</span>
        {count > 2 && <span className="max-sm:hidden">{moment(Math.round(right / 2))}</span>}
        <span>{moment(count - 1)}</span>
      </div>
    </div>
  );
}
