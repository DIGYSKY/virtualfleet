import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type BuildCache } from "@/api/client";
import { buildCacheQuery, loadQuery } from "@/api/queries";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { CheckboxField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatSize } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

/** What the builds left on the node and in the VMs of the projects, and how to clear it. */
export function BuildCacheCard() {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(buildCacheQuery);
  const [all, setAll] = useState(false);
  const clearing = useRemoval<BuildCache>({
    call: ({ project }) => ask(api.DELETE("/build-cache", { params: { query: { project, all } } })),
    done: () => t.buildCache.cleared,
    failed: () => t.buildCache.failed,
    refresh: [buildCacheQuery.queryKey, loadQuery.queryKey],
  });
  const place = (c: BuildCache) => (c.project ? t.buildCache.project(c.project) : t.buildCache.node);
  const columns: Column<BuildCache>[] = [
    { id: "where", header: t.buildCache.where, width: "40%", cell: place },
    {
      id: "size",
      header: t.buildCache.size,
      align: "end",
      cell: (c) => formatSize(c.size, locale),
    },
    {
      id: "own",
      header: t.buildCache.own,
      align: "end",
      cell: (c) => formatSize(c.own, locale),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (c) =>
        c.size > 0 && (
          <Button
            size="sm"
            className="text-danger!"
            denied={denied("admin")}
            aria-label={t.buildCache.clearOf(place(c))}
            onClick={() => {
              setAll(!c.own); // there is nothing else to clear
              clearing.ask(c);
            }}
          >
            {t.buildCache.clear}
          </Button>
        ),
    },
  ];
  const { target } = clearing;
  return (
    <Card title={t.buildCache.title} note={t.buildCache.note} flush>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {!!list.data?.warnings?.length && (
        <div className="px-5 pb-3">
          <Notice tone="warning" title={t.incomplete}>
            {list.data.warnings.join(" ")}
          </Notice>
        </div>
      )}
      {list.isPending && (
        <div className="px-5 pb-5">
          <Skeleton lines={2} />
        </div>
      )}
      {!!list.data?.items.length && (
        <Table
          label={t.buildCache.title}
          minWidth={560}
          columns={columns}
          rows={list.data.items}
          rowKey={(c) => c.project ?? ""}
        />
      )}
      <ConfirmDialog {...clearing.dialog} title={t.buildCache.clearTitle} action={t.buildCache.clear}>
        <p className="m-0">
          {t.buildCache.body(formatSize((all ? target?.size : target?.own) ?? 0, locale))}{" "}
          {t.buildCache.stays}
        </p>
        {!!target?.own && target.size > target.own && (
          <CheckboxField
            className="mt-3"
            label={t.buildCache.all}
            hint={t.buildCache.allHint}
            checked={all}
            onCheckedChange={setAll}
          />
        )}
        {!target?.own && <p className="m-0 mt-3">{t.buildCache.allHint}</p>}
      </ConfirmDialog>
    </Card>
  );
}
