import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import type { Routine } from "@/api/client";
import { routinesQuery } from "@/api/queries";
import { RoutineActions } from "@/app/RoutineActions";
import { RoutineDialog } from "@/app/RoutineDialog";
import { useRights } from "@/app/rights";
import { executionLooks, routineHref, timesOf } from "@/app/routines";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { EmptyState, Skeleton } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export function RoutinesPage() {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const navigate = useNavigate();
  const list = useQuery(routinesQuery);
  const items = list.data?.items ?? [];
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  useTitle(t.routines.title);
  const columns: Column<Routine>[] = [
    {
      id: "name",
      header: t.routines.name,
      width: "20%",
      sortBy: (r) => r.name,
      cell: (r) => (
        <>
          <span className="flex flex-wrap items-baseline gap-x-2">
            <Link
              href={routineHref(r.name)}
              className="break-all font-mono text-ink text-sm underline-offset-3 hover:underline"
            >
              {r.name}
            </Link>
            {r.paused && <Tag tone="warning">{t.routines.paused}</Tag>}
          </span>
          {r.description && <span className="block break-words text-muted text-sm">{r.description}</span>}
        </>
      ),
    },
    {
      id: "where",
      header: t.routines.where,
      width: "14%",
      sortBy: (r) => r.instance ?? "",
      cell: (r) =>
        r.gone ? (
          <span className="text-danger">{t.routines.goneInstance}</span>
        ) : r.instance ? (
          <span className="break-all font-mono text-sm">{r.instance}</span>
        ) : (
          t.routines.own
        ),
    },
    {
      id: "when",
      header: t.routines.when,
      cell: (r) => {
        const all = [timesOf(r, t), ...r.events.map((e) => t.routines.events[e])].filter(Boolean);
        return (
          <>
            {(all.length ? all : [t.routines.byHand]).map((one) => (
              <span key={one} className="block break-words">
                {one}
              </span>
            ))}
            {r.next_run_at && !r.paused && (
              <span className="block text-muted text-sm">
                {t.routines.nextAt(formatMoment(r.next_run_at, locale))}
              </span>
            )}
          </>
        );
      },
    },
    {
      id: "last",
      header: t.routines.last,
      width: "15%",
      sortBy: (r) => r.last?.created_at ?? "",
      cell: (r) =>
        r.last ? (
          <>
            <StateBadge state={executionLooks[r.last.status]}>{t.routines.status[r.last.status]}</StateBadge>
            <span className="block text-muted text-sm">{formatMoment(r.last.created_at, locale)}</span>
          </>
        ) : (
          <span className="text-muted">{t.routines.never}</span>
        ),
    },
    {
      id: "actions",
      header: t.routines.actions,
      width: "18rem",
      align: "end",
      cell: (r) => (
        <div className="flex flex-wrap justify-end gap-1.5 py-1">
          <RoutineActions r={r} size="sm" />
        </div>
      ),
    },
  ];
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.routines.title}>
        <Button
          variant="primary"
          denied={denied("admin")}
          onClick={() => {
            setRound(round + 1);
            setOpen(true);
          }}
        >
          {t.routines.add}
        </Button>
      </PageHeader>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.routines.title} note={t.routines.note} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : items.length ? (
          <Table
            label={t.routines.title}
            columns={columns}
            rows={items}
            rowKey={(r) => r.name}
            minWidth={920}
          />
        ) : (
          !list.isError && <EmptyState title={t.routines.empty}>{t.routines.emptyHint}</EmptyState>
        )}
      </Card>
      <RoutineDialog
        key={round}
        open={open}
        onOpenChange={setOpen}
        onSaved={(name) => navigate({ to: "/routines/$name", params: { name } })}
      />
    </>
  );
}
