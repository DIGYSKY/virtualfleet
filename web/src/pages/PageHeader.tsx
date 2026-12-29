import { useLocation } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { useUpdateWaiting } from "@/app/rights";
import { sectionAt, sectionsOf } from "@/app/sections";
import { NavTabs } from "@/components/Navigation";
import { useI18n } from "@/i18n/i18n";

/** The pages of the open section, where the tree that lists them is folded away. */
export function SectionTabs() {
  const { t } = useI18n();
  const waiting = useUpdateWaiting() ? t.updates.waiting : undefined;
  const pathname = useLocation({ select: (l) => l.pathname });
  const section = sectionAt(sectionsOf(t), pathname);
  if (!section || section.pages.length < 2) return null;
  return (
    <div className="xl:hidden">
      <NavTabs
        label={t.nav.pages(section.label)}
        tabs={section.pages.map(({ href, label }) => ({
          href,
          label,
          current: href === pathname,
          waiting: href === "/settings/updates" ? waiting : undefined,
        }))}
      />
    </div>
  );
}

export function PageHeader({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <h1 className="heading m-0 text-2xl">{title}</h1>
      {children && <div className="flex flex-wrap gap-2">{children}</div>}
    </header>
  );
}
