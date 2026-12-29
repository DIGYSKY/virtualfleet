import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleUserRound, Languages, LogOut, type LucideIcon, SunMoon } from "lucide-react";
import type { ReactNode } from "react";
import { api, ask } from "@/api/client";
import {
  domainsQuery,
  entrypointsQuery,
  groupsQuery,
  networksQuery,
  projectsQuery,
  sessionQuery,
} from "@/api/queries";
import { useAlertCounts } from "@/app/alerts";
import { useLocale } from "@/app/locale";
import { actorName, useRights, useUpdateWaiting } from "@/app/rights";
import { sectionsOf } from "@/app/sections";
import { useTitle } from "@/app/title";
import { Card } from "@/components/Card";
import { ThemeSwitch } from "@/components/ThemeSwitch";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { PageHeader } from "./PageHeader";

const line =
  "flex min-h-12 w-full items-center gap-3 border-line border-t px-4 text-left text-ink no-underline hover:bg-hover focus-visible:-outline-offset-3";

/** On a phone, all that the bar at the bottom does not hold. */
export function MorePage() {
  const { t } = useI18n();
  const { locale, choose } = useLocale();
  const client = useQueryClient();
  const { session } = useRights();
  const waiting = useUpdateWaiting();
  const alerts = useAlertCounts();
  const counts: Record<string, number | undefined> = {
    "/groups": useQuery(groupsQuery).data?.items.length,
    "/projects": useQuery(projectsQuery).data?.items.length,
    "/traffic": useQuery(entrypointsQuery).data?.items.length,
    "/domains": useQuery(domainsQuery).data?.items.length,
    "/networks": useQuery(networksQuery).data?.items.length,
  };
  useTitle(t.nav.more);
  const other = locale === "fr" ? "en" : "fr";
  const logout = async () => {
    await ask(api.DELETE("/session")).catch(() => undefined);
    client.setQueryData(sessionQuery.queryKey, null);
  };

  const page = (href: string, label: string, Icon: LucideIcon, note?: ReactNode) => (
    <li key={href}>
      <Link href={href} className={line}>
        <Icon aria-hidden size={18} className="flex-none" />
        <span className="flex-1">{label}</span>
        {note !== undefined && <span className="text-muted text-sm">{note}</span>}
      </Link>
    </li>
  );
  // The bar already leads to the home page, the instances and the alerts.
  const inBar = ["/instances", "/alerts"];
  return (
    <>
      <PageHeader title={t.nav.more} />
      {sectionsOf(t)
        .filter((s) => s.id !== "home" && s.id !== "settings")
        .map((s) => {
          const own = s.id === "instances" ? 0 : (alerts.get(s.id) ?? 0);
          return (
            <Card key={s.id} flush title={s.label} note={own ? t.nav.alerts(own) : undefined}>
              <ul className="m-0 list-none p-0">
                {s.pages
                  .filter((p) => !inBar.includes(p.href))
                  .map((p) => page(p.href, p.label, p.icon, counts[p.href]))}
              </ul>
            </Card>
          );
        })}
      <Card flush title={t.settings.title}>
        <ul className="m-0 list-none p-0">
          {sectionsOf(t)
            .find((s) => s.id === "settings")
            ?.pages.map((p) =>
              page(
                p.href,
                p.label,
                p.icon,
                p.href === "/settings/updates" && waiting ? t.updates.waiting : undefined,
              ),
            )}
        </ul>
      </Card>
      <Card flush title={t.account.title}>
        <ul className="m-0 list-none p-0">
          {page("/account", t.account.title, CircleUserRound, session && actorName(session.actor, t))}
          <li className={line}>
            <SunMoon aria-hidden size={18} className="flex-none" />
            <span className="flex-1">{t.theme.label}</span>
            <ThemeSwitch />
          </li>
          <li>
            <button type="button" className={line} onClick={() => choose(other)}>
              <Languages aria-hidden size={18} />
              {t.language[other]}
            </button>
          </li>
          <li>
            <button type="button" className={line} onClick={logout}>
              <LogOut aria-hidden size={18} />
              {t.login.logout}
            </button>
          </li>
        </ul>
      </Card>
    </>
  );
}
