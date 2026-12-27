import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import clsx from "clsx";
import type { ReactNode } from "react";

export type Segment<V extends string> = {
  value: V;
  /** Always read. Shown too, unless there is an icon. */
  label: string;
  icon?: ReactNode;
  count?: number;
};

export type SegmentedControlProps<V extends string> = {
  label: string;
  segments: readonly Segment<V>[];
  value: V;
  onValueChange: (value: V) => void;
  /** `joined` for modes of one screen, `separate` for filters. */
  look?: "joined" | "separate";
  className?: string;
};

/** One choice among a few, with immediate effect. Beyond five, use a SelectField. */
export function SegmentedControl<V extends string>({
  label,
  segments,
  value,
  onValueChange,
  look = "joined",
  className,
}: SegmentedControlProps<V>) {
  const joined = look === "joined";
  return (
    <ToggleGroup
      aria-label={label}
      value={[value]}
      onValueChange={(next) => next[0] && onValueChange(next[0] as V)}
      className={clsx(
        "flex",
        joined ? "w-fit rounded-md border border-field bg-canvas p-0.5" : "flex-wrap gap-1.5",
        className,
      )}
    >
      {segments.map((s) => (
        <Toggle
          key={s.value}
          value={s.value}
          aria-label={s.icon ? s.label : undefined}
          title={s.icon ? s.label : undefined}
          className={clsx(
            "inline-flex items-center justify-center gap-1.5 whitespace-nowrap font-medium text-ink transition-colors hover:not-data-pressed:bg-hover data-pressed:bg-ink data-pressed:text-canvas",
            joined ? "min-h-8.5 rounded-sm" : "min-h-10 rounded-md border border-field bg-surface",
            s.icon ? "w-9" : "px-3.5",
          )}
        >
          {s.icon ?? s.label}
          {s.count !== undefined && <span className="font-normal">{s.count}</span>}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}
