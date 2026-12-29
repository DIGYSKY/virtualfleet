import { useQuery, useQueryClient } from "@tanstack/react-query";
import clsx from "clsx";
import { useRef } from "react";
import { type Alert, api, ask, type Instance } from "@/api/client";
import { alertsQuery, instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatDay } from "@/lib/format";
import { Link } from "@/lib/link";
import { useErrorText } from "./actions";
import { domainsHref } from "./domains";
import { entrypointHref } from "./entrypoints";
import { instanceHref, instanceKey } from "./instances";
import { appHref } from "./projects";
import { useRights } from "./rights";
import { routineHref } from "./routines";
import { driftText } from "./settingText";

/** The alerts, apart from those the person already knows about. */
export function useAlerts() {
  const { data } = useQuery(alertsQuery);
  const items = data?.items ?? [];
  return { loaded: !!data, fresh: items.filter((a) => !a.seen_at), seen: items.filter((a) => a.seen_at) };
}

/** Whether an instance has an alert that was not seen. */
export function useAttention() {
  const { fresh } = useAlerts();
  const keys = new Set(fresh.flatMap((a) => (a.instance && a.type ? `${a.type}/${a.instance}` : [])));
  return (i: Instance) => keys.has(instanceKey(i));
}

/** What an alert says, and where to look. */
export function useAlertText() {
  const { t, locale } = useI18n();
  const { data } = useQuery(instancesQuery);
  return (a: Alert) => {
    const name = a.instance ?? "";
    const since = formatAt(a.since, locale);
    const known = data?.items.find((i) => i.name === name && i.type === a.type);
    const instance = known ? instanceHref(known) : `/instances/${encodeURIComponent(name)}`;
    const danger =
      ["stopped", "health", "operation", "entrypoint", "firewall", "backup", "channel"].includes(a.kind) ||
      a.critical;
    const look = { tone: danger ? ("danger" as const) : ("warning" as const) };
    // Without a name, it is about the interface itself.
    const where = a.entrypoint
      ? { href: entrypointHref(a.entrypoint), action: t.alerts.seeEntrypoint }
      : { href: "/settings", action: t.alerts.settings };
    switch (a.kind) {
      case "stopped": {
        const at = formatAt(a.last_at ?? a.since, locale);
        const why =
          a.reason === "out_of_memory"
            ? t.alerts.outOfMemory
            : a.reason === "error"
              ? t.alerts.exitCode(a.exit_code ?? 0)
              : a.reason === "crash"
                ? t.alerts.crash
                : t.alerts.noReason;
        return {
          ...look,
          title: a.restarted ? t.alerts.restarted(name, at) : t.alerts.stopped(name, at),
          text: why,
          href: instance,
          action: t.alerts.understand,
        };
      }
      case "health":
        return {
          ...look,
          title: t.alerts.health(name),
          text: t.alerts.healthSince(since),
          href: instance,
          action: t.alerts.understand,
        };
      case "drift":
        return {
          ...look,
          title: t.alerts.drift(name),
          text: a.drift ? driftText(a.drift, t, locale) : "",
          href: instance,
          action: t.alerts.see,
        };
      case "operation":
        return {
          ...look,
          title: t.alerts.operation(a.action ? t.operation[a.action] : "", name),
          text: a.error ?? "",
          // A creation that failed leaves no instance.
          ...(known || !data
            ? { href: instance, action: t.alerts.see }
            : { href: "/activity", action: t.alerts.seeActivity }),
        };
      case "certificate": {
        const day = a.expires_at ? formatDay(a.expires_at, locale) : "";
        const entrypoint = a.entrypoint || t.access.itself;
        return {
          ...look,
          title: !day
            ? a.entrypoint
              ? t.alerts.noCertificate(entrypoint)
              : t.access.noCertificate
            : a.critical
              ? t.alerts.expired(entrypoint, day)
              : t.alerts.expires(entrypoint, day),
          text: a.error ?? t.traffic.replaceIt,
          ...where,
        };
      }
      case "entrypoint": {
        const entrypoint = a.entrypoint ?? "";
        return {
          ...look,
          title: !entrypoint
            ? t.access.closed
            : a.error
              ? t.alerts.closed(entrypoint)
              : t.alerts.unavailable(entrypoint),
          text: a.error ?? t.alerts.healthSince(since),
          ...where,
        };
      }
      case "subdomain": {
        const host = a.host ?? "";
        return {
          ...look,
          title: a.error ? t.subdomains.alertFailed(host) : t.subdomains.alertChanged(host),
          text: a.error ?? t.alerts.healthSince(since),
          href: domainsHref,
          action: t.subdomains.see,
        };
      }
      case "firewall":
        return {
          ...look,
          title: t.alerts.firewall,
          text: a.error ?? t.alerts.healthSince(since),
          href: "/instances?type=vm",
          action: t.alerts.seeInstances,
        };
      case "storage":
        return {
          ...look,
          title: t.alerts.storage(a.storage ?? "", a.percent ?? 0),
          text: t.alerts.above(a.threshold ?? 0, since),
          href: "/storage",
          action: t.alerts.seeStorage,
        };
      case "deployment":
        return {
          ...look,
          title: t.apps.alert(a.app ?? "", a.release ?? 0),
          text: t.apps.alertSince(since),
          href: appHref(a.app ?? "", a.release),
          action: t.alerts.seeApp,
        };
      case "script":
        return {
          ...look,
          title: t.library.alert(a.script ?? "", name),
          text: t.library.alertSince(since),
          href: instance,
          action: t.alerts.see,
        };
      case "routine":
        return {
          ...look,
          title: t.routines.alert(a.routine ?? ""),
          text: a.error ?? t.routines.alertSince(since),
          href: routineHref(a.routine ?? ""),
          action: t.routines.see,
        };
      case "version":
        return {
          ...look,
          title: t.apps.alertVersion(a.app ?? ""),
          text: t.apps.alertVersionSince(since),
          href: appHref(a.app ?? ""),
          action: t.alerts.seeApp,
        };
      case "suggestion":
        return {
          ...look,
          title: t.image.alert(a.app ?? ""),
          text: t.image.alertSince(since),
          href: appHref(a.app ?? ""),
          action: t.alerts.seeApp,
        };
      case "repository":
        return {
          ...look,
          title: t.apps.alertRepository(a.app ?? ""),
          text: t.apps.alertRepositorySince(since),
          href: appHref(a.app ?? ""),
          action: t.alerts.seeApp,
        };
      case "backup":
        return {
          ...look,
          title: a.instance
            ? t.backups.alert(a.type ? name : t.backups.state)
            : t.backups.alertSchedule(a.schedule ?? ""),
          text: a.error ?? "",
          href: a.instance ? `/backups?q=${encodeURIComponent(name)}` : "/backups?view=schedules",
          action: t.backups.see,
        };
      case "channel":
        return {
          ...look,
          title: t.channels.alert(a.channel ?? ""),
          text: a.error ?? "",
          href: "/settings/notifications",
          action: t.channels.see,
        };
      case "connections":
        return {
          ...look,
          title: t.databases.alert(a.app ?? "", a.used ?? 0, a.limit ?? 0),
          text: a.pooled ? t.databases.pooled : t.databases.pool,
          href: appHref(a.app ?? ""),
          action: t.alerts.seeApp,
        };
      case "memory":
        return {
          ...look,
          title: t.alerts.memory(a.percent ?? 0),
          text: t.alerts.above(a.threshold ?? 0, since),
          href: "/instances",
          action: t.alerts.seeInstances,
        };
    }
  };
}

/** Hides an alert, or shows it again. Tells whether it worked. */
export function useMarkAlert() {
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { t } = useI18n();
  return async (a: Alert, seen: boolean) => {
    const params = { path: { id: a.id } };
    try {
      await ask(
        seen ? api.PUT("/alerts/{id}/seen", { params }) : api.DELETE("/alerts/{id}/seen", { params }),
      );
      await client.invalidateQueries({ queryKey: alertsQuery.queryKey });
      return true;
    } catch (error) {
      toast.failure(t.alerts.failed, errorText(error));
      return false;
    }
  };
}

export function AlertList({ items, empty }: { items: readonly Alert[]; empty: string }) {
  const { t } = useI18n();
  const describe = useAlertText();
  const mark = useMarkAlert();
  const { denied } = useRights();
  const box = useRef<HTMLDivElement>(null);
  return (
    // The line that held the focus goes away: the list keeps it.
    <div ref={box} tabIndex={-1} className="outline-none">
      {items.length ? (
        <ul className="m-0 list-none p-0">
          {items.map((a) => {
            const { title, text, href, action, tone } = describe(a);
            const label = a.seen_at ? t.alerts.show : t.alerts.hide;
            return (
              <li
                key={a.id}
                className="flex flex-wrap items-center gap-x-3.5 gap-y-1.5 border-line border-t py-3 first:border-t-0"
              >
                <div className="min-w-0 flex-1 basis-62">
                  <strong
                    className={clsx(
                      "break-words font-semibold",
                      tone === "danger" ? "text-danger" : "text-warning",
                    )}
                  >
                    {title}
                  </strong>
                  <div className="break-words text-muted text-sm">{text}</div>
                </div>
                <Link
                  href={href}
                  aria-label={`${action} : ${title}`}
                  className="flex min-h-10 items-center font-semibold text-accent underline-offset-3 hover:underline"
                >
                  {action}
                </Link>
                <Button
                  denied={denied("operator")}
                  aria-label={`${label} : ${title}`}
                  onClick={async () => {
                    if (await mark(a, !a.seen_at)) box.current?.focus();
                  }}
                >
                  {label}
                </Button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="m-0 text-muted">{empty}</p>
      )}
    </div>
  );
}
