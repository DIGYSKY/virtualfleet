import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { App, Entrypoint } from "@/api/client";
import { entrypointsQuery } from "@/api/queries";
import { CreateEntrypoint } from "@/app/CreateEntrypoint";
import { ChangeEntrypoint, DeleteEntrypoint } from "@/app/EntrypointDialogs";
import { EntrypointFix } from "@/app/EntrypointFix";
import {
  entrypointHref,
  healthOf,
  isPrivate,
  listening,
  needsAttention,
  webAddress,
} from "@/app/entrypoints";
import { Protection } from "@/app/Protection";
import { targetsOf } from "@/app/projects";
import { reachOf } from "@/app/Reach";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { EmptyState, Skeleton } from "@/components/Notice";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const note = "text-muted text-sm";

/** What leads to an app, from its own page. */
export function EntrypointsCard({ app }: { app: App }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(entrypointsQuery);
  // Each window keeps its content while it closes.
  const [open, setOpen] = useState<"change" | "delete">();
  const [chosen, setChosen] = useState<Entrypoint>();
  const targets = targetsOf(app);
  const rows = list.data?.items.filter((e) => targets.some((i) => i.name === e.target)) ?? [];
  const words = t.apps.entrypoints;
  const show = (what: "change" | "delete", e: Entrypoint) => {
    setChosen(e);
    setOpen(what);
  };
  const columns: Column<Entrypoint>[] = [
    {
      id: "name",
      header: t.traffic.name,
      cell: (e) => {
        const web = webAddress(e);
        return (
          <div className="py-1">
            <Link
              href={entrypointHref(e.name)}
              className="inline-block min-h-6 break-all font-medium font-mono text-ink text-sm underline-offset-3 hover:underline"
            >
              {e.name}
            </Link>
            <div>
              {web ? (
                <a
                  href={web.href}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-block min-h-6 break-words text-accent underline-offset-3 hover:underline"
                >
                  {web.shown}
                </a>
              ) : (
                <span className="break-words font-mono text-sm">{listening(e)}</span>
              )}
            </div>
            <div className={note}>
              {t.traffic.to}{" "}
              <span className="break-words font-mono">
                {e.target}:{e.target_port}
              </span>
            </div>
            {isPrivate(e) && <div className={note}>{t.traffic.access.private}</div>}
            <Protection e={e} className={note} />
          </div>
        );
      },
    },
    {
      id: "state",
      header: t.traffic.state,
      width: "31%",
      cell: (e) => {
        const health = healthOf(e, t, locale);
        return (
          <>
            <StateBadge state={health.look}>{health.text}</StateBadge>
            {health.why && <div className={`break-words ${note}`}>{health.why}</div>}
            {!needsAttention(health) && <div className={note}>{reachOf(e, t)?.title}</div>}
          </>
        );
      },
    },
    ...(app.preview
      ? []
      : [
          {
            id: "actions",
            header: t.storage.actions,
            align: "end" as const,
            width: "14rem",
            cell: (e: Entrypoint) => (
              <div className="flex flex-wrap justify-end gap-1.5 py-1">
                <EntrypointFix e={e} health={healthOf(e, t, locale)} />
                <Button
                  size="sm"
                  denied={denied("admin")}
                  aria-label={`${t.actions.change} ${e.name}`}
                  onClick={() => show("change", e)}
                >
                  {t.actions.change}
                </Button>
                <Button
                  size="sm"
                  className="text-danger!"
                  denied={denied("admin")}
                  aria-label={`${t.traffic.delete} ${e.name}`}
                  onClick={() => show("delete", e)}
                >
                  {t.traffic.delete}
                </Button>
              </div>
            ),
          },
        ]),
  ];
  // The one of the list follows what happens on the node.
  const current = rows.find((e) => e.name === chosen?.name) ?? chosen;
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.traffic.title}
        flush={rows.length > 0}
        actions={
          !app.preview &&
          targets.length > 0 && (
            <CreateEntrypoint key={targets[0]?.name} among={targets} variant="secondary" size="sm" />
          )
        }
      >
        {rows.length ? (
          <>
            <Table
              label={t.traffic.title}
              fixed
              minWidth={580}
              columns={columns}
              rows={rows}
              rowKey={(e) => e.name}
            />
            {app.preview && <p className={`m-0 px-5 py-3 ${note}`}>{words.preview}</p>}
          </>
        ) : list.isPending ? (
          <Skeleton lines={2} />
        ) : (
          !list.isError && (
            <EmptyState title={words.none}>{targets.length ? words.noneHint : words.noVersion}</EmptyState>
          )
        )}
      </Card>
      {current && (
        <>
          <ChangeEntrypoint
            key={current.name}
            e={current}
            among={targets}
            open={open === "change"}
            onOpenChange={(next) => setOpen(next ? "change" : undefined)}
          />
          <DeleteEntrypoint
            e={current}
            open={open === "delete"}
            onOpenChange={(next) => setOpen(next ? "delete" : undefined)}
          />
        </>
      )}
    </>
  );
}
