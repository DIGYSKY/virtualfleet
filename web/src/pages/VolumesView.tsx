import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Volume } from "@/api/client";
import { loadQuery, poolsQuery, volumesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SearchField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatSize } from "@/lib/format";
import { InstanceNames } from "./InstanceNames";
import { LoadFailure } from "./LoadFailure";

const isUnused = (v: Volume) => !v.used_by.length && !v.base;
const canGo = (v: Volume) => v.ownership === "managed" && isUnused(v);

export function VolumesView({
  q,
  unused,
  onChange,
}: {
  q: string;
  unused: boolean;
  onChange: (next: { q?: string; show?: "unused" }) => void;
}) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(volumesQuery);
  const removal = useRemoval<Volume>({
    call: (v) =>
      ask(api.DELETE("/volumes/{name}", { params: { path: { name: v.name }, query: { pool: v.pool } } })),
    done: (v) => t.storage.removed(v.name),
    failed: (v) => t.storage.removeFailed(v.name),
    refresh: [volumesQuery.queryKey, poolsQuery.queryKey, loadQuery.queryKey],
  });

  // The images of VMs have their own list.
  const items = (list.data?.items ?? []).filter((v) => v.kind !== "image");
  const words = q.trim().toLowerCase();
  const visible = items
    .filter((v) => !unused || isUnused(v))
    .filter((v) =>
      [v.name, v.pool, v.project, v.made_for, ...v.used_by].join(" ").toLowerCase().includes(words),
    );
  const free = items.filter(canGo).reduce((sum, v) => sum + (v.used ?? 0), 0);

  const columns: Column<Volume>[] = [
    {
      id: "name",
      header: t.storage.name,
      width: "30%",
      sortBy: (v) => v.name,
      cell: (v) => (
        <>
          <span className="break-all font-mono text-sm">{v.name}</span>
          {v.made_for && !v.used_by.includes(v.made_for) && (
            <span className="block text-muted text-sm">{t.storage.madeFor(v.made_for)}</span>
          )}
          {v.engine === "docker" && v.ownership === "managed" && !v.made_for && (
            <span className="block text-muted text-sm">{t.storage.shared}</span>
          )}
        </>
      ),
    },
    {
      id: "used_by",
      header: t.storage.usedBy,
      width: "22%",
      sortBy: (v) => v.used_by.join(),
      cell: (v) =>
        v.base && !v.used_by.length ? (
          t.storage.base
        ) : (
          <InstanceNames names={v.used_by} type={v.engine === "libvirt" ? "vm" : "ctr"} />
        ),
    },
    {
      id: "pool",
      header: t.storage.pool,
      width: "12%",
      sortBy: (v) => v.pool ?? "",
      cell: (v) => v.pool || "–",
    },
    {
      id: "type",
      header: t.storage.type,
      width: "12%",
      sortBy: (v) => t.storage.kind[v.kind],
      cell: (v) => t.storage.kind[v.kind],
    },
    {
      id: "size",
      header: t.storage.size,
      align: "end",
      sortBy: (v) => v.used ?? v.capacity ?? 0,
      cell: (v) => {
        const [used, capacity] = [v.used, v.capacity].map((n) =>
          n !== undefined ? formatSize(n, locale) : "",
        );
        return used && capacity ? t.storage.sizeOf(used, capacity) : used || capacity || "–";
      },
    },
    {
      id: "actions",
      header: t.storage.actions,
      width: "9rem",
      align: "end",
      cell: (v) => {
        if (v.ownership !== "managed") return <span className="text-muted">{t.storage.external}</span>;
        return (
          canGo(v) && (
            <Button
              size="sm"
              className="text-danger!"
              aria-label={t.storage.removeOf(v.name)}
              denied={denied("admin")}
              onClick={() => removal.ask(v)}
            >
              {t.storage.remove}
            </Button>
          )
        );
      },
    },
  ];
  const { target } = removal;
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {!!list.data?.warnings?.length && (
        <Notice tone="warning" title={t.incomplete}>
          {list.data.warnings.join(" ")}
        </Notice>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <SearchField
          className="flex-1 basis-56"
          label={t.storage.search}
          value={q}
          onValueChange={(next) => onChange({ q: next })}
        />
        <SegmentedControl
          look="separate"
          label={t.storage.filters}
          value={unused ? "unused" : "all"}
          onValueChange={(next) => onChange({ show: next === "unused" ? "unused" : undefined })}
          segments={[
            { value: "all", label: t.storage.all, count: list.data && items.length },
            { value: "unused", label: t.storage.unused, count: list.data && items.filter(isUnused).length },
          ]}
        />
      </div>
      <Card
        title={t.storage.view.volumes}
        actions={<AddVolume />}
        note={list.data && (free ? t.storage.recoverable(formatSize(free, locale)) : undefined)}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={6} />
          </div>
        ) : visible.length ? (
          <Table
            label={t.storage.view.volumes}
            minWidth={900}
            columns={columns}
            rows={visible}
            rowKey={(v) => `${v.engine}/${v.pool ?? ""}/${v.name}`}
          />
        ) : (
          !list.isError && (
            <EmptyState
              title={items.length ? t.storage.noMatch : t.storage.empty}
              action={
                items.length ? (
                  <Button onClick={() => onChange({ q: "", show: undefined })}>{t.instances.clear}</Button>
                ) : undefined
              }
            />
          )
        )}
      </Card>
      <ConfirmDialog
        {...removal.dialog}
        title={
          target?.path
            ? t.storage.keepTitle(target.name)
            : t.storage.removeTitle(
                target?.name ?? "",
                target?.used !== undefined ? formatSize(target.used, locale) : "",
              )
        }
        action={target?.path ? t.pools.remove : t.storage.remove}
        typeName={target?.path ? undefined : target?.name}
      >
        {target?.path ? t.storage.keepBody(target.path) : t.storage.removeBody}
      </ConfirmDialog>
    </>
  );
}

function AddVolume() {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.storage.add}
      </Button>
      <VolumeWindow open={open} onOpenChange={setOpen} />
    </>
  );
}

export function VolumeWindow({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const volumes = useQuery(volumesQuery).data?.items ?? [];
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [pool, setPool] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const pools = useQuery({ ...poolsQuery, enabled: open });
  const usable = (pools.data?.items ?? []).filter((p) => p.active && p.path);
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const badName =
    name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
      ? t.create.badName
      : volumes.some((v) => v.engine === "docker" && v.name === name)
        ? t.storage.nameTaken
        : "";
  const close = (next: boolean) => {
    setTried(false);
    setRefusal(undefined);
    onOpenChange(next);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badName) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.POST("/volumes", { body: { name, ...(pool && { pool }) } }));
      for (const { queryKey } of [volumesQuery, poolsQuery]) client.invalidateQueries({ queryKey });
      close(false);
      setName("");
      toast.success(t.storage.added(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      busy={busy}
      title={t.storage.add}
      description={t.storage.addHint}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.storage.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <TextField
          label={t.storage.name}
          hint={t.create.nameHint}
          error={tried ? badName : undefined}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={name}
          onValueChange={(next) => setName(next.trim())}
        />
        <SelectField
          label={t.storage.pool}
          hint={pool ? t.storage.poolHint : undefined}
          options={[
            { value: "", label: t.storage.noPool },
            ...usable.map((p) => ({ value: p.name, label: `${p.name} (${p.path})` })),
          ]}
          value={pool}
          onValueChange={setPool}
        />
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.storage.addFailed}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock
          label={t.create.command}
          code={`vfctl add volume ${name || "…"}${pool && ` pool=${pool}`}`}
        />
      </form>
    </Dialog>
  );
}
