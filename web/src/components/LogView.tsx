import clsx from "clsx";
import { ArrowDown } from "lucide-react";
import { memo, type ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { formatClock } from "@/lib/format";

export type ShownLine = { id: number; time?: string; source: "stdout" | "stderr"; text: string };

export type LogViewProps = {
  /** Read by screen readers. */
  label: string;
  lines: readonly ShownLine[];
  times?: boolean;
  /** Shown while there is no line. */
  empty: string;
  /** Marked wherever it is found. */
  find?: RegExp;
  /** The line to bring into view. */
  current?: number;
};

/** What was typed, wherever it is, in any case. */
export const toFind = (text: string) =>
  text ? new RegExp(text.replace(/[\\^$.*+?()[\]{}|/]/g, "\\$&"), "giu") : undefined;

function marked(text: string, find?: RegExp) {
  if (!find) return text;
  const parts: ReactNode[] = [];
  let from = 0;
  for (const { 0: found, index } of text.matchAll(find)) {
    parts.push(text.slice(from, index));
    parts.push(
      <mark key={index} className="rounded-xs bg-terminal-found text-terminal">
        {found}
      </mark>,
    );
    from = index + found.length;
  }
  return [...parts, text.slice(from)];
}

/** Drawn again only when it changes: there may be thousands. */
const Line = memo(function Line({
  line,
  times,
  find,
  current,
}: { line: ShownLine; current: boolean } & Pick<LogViewProps, "times" | "find">) {
  const { t, locale } = useI18n();
  const row = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (current) row.current?.scrollIntoView({ block: "center" });
  }, [current]);
  return (
    <div
      ref={row}
      aria-current={current || undefined}
      className={clsx(
        "flex gap-3 border-l-3 pr-3.5 pl-2.75",
        line.source === "stderr" ? "border-terminal-error" : "border-transparent",
        current && "bg-terminal-line",
      )}
    >
      {times && line.time && (
        <time dateTime={line.time} className="flex-none text-terminal-muted">
          {formatClock(line.time, locale)}
        </time>
      )}
      <span className="min-h-lh min-w-0 flex-1 whitespace-pre-wrap break-words">
        {line.source === "stderr" && <span className="sr-only">{t.logs.error} </span>}
        {marked(line.text, find)}
      </span>
    </div>
  );
});

/** Lines that keep coming. Dark in both themes, like every terminal. */
export function LogView({ label, lines, times, empty, find, current }: LogViewProps) {
  const { t } = useI18n();
  const box = useRef<HTMLElement>(null);
  const [atEnd, setAtEnd] = useState(true);

  const toEnd = () => box.current?.scrollTo({ top: box.current.scrollHeight });
  // biome-ignore lint/correctness/useExhaustiveDependencies: each new line moves the end
  useLayoutEffect(() => {
    if (atEnd) toEnd();
  }, [lines, times, atEnd]);

  return (
    <div className="relative">
      <section
        ref={box}
        aria-label={label}
        // biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard
        tabIndex={0}
        onScroll={({ currentTarget: b }) => setAtEnd(b.scrollHeight - b.scrollTop - b.clientHeight < 24)}
        // The latest lines stay above the tasks, on a laptop too.
        className="h-[calc(100dvh-31rem)] min-h-60 overflow-auto rounded-md border border-terminal-line bg-terminal py-2.5 font-mono text-terminal-ink text-xs leading-relaxed"
      >
        {lines.length === 0 && <p className="m-0 px-3.5 text-terminal-muted">{empty}</p>}
        {lines.map((line) => (
          <Line key={line.id} line={line} times={times} find={find} current={line.id === current} />
        ))}
      </section>
      {!atEnd && (
        <button
          type="button"
          onClick={toEnd}
          className="absolute right-5 bottom-4 inline-flex min-h-9 items-center gap-1.5 rounded-md border border-terminal-muted bg-terminal px-3 font-semibold text-sm text-terminal-ink focus-visible:outline-terminal-ink"
        >
          <ArrowDown aria-hidden size={15} />
          {t.logs.toEnd}
        </button>
      )}
    </div>
  );
}
