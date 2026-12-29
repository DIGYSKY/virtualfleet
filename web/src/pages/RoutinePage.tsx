import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "@tanstack/react-router";
import { useState } from "react";
import { ApiError, api, ask, type Execution, type Routine } from "@/api/client";
import { executionsQuery, nodeQuery, routineQuery, routinesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { useExecutionLog } from "@/app/logs";
import { RoutineActions } from "@/app/RoutineActions";
import { useRights } from "@/app/rights";
import { causeOf, executionLooks, hasLog, isGoing, reasonOf, timesOf } from "@/app/routines";
import { ScriptOutput } from "@/app/ScriptOutput";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { Breadcrumbs } from "@/components/Navigation";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDuration, formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { NotFoundPage } from "./NotFoundPage";

export function RoutinePage() {
  const { t } = useI18n();
  const { name } = useParams({ from: "/routines/$name" });
  const node = useQuery(nodeQuery);
  const found = useQuery(routineQuery(name));
  useTitle(name);

  if (found.error instanceof ApiError && found.error.code === "not_found") return <NotFoundPage />;
  return (
    <>
      <Breadcrumbs
        items={[
          { label: node.data?.name ?? t.nav.node, href: "/" },
          { label: t.routines.title, href: "/routines" },
          { label: name },
        ]}
      />
      {found.isError && <LoadFailure error={found.error} retry={found.refetch} />}
      {found.data ? <Details key={name} r={found.data} /> : found.isPending && <Skeleton lines={6} />}
    </>
  );
}

function Details({ r }: { r: Routine }) {
  const { t, locale } = useI18n();
  const { can } = useRights();
  const navigate = useNavigate();
  const starts = [timesOf(r, t), ...r.events.map((e) => t.routines.events[e])].filter(Boolean);
  const values = Object.entries(r.values ?? {});
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <span className="flex flex-wrap items-center gap-x-3">
            <h1 className="heading m-0 break-words text-2xl">{r.name}</h1>
            {r.paused && <Tag tone="warning">{t.routines.paused}</Tag>}
          </span>
          {r.description && <p className="m-0 mt-1 break-words text-muted">{r.description}</p>}
        </div>
        <div className="flex flex-wrap gap-2">
          <RoutineActions r={r} onRemoved={() => navigate({ to: "/routines" })} />
        </div>
      </header>
      {r.gone && <Notice tone="danger" title={t.routines.gone} />}
      <Executions name={r.name} />
      <Card title={t.routines.settings}>
        <Facts
          wide
          items={[
            {
              label: t.routines.when,
              value: (starts.length ? starts : [t.routines.byHand]).map((one) => (
                <span key={one} className="block">
                  {one}
                </span>
              )),
            },
            ...(r.about.length ? [{ label: t.routines.only, value: r.about.join(", ") }] : []),
            ...(r.alerts.length
              ? [{ label: t.routines.alerts, value: r.alerts.map((a) => t.channels.kinds[a]).join(", ") }]
              : []),
            ...(r.next_run_at && !r.paused
              ? [{ label: t.routines.next, value: formatMoment(r.next_run_at, locale) }]
              : []),
            {
              label: t.routines.where,
              value: r.gone ? (
                t.routines.goneInstance
              ) : r.instance ? (
                <Link
                  href={`/instances/${encodeURIComponent(r.instance)}`}
                  className="break-all font-mono text-sm underline-offset-3 hover:underline"
                >
                  {r.instance}
                </Link>
              ) : (
                t.routines.ownOf(r.image ?? "")
              ),
            },
            ...(r.instance || r.gone
              ? []
              : [{ label: t.routines.role, value: t.routines.roles[r.role ?? "none"] }]),
            { label: t.routines.timeout, value: `${r.timeout} ${t.routines.timeoutUnit}` },
            ...values.map(([label, value]) => ({
              label,
              value: <span className="break-all font-mono text-sm">{value || "–"}</span>,
            })),
          ]}
        />
      </Card>
      {can("admin") && r.text && (
        <Card title={t.routines.script}>
          <CodeBlock code={r.text} />
        </Card>
      )}
    </>
  );
}

function Executions({ name }: { name: string }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(executionsQuery(name));
  const items = list.data?.items ?? [];
  const [shown, setShown] = useState<number>();
  const [open, setOpen] = useState(false);
  const read = items.find((e) => e.number === shown);
  const cancel = async (e: Execution) => {
    try {
      const params = { path: { name, number: e.number } };
      await ask(api.POST("/routines/{name}/executions/{number}/cancel", { params }));
      toast.success(t.routines.canceled);
      client.invalidateQueries({ queryKey: routinesQuery.queryKey });
    } catch (error) {
      toast.failure(t.routines.cancelFailed, errorText(error));
    }
  };
  const columns: Column<Execution>[] = [
    {
      id: "when",
      header: t.routines.started,
      width: "20%",
      cell: (e) => (
        <>
          <span className="whitespace-nowrap">{formatMoment(e.started_at ?? e.created_at, locale)}</span>
          <span className="block text-muted text-sm">{t.routines.number(e.number)}</span>
        </>
      ),
    },
    {
      id: "cause",
      header: t.routines.cause,
      cell: (e) => <span className="break-words">{causeOf(e, t)}</span>,
    },
    {
      id: "result",
      header: t.routines.result,
      width: "30%",
      cell: (e) => (
        <>
          <StateBadge state={executionLooks[e.status]}>{t.routines.status[e.status]}</StateBadge>
          {reasonOf(e, t) && <span className="block break-words text-muted text-sm">{reasonOf(e, t)}</span>}
        </>
      ),
    },
    {
      id: "lasted",
      header: t.routines.lasted,
      width: "12%",
      cell: (e) => (e.started_at && e.finished_at ? formatDuration(e.started_at, e.finished_at) : "–"),
    },
    {
      id: "actions",
      header: t.routines.actions,
      width: "13rem",
      align: "end",
      cell: (e) => (
        <div className="flex flex-wrap justify-end gap-1.5 py-1">
          {isGoing(e) && (
            <Button
              size="sm"
              denied={denied("operator")}
              aria-label={t.routines.cancelOf(e.number)}
              onClick={() => cancel(e)}
            >
              {t.routines.cancel}
            </Button>
          )}
          <Button
            size="sm"
            disabled={!hasLog(e)}
            aria-label={t.routines.logOf(e.number)}
            onClick={() => {
              setShown(e.number);
              setOpen(true);
            }}
          >
            {t.routines.log}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.routines.history} note={t.routines.historyNote} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : items.length ? (
          <Table
            label={t.routines.history}
            columns={columns}
            rows={items}
            rowKey={(e) => String(e.number)}
            minWidth={820}
          />
        ) : (
          !list.isError && <EmptyState title={t.routines.historyEmpty} />
        )}
      </Card>
      <Dialog open={open} onOpenChange={setOpen} size="workspace" title={t.routines.logOf(shown ?? 0)}>
        {read && <ExecutionLog key={read.number} name={name} e={read} />}
      </Dialog>
    </>
  );
}

function ExecutionLog({ name, e }: { name: string; e: Execution }) {
  const { t } = useI18n();
  return (
    <ScriptOutput
      log={useExecutionLog(name, e.number)}
      label={t.routines.logOf(e.number)}
      ended={t.routines.status[e.status]}
      empty={t.routines.logEmpty}
    />
  );
}
