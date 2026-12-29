import clsx from "clsx";
import { ChevronDown, ChevronRight, Ellipsis } from "lucide-react";
import { type KeyboardEvent, type ReactElement, type ReactNode, useId, useRef, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { IconButton } from "./Button";
import { SearchField } from "./Field";
import { ContextMenu, Menu, type MenuAction } from "./Menu";

export type TreeItem = {
  id: string;
  name: string;
  href: string;
  /** A StateIcon, or the icon of a pool or a network. */
  icon: ReactNode;
  /** Shown at the end of the line: « VM », « conteneur ». */
  kind?: string;
  /** None for a read-only item. */
  actions?: readonly MenuAction[];
  children?: readonly TreeItem[];
};

export type TreeBranch = {
  id: string;
  name: string;
  href: string;
  /** Shown when there is nothing to fold. */
  icon?: ReactNode;
  /** None for a page that lists nothing here. */
  items?: readonly TreeItem[];
  count?: number;
  /** Something new behind this page, in words. A dot shows it. */
  waiting?: string;
};

export type ResourceTreeProps = {
  /** What the tree is about: the name of the section. */
  label: string;
  branches: readonly TreeBranch[];
  /** The address of the open page. */
  current?: string;
  /** The ids of what is folded at first. */
  defaultFolded?: readonly string[];
  onFold?: (folded: string[]) => void;
};

/** Keeps the items whose name holds the words, with the way that leads to them. */
function matching(items: readonly TreeItem[], words: string): TreeItem[] {
  return items.flatMap((i) => {
    if (i.name.toLowerCase().includes(words)) return [i];
    const children = matching(i.children ?? [], words);
    return children.length ? [{ ...i, children }] : [];
  });
}

const line = "flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded-sm text-ink no-underline";
const selected = "bg-accent-soft";

/**
 * A list of links in nested lists, not an ARIA tree: the reading of screen readers works
 * as in any page, and each fold is a real button. The lines are one stop for Tab, then the
 * arrows go through them: up and down between lines, right to unfold or to reach the menu,
 * left to fold or to come back.
 */
export function ResourceTree({ label, branches, current, defaultFolded, onFold }: ResourceTreeProps) {
  const { t } = useI18n();
  const hint = useId();
  const lines = useRef<HTMLUListElement>(null);
  const [folded, setFolded] = useState<ReadonlySet<string>>(new Set(defaultFolded));
  const [text, setText] = useState("");
  const [last, setLast] = useState("");
  const words = text.trim().toLowerCase();
  // What was searched for shows, folded or not.
  const isOpen = (id: string) => !!words || !folded.has(id);
  const fold = (id: string) => {
    const next = new Set(folded);
    if (!next.delete(id)) next.add(id);
    setFolded(next);
    onFold?.([...next]);
  };

  const shown = words
    ? branches.flatMap((b) => {
        if (b.name.toLowerCase().includes(words)) return [b];
        const items = matching(b.items ?? [], words);
        return items.length ? [{ ...b, items }] : [];
      })
    : branches;

  // The line that Tab reaches: the last one used, else the open page, else the first.
  const rows: { id: string; href: string }[] = [];
  const add = (items: readonly TreeItem[], parent: string) => {
    for (const i of items) {
      const id = `${parent}/${i.id}`;
      rows.push({ id, href: i.href });
      if (i.children?.length && isOpen(id)) add(i.children, id);
    }
  };
  for (const b of shown) {
    rows.push({ id: b.id, href: b.href });
    if (b.items?.length && isOpen(b.id)) add(b.items, b.id);
  }
  const stop = (rows.find((r) => r.id === last) ?? rows.find((r) => r.href === current) ?? rows[0])?.id;

  const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
    if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const from = e.target as HTMLElement;
    const all = [...(lines.current?.querySelectorAll<HTMLElement>("[data-line]") ?? [])];
    const at = all.findIndex((x) => x.contains(from));
    const row = all[at];
    if (!row) return;
    const link = (x: HTMLElement | undefined) => x?.querySelector("a");
    const button = row.querySelector<HTMLElement>("[data-fold]");
    const open = button?.getAttribute("aria-expanded");
    const inside = from !== link(row);
    const go = (to: HTMLElement | null | undefined) => {
      e.preventDefault();
      to?.focus();
    };
    switch (e.key) {
      case "ArrowDown":
        return go(link(all[at + 1]));
      case "ArrowUp":
        return go(link(all[at - 1]));
      case "Home":
        return go(link(all[0]));
      case "End":
        return go(link(all.at(-1)));
      case "ArrowRight":
        if (open === "false") {
          e.preventDefault();
          button?.click();
          return;
        }
        return go(row.querySelector<HTMLElement>("[data-menu]"));
      case "ArrowLeft": {
        if (inside) return go(link(row));
        if (open === "true" && !words) {
          e.preventDefault();
          button?.click();
          return;
        }
        const parent = row.dataset.line?.replace(/\/[^/]*$/, "");
        return go(link(all.find((x) => x.dataset.line === parent)));
      }
    }
  };

  const link = (id: string, href: string) => ({
    href,
    "aria-current": href === current ? ("page" as const) : undefined,
    tabIndex: id === stop ? 0 : -1,
    className: clsx(
      line,
      "focus-visible:-outline-offset-3",
      href === current && "font-semibold text-accent!",
    ),
  });
  const row = (id: string, href: string) => ({
    "data-line": id,
    onFocus: () => setLast(id),
    className: clsx("flex items-center rounded-sm hover:bg-hover", href === current && selected),
  });

  const foldButton = (id: string, name: string) => {
    const open = isOpen(id);
    const Icon = open ? ChevronDown : ChevronRight;
    return (
      <IconButton
        size="sm"
        className="text-muted!"
        label={open ? t.tree.collapse(name) : t.tree.expand(name)}
        aria-expanded={open}
        data-fold=""
        tabIndex={-1}
        disabled={!!words}
        onClick={() => fold(id)}
      >
        <Icon aria-hidden size={14} />
      </IconButton>
    );
  };

  const item = (i: TreeItem, id: string): ReactElement => {
    const { className, ...rest } = row(id, i.href);
    const content = (
      <div {...rest} className={clsx(className, "pl-2")}>
        <Link {...link(id, i.href)}>
          {i.icon}
          <span className="min-w-0 flex-1 truncate font-mono text-xs">{i.name}</span>
          {i.kind && <span className="flex-none pr-2 font-normal text-muted text-xs">{i.kind}</span>}
        </Link>
        {!!i.children?.length && foldButton(id, i.name)}
        {!!i.actions?.length && (
          <Menu
            actions={i.actions}
            trigger={
              <IconButton
                size="sm"
                label={t.tree.actions(i.name)}
                data-menu=""
                tabIndex={-1}
                className="text-muted!"
              >
                <Ellipsis aria-hidden size={16} />
              </IconButton>
            }
          />
        )}
      </div>
    );
    return (
      <li key={i.id}>
        {i.actions?.length ? <ContextMenu actions={i.actions}>{content}</ContextMenu> : content}
        {!!i.children?.length && isOpen(id) && (
          <ul className="m-0 ml-1.5 list-none border-line border-l p-0 pl-3">
            {i.children.map((c) => item(c, `${id}/${c.id}`))}
          </ul>
        )}
      </li>
    );
  };

  return (
    <nav aria-label={label} className="flex flex-col gap-2 text-sm">
      {branches.some((b) => b.items?.length) && (
        <SearchField label={t.tree.filter} value={text} onValueChange={setText} />
      )}
      <p id={hint} hidden>
        {t.tree.keys}
      </p>
      <ul ref={lines} aria-describedby={hint} onKeyDown={onKeyDown} className="m-0 list-none p-0">
        {shown.map((b) => (
          <li key={b.id} className={b.items?.length ? "mt-1 first:mt-0" : undefined}>
            <div {...row(b.id, b.href)}>
              {b.items?.length ? (
                foldButton(b.id, b.name)
              ) : (
                <span className="flex size-8 flex-none items-center justify-center">{b.icon}</span>
              )}
              <Link {...link(b.id, b.href)}>
                <span className={clsx("min-w-0 flex-1 truncate", b.items?.length && "font-semibold")}>
                  {b.name}
                </span>
                {b.waiting && (
                  <>
                    <span aria-hidden title={b.waiting} className="mr-3 size-2 rounded-full bg-accent" />
                    <span className="sr-only">({b.waiting})</span>
                  </>
                )}
                {b.count !== undefined && <span className="pr-2.5 font-normal text-muted">{b.count}</span>}
              </Link>
            </div>
            {!!b.items?.length && isOpen(b.id) && (
              <ul className="m-0 list-none p-0 pl-6">{b.items.map((i) => item(i, `${b.id}/${i.id}`))}</ul>
            )}
          </li>
        ))}
      </ul>
      {!shown.length && <p className="m-0 px-2 text-muted">{t.tree.none}</p>}
    </nav>
  );
}
