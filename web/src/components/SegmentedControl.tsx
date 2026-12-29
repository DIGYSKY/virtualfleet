import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import clsx from "clsx";
import { type ReactNode, useEffect, useRef } from "react";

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
  size?: "sm" | "md";
  className?: string;
};

/** One choice among a few, with immediate effect. Beyond five, use a SelectField. */
export function SegmentedControl<V extends string>({
  label,
  segments,
  value,
  onValueChange,
  look = "joined",
  size = "md",
  className,
}: SegmentedControlProps<V>) {
  const joined = look === "joined";
  const box = useRef<HTMLDivElement>(null);
  // On a phone, the choices are on a line that scrolls: the one that is made stays in sight.
  // biome-ignore lint/correctness/useExhaustiveDependencies: it moves when the choice does
  useEffect(() => {
    const line = box.current;
    const chosen = line?.querySelector<HTMLElement>("[data-pressed]");
    if (!line || !chosen || line.scrollWidth <= line.clientWidth) return;
    line.scrollLeft = chosen.offsetLeft - line.offsetLeft - (line.clientWidth - chosen.offsetWidth) / 2;
  }, [value]);
  return (
    <ToggleGroup
      ref={box}
      aria-label={label}
      value={[value]}
      onValueChange={(next) => next[0] && onValueChange(next[0] as V)}
      className={clsx(
        "flex",
        joined
          ? "w-fit max-w-full rounded-md border border-field bg-canvas p-0.5"
          : "flex-wrap gap-1.5 max-sm:-mx-4 max-sm:flex-nowrap max-sm:overflow-x-auto max-sm:px-4 max-sm:py-0.5 max-sm:*:flex-none",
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
            joined
              ? "min-h-8.5 min-w-0 rounded-sm max-sm:min-h-10 max-sm:whitespace-normal"
              : clsx(
                  size === "sm" ? "min-h-7.5" : "min-h-10",
                  "rounded-md border border-field bg-surface max-sm:min-h-11",
                ),
            s.icon ? "w-9" : size === "sm" ? "px-2.5" : joined ? "px-3.5 max-sm:px-2.5" : "px-3.5",
          )}
        >
          {s.icon ?? s.label}
          {s.count !== undefined && <span className="font-normal">{s.count}</span>}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}
