import { Meter as BaseMeter } from "@base-ui/react/meter";
import clsx from "clsx";

export type Part = { id: string; label: string; value: number; text: string; look: keyof typeof looks };

const looks = { used: "bg-gauge", free: "bg-gauge-warning", rest: "bg-gauge-other" };

/** A gauge made of parts, each named below with its size. */
export function PartsMeter({
  label,
  parts,
  capacity,
  text,
  warning,
}: {
  label: string;
  parts: readonly Part[];
  /** In the same unit as the parts. */
  capacity: number;
  text: string;
  warning?: boolean;
}) {
  const shown = parts.filter((p) => p.value > 0);
  const share = (n: number) => (capacity > 0 ? Math.min(100, (n / capacity) * 100) : 0);
  const total = shown.reduce((sum, p) => sum + p.value, 0);
  return (
    <div>
      <BaseMeter.Root value={share(total)} getAriaValueText={() => text} className="flex flex-col gap-1.5">
        <div className="flex flex-wrap justify-between gap-x-3">
          <BaseMeter.Label className="font-mono text-sm">{label}</BaseMeter.Label>
          <span aria-hidden className={clsx("font-semibold", warning && "text-warning")}>
            {text}
          </span>
        </div>
        <BaseMeter.Track className="flex h-4.5 overflow-hidden rounded-sm bg-track">
          {shown.map((p, i) => (
            <span
              key={p.id}
              style={{ width: `${share(p.value)}%` }}
              className={clsx("min-w-0.75", looks[p.look], i > 0 && "border-surface border-l-2")}
            />
          ))}
        </BaseMeter.Track>
      </BaseMeter.Root>
      <ul className="m-0 mt-2 flex list-none flex-wrap gap-x-4.5 gap-y-1 p-0 text-sm">
        {shown.map((p) => (
          <li key={p.id} className="flex items-center gap-1.5">
            <span aria-hidden className={clsx("size-2.5 flex-none rounded-xs", looks[p.look])} />
            {p.label} <strong className="font-semibold">{p.text}</strong>
          </li>
        ))}
      </ul>
    </div>
  );
}
