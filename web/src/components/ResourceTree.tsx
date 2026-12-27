import clsx from "clsx";
import { ChevronDown, ChevronRight, Ellipsis } from "lucide-react";
import { type ReactElement, type ReactNode, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { IconButton } from "./Button";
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
  items: readonly TreeItem[];
  count?: number;
};

export type ResourceTreeProps = {
  root: { name: string; href: string; icon?: ReactNode };
  branches: readonly TreeBranch[];
  /** The address of the open page. */
  current?: string;
  /** The ids of what is folded at first. */
  defaultFolded?: readonly string[];
  onFold?: (folded: string[]) => void;
};

const line = "flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded-sm text-ink no-underline";
const selected = "bg-accent-soft";

/**
 * A list of links in nested lists, not an ARIA tree: Tab and the reading of
 * screen readers work as in any page, and each fold is a real button.
 */
export function ResourceTree({ root, branches, current, defaultFolded, onFold }: ResourceTreeProps) {
  const { t } = useI18n();
  const [folded, setFolded] = useState<ReadonlySet<string>>(new Set(defaultFolded));
  const fold = (id: string) => {
    const next = new Set(folded);
    if (!next.delete(id)) next.add(id);
    setFolded(next);
    onFold?.([...next]);
  };

  const link = (href: string) => ({
    href,
    "aria-current": href === current ? ("page" as const) : undefined,
    className: clsx(line, href === current && "font-semibold text-accent!"),
  });

  const foldButton = (id: string, name: string) => {
    const open = !folded.has(id);
    const Icon = open ? ChevronDown : ChevronRight;
    return (
      <IconButton
        size="sm"
        className="text-muted!"
        label={open ? t.tree.collapse(name) : t.tree.expand(name)}
        aria-expanded={open}
        onClick={() => fold(id)}
      >
        <Icon aria-hidden size={14} />
      </IconButton>
    );
  };

  const item = (i: TreeItem, id: string): ReactElement => {
    const row = (
      <div
        className={clsx("flex items-center rounded-sm pl-2 hover:bg-hover", i.href === current && selected)}
      >
        <Link {...link(i.href)}>
          {i.icon}
          <span className="min-w-0 flex-1 truncate font-mono text-xs">{i.name}</span>
          {i.kind && <span className="flex-none pr-2 font-normal text-muted text-xs">{i.kind}</span>}
        </Link>
        {!!i.children?.length && foldButton(id, i.name)}
        {!!i.actions?.length && (
          <Menu
            actions={i.actions}
            trigger={
              <IconButton size="sm" label={t.tree.actions(i.name)} className="text-muted!">
                <Ellipsis aria-hidden size={16} />
              </IconButton>
            }
          />
        )}
      </div>
    );
    return (
      <li key={i.id}>
        {i.actions?.length ? <ContextMenu actions={i.actions}>{row}</ContextMenu> : row}
        {!!i.children?.length && !folded.has(id) && (
          <ul className="m-0 ml-1.5 list-none border-line border-l p-0 pl-3">
            {i.children.map((c) => item(c, `${id}/${c.id}`))}
          </ul>
        )}
      </li>
    );
  };

  return (
    <nav aria-label={t.tree.label} className="flex flex-col gap-2 text-sm">
      <div className={clsx("rounded-sm px-2 hover:bg-hover", root.href === current && selected)}>
        <Link {...link(root.href)}>
          {root.icon}
          <span className="font-semibold">{root.name}</span>
        </Link>
      </div>
      {branches.map((b) => (
        <div key={b.id}>
          <div
            className={clsx(
              "flex items-center rounded-sm pr-2 hover:bg-hover",
              b.href === current && selected,
            )}
          >
            {foldButton(b.id, b.name)}
            <Link {...link(b.href)}>
              <span className="flex-1 font-semibold">{b.name}</span>
              <span className="font-normal text-muted">{b.count ?? b.items.length}</span>
            </Link>
          </div>
          {!folded.has(b.id) && (
            <ul className="m-0 list-none p-0 pl-6">{b.items.map((i) => item(i, `${b.id}/${i.id}`))}</ul>
          )}
        </div>
      ))}
    </nav>
  );
}
