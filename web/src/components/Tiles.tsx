import clsx from "clsx";
import type { ReactNode } from "react";

/** The few things to know first about what a page shows. */
export function Tiles({ label, children }: { label: string; children: ReactNode }) {
  return (
    <section
      aria-label={label}
      className="grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3 max-sm:grid-cols-2"
    >
      {children}
    </section>
  );
}

export function Tile({
  label,
  note,
  part,
  tone,
  children,
}: {
  label: string;
  note?: ReactNode;
  /** How full it is, from 0 to 1. The text says it too. */
  part?: number;
  tone?: "warning";
  children: ReactNode;
}) {
  return (
    <div className="min-w-0 rounded-lg border border-line bg-surface px-4 py-3 max-sm:px-3">
      <div className="text-muted text-sm">{label}</div>
      <div className="min-w-0 break-words font-semibold text-lg leading-snug sm:text-xl">{children}</div>
      {part !== undefined && (
        <div aria-hidden className="my-1 h-2 overflow-hidden rounded-sm bg-track">
          <div
            className={clsx("h-full", tone === "warning" ? "bg-gauge-warning" : "bg-gauge")}
            style={{ width: `${Math.min(100, part * 100)}%` }}
          />
        </div>
      )}
      {note && <div className="break-words text-muted text-sm">{note}</div>}
    </div>
  );
}
