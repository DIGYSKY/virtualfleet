import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Pool } from "@/api/client";
import { loadQuery, poolsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatSize } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

export function PoolsView() {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(poolsQuery);
  const items = list.data?.items ?? [];
  const removal = useRemoval<Pool>({
    call: (p) => ask(api.DELETE("/pools/{name}", { params: { path: { name: p.name } } })),
    done: (p) => t.pools.removed(p.name),
    failed: (p) => t.pools.removeFailed(p.name),
    refresh: [poolsQuery.queryKey, loadQuery.queryKey],
  });
  const columns: Column<Pool>[] = [
    {
      id: "name",
      header: t.storage.name,
      width: "26%",
      sortBy: (p) => p.name,
      cell: (p) => (
        <>
          <span className="break-all font-mono text-sm">{p.name}</span>
          {p.default && <span className="block text-muted text-sm">{t.pools.usual}</span>}
        </>
      ),
    },
    {
      id: "path",
      header: t.pools.path,
      sortBy: (p) => p.path ?? "",
      cell: (p) => <span className="break-all font-mono text-sm">{p.path || "–"}</span>,
    },
    {
      id: "free",
      header: t.pools.free,
      width: "18%",
      align: "end",
      sortBy: (p) => p.available ?? 0,
      cell: (p) =>
        p.active
          ? t.storage.sizeOf(formatSize(p.available ?? 0, locale), formatSize(p.capacity ?? 0, locale))
          : t.pools.stopped,
    },
    {
      id: "volumes",
      header: t.pools.volumes,
      width: "10%",
      align: "end",
      sortBy: (p) => p.volumes,
      cell: (p) => p.volumes,
    },
    {
      id: "actions",
      header: t.storage.actions,
      width: "9rem",
      align: "end",
      cell: (p) => {
        if (p.ownership !== "managed") return <span className="text-muted">{t.storage.external}</span>;
        if (p.default) return null;
        return (
          <Button
            size="sm"
            aria-label={t.pools.removeOf(p.name)}
            denied={
              denied("admin") ??
              (p.active ? (p.volumes ? t.pools.notEmpty(p.volumes) : undefined) : t.pools.startFirst)
            }
            onClick={() => removal.ask(p)}
          >
            {t.pools.remove}
          </Button>
        );
      },
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.storage.view.pools} note={t.pools.note} actions={<AddPool pools={items} />} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : items.length ? (
          <Table label={t.storage.view.pools} columns={columns} rows={items} rowKey={(p) => p.name} />
        ) : (
          !list.isError && <EmptyState title={t.pools.empty}>{t.pools.emptyHint}</EmptyState>
        )}
      </Card>
      <ConfirmDialog
        {...removal.dialog}
        title={t.pools.removeTitle(removal.target?.name ?? "")}
        action={t.pools.remove}
      >
        {t.pools.removeBody(removal.target?.path ?? "")}
      </ConfirmDialog>
    </>
  );
}

function AddPool({ pools }: { pools: readonly Pool[] }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [path, setPath] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const badName =
    name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
      ? t.create.badName
      : pools.some((p) => p.name === name)
        ? t.pools.nameTaken
        : "";
  const badPath = /^(\/[^/]+)+$/.test(path) ? "" : t.pools.badPath;
  const close = (next: boolean) => {
    setTried(false);
    setRefusal(undefined);
    setOpen(next);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badName || badPath) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.POST("/pools", { body: { name, path } }));
      client.invalidateQueries({ queryKey: poolsQuery.queryKey });
      client.invalidateQueries({ queryKey: loadQuery.queryKey });
      close(false);
      setName("");
      setPath("");
      toast.success(t.pools.added(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.pools.add}
      </Button>
      <Dialog
        open={open}
        onOpenChange={close}
        busy={busy}
        title={t.pools.add}
        footer={
          <>
            <Button onClick={() => close(false)}>{t.cancel}</Button>
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.pools.submit}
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
          <TextField
            label={t.pools.path}
            hint={t.pools.pathHint}
            error={tried ? badPath : undefined}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={path}
            onValueChange={(next) => setPath(next.trim())}
          />
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.pools.addFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock label={t.create.command} code={`vfctl add pool ${name || "…"} path=${path || "…"}`} />
        </form>
      </Dialog>
    </>
  );
}
