import clsx from "clsx";
import { ArrowDown, ArrowUp } from "lucide-react";
import { type CSSProperties, type ReactNode, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Checkbox } from "./Field";

export type Column<Row> = {
  id: string;
  header: string;
  cell: (row: Row) => ReactNode;
  align?: "start" | "end";
  width?: string;
  /** Makes the column sortable. */
  sortBy?: (row: Row) => string | number;
};

export type Selection = { keys: ReadonlySet<string>; onChange: (keys: Set<string>) => void };

/** Rows under a line of their own. They are sorted among themselves. */
export type Section<Row> = {
  key: string;
  /** Without a title, the rows have no line above them. */
  title?: string;
  note?: ReactNode;
  actions?: ReactNode;
  rows: readonly Row[];
};

export type TableProps<Row> = {
  /** Read by screen readers. */
  label: string;
  /** The first column names the row. */
  columns: readonly Column<Row>[];
  /** Either the rows, or the sections that hold them. */
  rows?: readonly Row[];
  sections?: readonly Section<Row>[];
  rowKey: (row: Row) => string;
  selection?: Selection;
  selectable?: (row: Row) => boolean;
  /** Below this width, the table scrolls inside its box. */
  minWidth?: number;
  /** Widths come from the columns alone, never from the content: several tables line up. */
  fixed?: boolean;
  dense?: boolean;
};

const box = "stacks overflow-x-auto focus-visible:-outline-offset-3";

/** Written on each element: a browser forgets what a table is once its rows are stacked. */
const as = {
  table: { role: "table" },
  rowgroup: { role: "rowgroup" },
  row: { role: "row" },
  columnheader: { role: "columnheader" },
  rowheader: { role: "rowheader" },
  cell: { role: "cell" },
} as const;

export function Table<Row>({
  label,
  columns,
  rows,
  sections = [{ key: "", rows: rows ?? [] }],
  rowKey,
  selection,
  selectable = () => true,
  minWidth = 720,
  fixed,
  dense,
}: TableProps<Row>) {
  const { t, locale } = useI18n();
  const [sort, setSort] = useState<{ id: string; down: boolean } | null>(null);

  const by = columns.find((c) => c.id === sort?.id)?.sortBy;
  const sorted = (list: readonly Row[]) =>
    by
      ? [...list].sort((a, b) => {
          const [x, y] = [by(a), by(b)];
          const order =
            typeof x === "number" && typeof y === "number"
              ? x - y
              : String(x).localeCompare(String(y), locale, { numeric: true });
          return sort?.down ? -order : order;
        })
      : list;

  const toggle = (keys: string[], on: boolean) => {
    const next = new Set(selection?.keys);
    for (const k of keys) on ? next.add(k) : next.delete(k);
    selection?.onChange(next);
  };

  /** Chooses all of the table, or all of a section. */
  const all = (name: string, list: readonly Row[]) => {
    const free = list.filter(selectable).map(rowKey);
    const chosen = free.filter((k) => selection?.keys.has(k)).length;
    return (
      <Checkbox
        aria-label={name}
        checked={chosen > 0 && chosen === free.length}
        indeterminate={chosen > 0 && chosen < free.length}
        disabled={!free.length}
        onCheckedChange={(on) => toggle(free, on)}
      />
    );
  };

  const cell = clsx("border-line border-t px-3 font-normal", dense ? "h-8" : "h-9 py-0.5");
  const above = "h-8 border-line border-t px-3 font-normal";
  const head = clsx("px-3 font-normal text-muted text-xs", dense ? "h-7" : "h-8");
  return (
    // biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard
    <section aria-label={label} tabIndex={0} className={box}>
      <table
        {...as.table}
        className={clsx(
          "w-full min-w-(--least) border-separate border-spacing-0 text-left",
          fixed && "table-fixed",
        )}
        style={{ "--least": `${minWidth}px` } as CSSProperties}
      >
        <thead {...as.rowgroup}>
          <tr {...as.row}>
            {selection && (
              <th {...as.columnheader} scope="col" className={clsx(head, "w-10")}>
                {all(
                  t.table.selectAll,
                  sections.flatMap((s) => s.rows),
                )}
              </th>
            )}
            {columns.map((c) => {
              const active = sort?.id === c.id;
              const Arrow = sort?.down ? ArrowDown : ArrowUp;
              return (
                <th
                  key={c.id}
                  {...as.columnheader}
                  scope="col"
                  style={{ width: c.width }}
                  aria-sort={active ? (sort.down ? "descending" : "ascending") : undefined}
                  className={clsx(head, c.align === "end" && "text-right")}
                >
                  {c.sortBy ? (
                    <button
                      type="button"
                      onClick={() => setSort({ id: c.id, down: active && !sort.down })}
                      className="inline-flex min-h-6 items-center gap-1 rounded-sm hover:text-ink"
                    >
                      {c.header}
                      {active && <Arrow aria-hidden size={13} />}
                    </button>
                  ) : (
                    c.header
                  )}
                </th>
              );
            })}
          </tr>
        </thead>
        {sections.map((section) => (
          <tbody key={section.key} {...as.rowgroup}>
            {section.title && (
              <tr {...as.row} className="bg-canvas">
                {selection && (
                  <td {...as.cell} className={above}>
                    {all(t.table.selectAllOf(section.title), section.rows)}
                  </td>
                )}
                <th {...as.rowheader} scope="rowgroup" colSpan={columns.length} className={above}>
                  <div className="flex items-center gap-x-3">
                    <h2 className="heading m-0 break-all text-base">{section.title}</h2>
                    {section.note && <span className="text-muted text-sm">{section.note}</span>}
                    {section.actions && <div className="ml-auto flex flex-none">{section.actions}</div>}
                  </div>
                </th>
              </tr>
            )}
            {sorted(section.rows).map((row) => {
              const key = rowKey(row);
              return (
                <tr key={key} {...as.row} data-spot={key} className="hover:bg-hover">
                  {selection && (
                    <td {...as.cell} className={cell}>
                      <Checkbox
                        aria-label={t.table.select(key)}
                        checked={selection.keys.has(key)}
                        disabled={!selectable(row)}
                        onCheckedChange={(on) => toggle([key], on)}
                      />
                    </td>
                  )}
                  {columns.map((c, i) => {
                    const Cell = i === 0 ? "th" : "td";
                    return (
                      <Cell
                        key={c.id}
                        {...(i === 0 ? as.rowheader : as.cell)}
                        scope={i === 0 ? "row" : undefined}
                        data-label={i > 0 && !c.id.startsWith("action") ? c.header : undefined}
                        className={clsx(cell, c.align === "end" && "text-right")}
                      >
                        {c.cell(row)}
                      </Cell>
                    );
                  })}
                </tr>
              );
            })}
          </tbody>
        ))}
      </table>
    </section>
  );
}
