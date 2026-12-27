import { Meter as BaseMeter } from "@base-ui/react/meter";
import clsx from "clsx";

export type MeterProps = {
  label: string;
  /** From 0 to 100. */
  value: number;
  /** What would be added, shown after the current value. */
  added?: number;
  /** Always shown: a gauge never speaks alone. */
  text: string;
  tone?: "normal" | "warning";
  mono?: boolean;
};

/** In a table cell, next to its text. */
export function MiniMeter({ label, value, text }: { label: string; value: number; text: string }) {
  return (
    <BaseMeter.Root
      aria-label={label}
      value={Math.min(100, value)}
      getAriaValueText={() => text}
      className="flex items-center gap-2"
    >
      <BaseMeter.Track className="h-1.5 min-w-4 flex-1 overflow-hidden rounded-sm bg-track">
        <span className="block h-full bg-gauge" style={{ width: `${Math.min(100, value)}%` }} />
      </BaseMeter.Track>
      <span aria-hidden className="w-10 flex-none text-right">
        {text}
      </span>
    </BaseMeter.Root>
  );
}

export function Meter({ label, value, added = 0, text, tone = "normal", mono }: MeterProps) {
  const total = Math.min(100, value + added);
  const width = (n: number) => ({ width: `${Math.max(0, Math.min(100, n))}%` });
  return (
    <BaseMeter.Root value={total} getAriaValueText={() => text} className="flex flex-col gap-1.5">
      <div className="flex flex-wrap justify-between gap-x-3">
        <BaseMeter.Label className={mono ? "font-mono text-sm" : undefined}>{label}</BaseMeter.Label>
        <span aria-hidden className={clsx("font-semibold", tone === "warning" && "text-warning")}>
          {text}
        </span>
      </div>
      <BaseMeter.Track className="flex h-4.5 overflow-hidden rounded-sm bg-track">
        <span
          style={width(value)}
          className={clsx(added ? "bg-gauge-other" : tone === "warning" ? "bg-gauge-warning" : "bg-gauge")}
        />
        {added > 0 && (
          <span
            style={width(total - value)}
            className={clsx(
              "border-surface border-l-2",
              tone === "warning" ? "bg-gauge-warning" : "bg-gauge",
            )}
          />
        )}
      </BaseMeter.Track>
    </BaseMeter.Root>
  );
}
