import clsx from "clsx";
import { ChevronRight } from "lucide-react";
import { type ReactNode, useId } from "react";

/** Sections one under the other, each with its summary: only what is worked on is open. */
export const Folds = ({ children }: { children: ReactNode }) => (
  <div className="min-w-0 divide-y divide-line overflow-hidden rounded-lg border border-line bg-surface">
    {children}
  </div>
);

export function Fold({
  title,
  summary,
  tone,
  mark,
  open,
  onOpenChange,
  children,
}: {
  title: string;
  /** What it holds now, in a few words. */
  summary: ReactNode;
  tone?: "warning" | "danger";
  /** What to notice while it is closed: changed, to correct. */
  mark?: ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section aria-labelledby={`${id}-title`}>
      <div className="relative flex min-h-11 flex-wrap items-center gap-x-3 py-2 pr-4 pl-10 hover:bg-hover">
        <ChevronRight
          aria-hidden
          size={16}
          className={clsx("absolute top-3.5 left-4 transition-transform", open && "rotate-90")}
        />
        <h2 id={`${id}-title`} className="m-0 w-44 flex-none font-semibold text-base">
          <button
            type="button"
            aria-expanded={open}
            aria-controls={`${id}-content`}
            aria-describedby={`${id}-summary`}
            onClick={() => onOpenChange(!open)}
            className="text-left after:absolute after:inset-0"
          >
            {title}
          </button>
        </h2>
        <span
          id={`${id}-summary`}
          className={clsx(
            "min-w-0 flex-1 basis-40 break-words",
            tone === "warning" ? "text-warning" : tone === "danger" ? "text-danger" : "text-muted",
          )}
        >
          {summary}
        </span>
        {mark}
      </div>
      {/* What is typed there stays while it is closed. */}
      <div id={`${id}-content`} hidden={!open} className="px-5 pt-2 pb-5 sm:pl-10">
        {children}
      </div>
    </section>
  );
}
