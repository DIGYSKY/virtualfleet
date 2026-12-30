import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { api, ask, type BuildCache } from "@/api/client";
import { buildCacheQuery, loadQuery, settingsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { CheckboxField, SelectField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatSize } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

/** What the builds left on the node and in the VMs of the projects, and how to clear it. */
export function BuildCacheCard() {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(buildCacheQuery);
  const [all, setAll] = useState(false);
  const going = useRef(false); // docker goes on after the answer
  const clearing = useRemoval<BuildCache>({
    call: async ({ project }) => {
      const answer = api.DELETE("/build-cache", { params: { query: { project, all } } });
      await ask(answer);
      going.current = (await answer).response.status === 202;
    },
    done: () => (going.current ? t.buildCache.going : t.buildCache.cleared),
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
      {list.data && <Limit saved={list.data.limit} />}
      <ConfirmDialog {...clearing.dialog} title={t.buildCache.clearTitle} action={t.buildCache.clear}>
        <p className="m-0">
          {t.buildCache.body(formatSize((all ? target?.size : target?.own) ?? 0, locale))}{" "}
          {t.buildCache.stays}
        </p>
        {target?.discard && (
          <div className="mt-3">
            <Notice tone="warning" title={t.buildCache.discardTitle}>
              {t.buildCache.discard}
            </Notice>
          </div>
        )}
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

const GiB = 1024 ** 3;
const sizes = [5, 10, 20, 50, 100];

/** The room that the cache of VirtualFleet may take before the oldest steps are deleted. */
function Limit({ saved }: { saved: number }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [chosen, setChosen] = useState<number>();
  const [saving, setSaving] = useState(false);
  const value = chosen ?? saved;
  // The one that was given on the command line stays in the list.
  const options = [...new Set([...sizes.map((n) => n * GiB), ...(saved ? [saved] : [])])]
    .sort((a, b) => a - b)
    .map((bytes) => ({ value: String(bytes), label: formatSize(bytes, locale) }));
  const save = async () => {
    setSaving(true);
    try {
      await ask(api.PATCH("/settings", { body: { build_cache_limit: value } }));
      await Promise.all(
        [buildCacheQuery, settingsQuery].map((q) => client.invalidateQueries({ queryKey: q.queryKey })),
      );
      setChosen(undefined);
      toast.success(t.buildCache.limitSaved);
    } catch (failure) {
      toast.failure(t.buildCache.limitFailed, errorText(failure));
    } finally {
      setSaving(false);
    }
  };
  return (
    <div className="flex flex-wrap items-end gap-x-3 gap-y-2 border-line border-t px-5 py-4">
      <div className="min-w-0 flex-1 basis-64">
        <SelectField
          label={t.buildCache.limit}
          hint={t.buildCache.limitHint}
          options={[...options, { value: "0", label: t.buildCache.noLimit }]}
          value={String(value)}
          onValueChange={(next) => setChosen(Number(next))}
        />
      </div>
      {value !== saved && (
        <Button variant="primary" busy={saving} denied={denied("admin")} onClick={save}>
          {t.buildCache.saveLimit}
        </Button>
      )}
    </div>
  );
}
