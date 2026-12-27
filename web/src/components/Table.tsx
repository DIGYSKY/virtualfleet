import clsx from "clsx";
import { ArrowDown, ArrowUp } from "lucide-react";
import { type ReactNode, useState } from "react";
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

export type TableProps<Row> = {
  /** Read by screen readers. */
  label: string;
  /** The first column names the row. */
  columns: readonly Column<Row>[];
  rows: readonly Row[];
  rowKey: (row: Row) => string;
  selection?: Selection;
  selectable?: (row: Row) => boolean;
  /** Below this width, the table scrolls inside its box. */
  minWidth?: number;
  /** Widths come from the columns alone, never from the content: several tables line up. */
  fixed?: boolean;
  dense?: boolean;
};

export function Table<Row>({
  label,
  columns,
  rows,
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
  const sorted = by
    ? [...rows].sort((a, b) => {
        const [x, y] = [by(a), by(b)];
        const order =
          typeof x === "number" && typeof y === "number"
            ? x - y
            : String(x).localeCompare(String(y), locale, { numeric: true });
        return sort?.down ? -order : order;
      })
    : rows;

  const free = rows.filter(selectable).map(rowKey);
  const chosen = free.filter((k) => selection?.keys.has(k)).length;
  const toggle = (keys: string[], on: boolean) => {
    const next = new Set(selection?.keys);
    for (const k of keys) on ? next.add(k) : next.delete(k);
    selection?.onChange(next);
  };

  const cell = clsx("border-line border-t px-3 font-normal", dense ? "h-8" : "h-10.5 py-1");
  const head = clsx("px-3 font-normal text-muted text-xs", dense ? "h-7" : "h-9.5");
  return (
    // biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard
    <section aria-label={label} tabIndex={0} className="overflow-x-auto focus-visible:-outline-offset-3">
      <table
        className={clsx("w-full border-separate border-spacing-0 text-left", fixed && "table-fixed")}
        style={{ minWidth }}
      >
        <thead>
          <tr>
            {selection && (
              <th scope="col" className={clsx(head, "w-10")}>
                <Checkbox
                  aria-label={t.table.selectAll}
                  checked={chosen > 0 && chosen === free.length}
                  indeterminate={chosen > 0 && chosen < free.length}
                  disabled={!free.length}
                  onCheckedChange={(on) => toggle(free, on)}
                />
              </th>
            )}
            {columns.map((c) => {
              const active = sort?.id === c.id;
              const Arrow = sort?.down ? ArrowDown : ArrowUp;
              return (
                <th
                  key={c.id}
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
        <tbody>
          {sorted.map((row) => {
            const key = rowKey(row);
            return (
              <tr key={key} className="hover:bg-hover">
                {selection && (
                  <td className={cell}>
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
                      scope={i === 0 ? "row" : undefined}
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
      </table>
    </section>
  );
}
