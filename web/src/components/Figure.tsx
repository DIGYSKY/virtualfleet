import clsx from "clsx";
import type { ReactNode } from "react";

/** Key figures side by side, as many as fit. */
export function FigureRow({
  label,
  bare,
  children,
}: {
  label?: string;
  /** Inside another box. */
  bare?: boolean;
  children: ReactNode;
}) {
  const look = clsx(
    "grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(11rem,100%),1fr))] overflow-hidden",
    !bare && "rounded-lg border border-line bg-surface",
  );
  if (bare) return <div className={look}>{children}</div>;
  return (
    <section aria-label={label} className={look}>
      {children}
    </section>
  );
}

export type FigureProps = {
  label: string;
  /** « 12 % »: the unit is smaller than the number. */
  value: string;
  /** Its own, for a value that is only a number. */
  unit?: string;
  note?: ReactNode;
  /** Its past. */
  children?: ReactNode;
};

/** A key figure, over its past when there is one. */
export function Figure({ label, value, unit, note, children }: FigureProps) {
  const [, number = value, end = ""] =
    unit === undefined ? (/^(.*)\s(\S+)$/.exec(value) ?? []) : ["", value, unit];
  return (
    <div className="flex min-w-0 flex-col shadow-[1px_1px_0_var(--line)]">
      <div className="px-5 pt-4.5 pb-2 max-sm:px-4 max-sm:pt-3.5">
        <h2 className="m-0 font-semibold text-base">{label}</h2>
        <div className="heading whitespace-nowrap text-2xl sm:text-4xl">
          {number}
          {end && <span className="text-xl"> {end}</span>}
        </div>
        <div className="text-muted text-sm">{note}</div>
      </div>
      {children && <div className="mt-auto">{children}</div>}
    </div>
  );
}
