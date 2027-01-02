import clsx from "clsx";
import { type ReactNode, useId } from "react";

export type CardProps = {
  title?: string;
  /** One line of context next to the title. */
  note?: ReactNode;
  actions?: ReactNode;
  /** `flush` lets a table or a chart touch the edges. */
  flush?: boolean;
  className?: string;
  children: ReactNode;
};

export function Card({ title, note, actions, flush, className, children }: CardProps) {
  const id = useId();
  return (
    <section
      aria-labelledby={title ? id : undefined}
      data-spot={title}
      className={clsx("min-w-0 overflow-hidden rounded-lg border border-line bg-surface", className)}
    >
      {(title || actions) && (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 px-5 pt-4 pb-2">
          <div className="flex flex-wrap items-baseline gap-x-3">
            <h2 id={id} className="heading m-0 text-lg">
              {title}
            </h2>
            {note && <span className="text-muted text-sm">{note}</span>}
          </div>
          {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
        </div>
      )}
      <div className={clsx(!flush && "px-5 pb-5", !flush && !title && "pt-5")}>{children}</div>
    </section>
  );
}

/** Settings and facts, one per line. */
export function Facts({
  items,
  wide,
}: {
  items: readonly { label: string; value: ReactNode }[];
  /** For labels of several words. */
  wide?: boolean;
}) {
  return (
    <dl className="m-0">
      {items.map((i) => (
        <div
          key={i.label}
          data-spot={i.label}
          className="flex flex-wrap gap-x-3.5 gap-y-0.5 border-line border-t py-2.25 first:border-t-0"
        >
          <dt className={clsx("flex-none text-muted", wide ? "w-44" : "w-32")}>{i.label}</dt>
          <dd className="m-0 min-w-0 flex-1 basis-40 break-words">{i.value}</dd>
        </div>
      ))}
    </dl>
  );
}
