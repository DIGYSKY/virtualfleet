import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import type { Entrypoint } from "@/api/client";
import { entrypointsQuery, instancesQuery } from "@/api/queries";
import { useAct } from "@/app/actions";
import { CreateEntrypoint } from "@/app/CreateEntrypoint";
import {
  available,
  entrypointHref,
  errorShare,
  type Health,
  healthOf,
  isWeb,
  listening,
  needsAttention,
} from "@/app/entrypoints";
import { reachOf } from "@/app/Reach";
import { useRenew } from "@/app/renew";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { SearchField } from "@/components/Field";
import { Figure, FigureRow } from "@/components/Figure";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatNumber, formatPercent, formatRate } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { NodeTabs, PageHeader } from "./PageHeader";

const shows = ["all", "attention", "web", "tcp"] as const;
type Show = (typeof shows)[number];

export type TrafficSearch = { show?: Show; q?: string };

export function readTrafficSearch(search: Record<string, unknown>): TrafficSearch {
  const show = shows.find((s) => s === search.show && s !== "all");
  return { ...(show && { show }), ...(!!search.q && { q: String(search.q) }) };
}

type Row = { e: Entrypoint; health: Health };

export function TrafficPage() {
  const { t } = useI18n();
  useTitle(t.traffic.title);
  return (
    <>
      <NodeTabs />
      <PageHeader title={t.traffic.title}>
        <CreateEntrypoint />
      </PageHeader>
      <EntrypointsView />
    </>
  );
}

function EntrypointsView() {
  const { t, locale } = useI18n();
  const search = useSearch({ from: "/traffic" });
  const navigate = useNavigate({ from: "/traffic" });
  const list = useQuery(entrypointsQuery);

  const { show = "all", q = "" } = search;
  const change = (next: TrafficSearch, replace = false) =>
    navigate({ search: readTrafficSearch({ ...search, ...next }), replace });

  const rows = (list.data?.items ?? []).map((e): Row => ({ e, health: healthOf(e, t, locale) }));
  const tests: Record<Show, (r: Row) => boolean> = {
    all: () => true,
    attention: (r) => needsAttention(r.health),
    web: (r) => isWeb(r.e),
    tcp: (r) => !isWeb(r.e),
  };
  const words = q.trim().toLowerCase();
  const visible = rows
    .filter(tests[show])
    .filter(({ e }) => `${e.name} ${listening(e)} ${e.target}`.toLowerCase().includes(words))
    .sort((a, b) => Number(needsAttention(b.health)) - Number(needsAttention(a.health)));
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {!!list.data?.warnings?.length && (
        <Notice tone="warning" title={t.incomplete}>
          {list.data.warnings.join(" ")}
        </Notice>
      )}
      {list.data?.busy_ports.map((p) => (
        <Notice key={p.port} tone="warning" title={t.traffic.busyPort(p.port, p.holder)}>
          {t.traffic.busyPortHint}
        </Notice>
      ))}
      {list.isPending ? (
        <Card>
          <Skeleton lines={6} />
        </Card>
      ) : !rows.length ? (
        !list.isError && (
          <Card>
            <EmptyState title={t.traffic.empty}>{t.traffic.emptyHint}</EmptyState>
          </Card>
        )
      ) : (
        <>
          <Totals items={rows.map((r) => r.e)} />
          <div className="flex flex-wrap items-center gap-2">
            <SearchField
              className="flex-1 basis-56"
              label={t.traffic.search}
              value={q}
              onValueChange={(next) => change({ q: next }, true)}
            />
            <SegmentedControl
              look="separate"
              label={t.traffic.filters}
              value={show}
              onValueChange={(next) => change({ show: next })}
              segments={shows.map((s) => ({
                value: s,
                label: t.traffic[s],
                count: rows.filter(tests[s]).length,
              }))}
            />
          </div>
          {visible.length ? (
            <Card flush>
              <EntrypointTable rows={visible} />
            </Card>
          ) : (
            <Card>
              <EmptyState
                title={t.traffic.noMatch}
                action={<Button onClick={() => change({ q: "", show: "all" })}>{t.traffic.clear}</Button>}
              >
                {t.traffic.noMatchHint}
              </EmptyState>
            </Card>
          )}
        </>
      )}
    </>
  );
}

function Totals({ items }: { items: Entrypoint[] }) {
  const { t, locale } = useI18n();
  const web = items.filter(isWeb);
  const total = (list: Entrypoint[], key: "requests" | "errors" | "active") =>
    list.reduce((sum, e) => sum + e.traffic[key], 0);
  const busiest = [...web].sort((a, b) => b.traffic.requests - a.traffic.requests)[0];
  const requests = total(web, "requests");
  const rate = (n: number) => t.traffic.perSecond(formatRate(n, locale));
  return (
    <FigureRow label={t.measures.title}>
      <Figure
        label={t.traffic.requests}
        value={formatRate(requests, locale)}
        unit="/s"
        note={
          web.length > 1 && busiest && busiest.traffic.requests > 0
            ? t.traffic.mostly(busiest.name, rate(busiest.traffic.requests))
            : undefined
        }
      />
      <Figure
        label={t.traffic.errors}
        value={formatPercent(errorShare({ requests, errors: total(web, "errors") }), locale)}
        note={t.traffic.ofWeb}
      />
      <Figure
        label={t.traffic.active}
        value={formatNumber(total(items, "active"), locale)}
        unit=""
        note={t.traffic.activeHint}
      />
    </FigureRow>
  );
}

function EntrypointTable({ rows }: { rows: Row[] }) {
  const { t, locale } = useI18n();
  const act = useAct();
  const { renew, renewing } = useRenew();
  const { denied } = useRights();
  const { data: instances } = useQuery(instancesQuery);

  const button = ({ e, health }: Row) => {
    const target = instances?.items.find((i) => i.name === e.target && i.ownership === "managed");
    if (health.fix === "renew") {
      return (
        <Button
          size="sm"
          className="min-w-24"
          busy={renewing === e.name}
          denied={denied("admin")}
          aria-label={`${t.traffic.renew} ${e.name}`}
          onClick={() => renew(e.name)}
        >
          {t.traffic.renew}
        </Button>
      );
    }
    if (health.fix === "start" && target) {
      return (
        <Button
          size="sm"
          className="min-w-24"
          denied={denied("operator")}
          aria-label={`${t.actions.start} ${e.target}`}
          onClick={() => act(target, "start")}
        >
          {t.actions.start}
        </Button>
      );
    }
    return (
      <Link
        href={entrypointHref(e.name)}
        aria-label={`${t.traffic.see} ${e.name}`}
        className={buttonClass("secondary", "sm", "min-w-24")}
      >
        {t.traffic.see}
      </Link>
    );
  };
  const note = "text-muted text-sm";
  const columns: Column<Row>[] = [
    {
      id: "name",
      header: t.traffic.name,
      width: "15%",
      sortBy: ({ e }) => e.name,
      cell: ({ e }) => (
        <Link
          href={entrypointHref(e.name)}
          className="line-clamp-2 break-all font-medium font-mono text-ink text-sm underline-offset-3 hover:underline"
        >
          {e.name}
        </Link>
      ),
    },
    {
      id: "listen",
      header: t.traffic.listen,
      width: "21%",
      sortBy: ({ e }) => listening(e),
      cell: ({ e }) => (
        <>
          <div className="break-all font-mono text-sm">{listening(e)}</div>
          <div className={note}>{t.traffic.protocols[e.protocol]}</div>
        </>
      ),
    },
    {
      id: "target",
      header: t.traffic.target,
      width: "18%",
      sortBy: ({ e }) => e.target,
      cell: ({ e }) => (
        <>
          <div className="break-all font-mono text-sm">{e.target}</div>
          <div className={note}>{t.traffic.healthy(available(e), e.instances.length)}</div>
        </>
      ),
    },
    {
      id: "state",
      header: t.traffic.state,
      sortBy: ({ health }) => health.text,
      cell: ({ e, health }) => (
        <>
          <StateBadge state={health.look}>{health.text}</StateBadge>
          {health.why && <div className={`break-words ${note}`}>{health.why}</div>}
          {!needsAttention(health) && <div className={note}>{reachOf(e, t)?.title}</div>}
        </>
      ),
    },
    {
      id: "load",
      header: t.traffic.load,
      width: "8rem",
      sortBy: ({ e }) => (isWeb(e) ? e.traffic.requests : e.traffic.active),
      cell: ({ e }) =>
        isWeb(e)
          ? t.traffic.perSecond(formatRate(e.traffic.requests, locale))
          : t.traffic.openConnections(e.traffic.active),
    },
    { id: "action", header: t.traffic.action, width: "8rem", align: "end", cell: button },
  ];
  return (
    <Table
      label={t.traffic.title}
      fixed
      minWidth={960}
      columns={columns}
      rows={rows}
      rowKey={({ e }) => e.name}
    />
  );
}
