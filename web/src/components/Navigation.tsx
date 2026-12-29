import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import clsx from "clsx";
import { Fragment, type ReactNode } from "react";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

// On a phone, the tabs stay on one line that scrolls.
const list =
  "flex flex-wrap border-line border-b max-sm:flex-nowrap max-sm:overflow-x-auto max-sm:*:flex-none";
const tab =
  "-mb-px flex min-h-11 items-center border-transparent border-b-3 px-1.5 pt-0.75 text-ink no-underline hover:bg-hover";

export type NavTab = {
  label: string;
  href: string;
  current?: boolean;
  /** Something new behind this tab, in words. A dot shows it. */
  waiting?: string;
};

/** Tabs that change the address. Each one is a page that can be shared. */
export function NavTabs({ label, tabs }: { label: string; tabs: readonly NavTab[] }) {
  return (
    <nav aria-label={label} className={list}>
      {tabs.map((t) => (
        <Link
          key={t.href}
          href={t.href}
          aria-current={t.current ? "page" : undefined}
          className={clsx(tab, t.current && "border-b-accent! font-semibold text-accent!")}
        >
          {t.label}
          {t.waiting && (
            <>
              <span aria-hidden title={t.waiting} className="ml-1.5 size-2 rounded-full bg-accent" />
              <span className="sr-only">({t.waiting})</span>
            </>
          )}
        </Link>
      ))}
    </nav>
  );
}

export type Tab = { value: string; label: string; content: ReactNode };

/** Tabs inside one page, when the address does not need to change. */
export function Tabs({ label, tabs }: { label: string; tabs: readonly Tab[] }) {
  return (
    <BaseTabs.Root defaultValue={tabs[0]?.value} className="flex flex-col gap-4">
      <BaseTabs.List aria-label={label} className={list}>
        {tabs.map((t) => (
          <BaseTabs.Tab
            key={t.value}
            value={t.value}
            className={clsx(
              tab,
              "data-active:border-b-accent data-active:font-semibold data-active:text-accent",
            )}
          >
            {t.label}
          </BaseTabs.Tab>
        ))}
      </BaseTabs.List>
      {tabs.map((t) => (
        <BaseTabs.Panel key={t.value} value={t.value}>
          {t.content}
        </BaseTabs.Panel>
      ))}
    </BaseTabs.Root>
  );
}

export type Crumb = { label: string; href?: string };

export function Breadcrumbs({ items }: { items: readonly Crumb[] }) {
  const { t } = useI18n();
  return (
    // On a phone, the header holds the way back.
    <nav aria-label={t.breadcrumbs} className="max-sm:hidden">
      <ol className="m-0 flex list-none flex-wrap items-center gap-x-1.5 p-0 text-muted">
        {items.map((c, i) => (
          <Fragment key={c.label}>
            {i > 0 && <li aria-hidden>/</li>}
            <li>
              {c.href ? (
                <Link href={c.href} className="text-accent underline-offset-3 hover:underline">
                  {c.label}
                </Link>
              ) : (
                <span aria-current="page">{c.label}</span>
              )}
            </li>
          </Fragment>
        ))}
      </ol>
    </nav>
  );
}
