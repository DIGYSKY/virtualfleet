import { useQuery } from "@tanstack/react-query";
import type { App } from "@/api/client";
import { entrypointsQuery } from "@/api/queries";
import { ReleaseBadge, useDeployments } from "@/app/deployments";
import { appHref, isOver } from "@/app/projects";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";

/** The addresses that lead to an app. */
export function useAddresses() {
  const { data } = useQuery(entrypointsQuery);
  return (a: App) =>
    (data?.items ?? [])
      .filter((e) => a.instance && e.target === a.instance && e.host && e.protocol !== "tcp")
      .map((e) => {
        const usual = e.port === (e.protocol === "https" ? 443 : 80);
        const shown = `${e.host}${usual ? "" : `:${e.port}`}`;
        return { shown, href: `${e.protocol}://${shown}` };
      });
}

const external = "break-all text-accent underline-offset-3 hover:underline";

export function Addresses({ app }: { app: App }) {
  const { t } = useI18n();
  const own = app.preview?.address;
  const addresses = useAddresses()(app);
  const list = own ? [{ shown: own.replace("https://", ""), href: own }] : addresses;
  if (!list.length)
    return <span className="text-muted">{app.domain ? t.apps.later(app.domain) : t.apps.noAddress}</span>;
  return (
    <span className="flex flex-col items-start">
      {list.map(({ shown, href }) => (
        <a key={href} href={href} target="_blank" rel="noreferrer" className={external}>
          {shown}
        </a>
      ))}
    </span>
  );
}

/** The apps of a project, one per repository. */
export function AppsTable({ label, apps }: { label: string; apps: readonly App[] }) {
  const { t, locale } = useI18n();
  const columns: Column<App>[] = [
    {
      id: "name",
      header: t.apps.app,
      width: "24%",
      sortBy: (a) => a.name,
      cell: (a) => (
        <Link
          href={appHref(a.name)}
          className="break-words font-semibold text-accent underline-offset-3 hover:underline"
        >
          {a.name}
        </Link>
      ),
    },
    {
      id: "state",
      header: t.apps.instance,
      width: "16%",
      sortBy: (a) => a.state ?? "",
      cell: (a) =>
        a.state ? <StateBadge state={a.state} /> : <span className="text-muted">{t.apps.noVersion}</span>,
    },
    {
      id: "version",
      header: t.apps.number,
      cell: (a) => {
        const last = a.latest ?? a.live;
        if (!last) return <span className="text-muted">–</span>;
        return (
          <span className="flex flex-wrap items-baseline gap-x-2">
            <span>{last.number}</span>
            <ReleaseBadge status={last.status} />
            {isOver(last.status) && last.finished_at && (
              <span className="text-muted text-sm">{formatMoment(last.finished_at, locale)}</span>
            )}
          </span>
        );
      },
    },
    { id: "address", header: t.apps.address, width: "24%", cell: (a) => <Addresses app={a} /> },
    { id: "deploy", header: t.storage.actions, align: "end", width: "8rem", cell: (a) => <Deploy app={a} /> },
  ];
  return <Table label={label} columns={columns} rows={apps} rowKey={(a) => a.name} />;
}

function Deploy({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const { busy, deploy } = useDeployments(app);
  return (
    <Button
      size="sm"
      aria-label={`${t.apps.deploy} ${app.name}`}
      busy={!!busy}
      denied={denied("operator")}
      onClick={() => deploy()}
    >
      {t.apps.deploy}
    </Button>
  );
}
