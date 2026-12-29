import { useLocation } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { useUpdateWaiting } from "@/app/rights";
import { NavTabs } from "@/components/Navigation";
import { useI18n } from "@/i18n/i18n";

/** The sections of the node, above each of its pages. */
export function NodeTabs() {
  const { t } = useI18n();
  const waiting = useUpdateWaiting() ? t.updates.waiting : undefined;
  const pathname = useLocation({ select: (l) => l.pathname });
  const tabs = [
    { label: t.nav.summary, href: "/" },
    { label: t.nav.instances, href: "/instances" },
    { label: t.groups.title, href: "/groups" },
    { label: t.projects.title, href: "/projects" },
    { label: t.catalog.title, href: "/catalog" },
    { label: t.traffic.tab, href: "/traffic" },
    { label: t.domains.title, href: "/domains" },
    { label: t.nav.storage, href: "/storage" },
    { label: t.backups.title, href: "/backups" },
    { label: t.routines.title, href: "/routines" },
    { label: t.nav.networks, href: "/networks" },
    { label: t.activity.tab, href: "/activity" },
    { label: t.settings.title, href: "/settings", waiting },
  ];
  const current = (href: string) => href === pathname || (href === "/settings" && pathname.startsWith(href));
  return (
    // On a phone, the bar at the bottom leads to the same pages.
    <div className="max-sm:hidden">
      <NavTabs label={t.nav.label} tabs={tabs.map((tab) => ({ ...tab, current: current(tab.href) }))} />
    </div>
  );
}

/** The pages of the settings. Accounts, tokens, secrets and scripts are for administrators. */
export function SettingsHeader() {
  const { t } = useI18n();
  const waiting = useUpdateWaiting() ? t.updates.waiting : undefined;
  const pathname = useLocation({ select: (l) => l.pathname });
  const tabs = [
    { label: t.accounts.general, href: "/settings" },
    { label: t.channels.title, href: "/settings/notifications" },
    { label: t.accounts.title, href: "/settings/accounts" },
    { label: t.tokens.title, href: "/settings/tokens" },
    { label: t.secrets.title, href: "/settings/secrets" },
    { label: t.library.title, href: "/settings/scripts" },
    { label: t.updates.title, href: "/settings/updates", waiting },
  ];
  return (
    <>
      <NodeTabs />
      <PageHeader title={t.settings.title} />
      <NavTabs
        label={t.accounts.sections}
        tabs={tabs.map((tab) => ({ ...tab, current: tab.href === pathname }))}
      />
    </>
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
