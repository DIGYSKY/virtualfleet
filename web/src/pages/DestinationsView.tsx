import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type BackupDestination } from "@/api/client";
import { destinationsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button, buttonClass } from "@/components/Button";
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

const path = (name: string) => ({ params: { path: { name } } });

export function DestinationsView() {
  const { t, locale } = useI18n();
  const { denied, can } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(destinationsQuery);
  const items = list.data?.items ?? [];
  const [scanning, setScanning] = useState("");
  const removal = useRemoval<BackupDestination>({
    call: (d) => ask(api.DELETE("/backup-destinations/{name}", path(d.name))),
    done: (d) => t.destinations.removed(d.name),
    failed: (d) => t.destinations.removeFailed(d.name),
    refresh: [["backups"]],
  });
  const scan = async (d: BackupDestination) => {
    setScanning(d.name);
    try {
      const { found, unreadable } = await ask(api.POST("/backup-destinations/{name}/scan", path(d.name)));
      toast.success(t.destinations.scanned(found, unreadable));
      client.invalidateQueries({ queryKey: ["backups"] });
    } catch (error) {
      toast.failure(t.destinations.scanFailed(d.name), errorText(error));
    } finally {
      setScanning("");
    }
  };
  const columns: Column<BackupDestination>[] = [
    {
      id: "name",
      header: t.destinations.name,
      width: "18%",
      sortBy: (d) => d.name,
      cell: (d) => <span className="break-all font-mono text-sm">{d.name}</span>,
    },
    {
      id: "path",
      header: t.destinations.path,
      sortBy: (d) => d.path,
      cell: (d) => (
        <>
          <span className="break-all font-mono text-sm">{d.path}</span>
          {d.problem ? (
            <span className="block break-words text-danger text-sm">{t.destinations.problem(d.problem)}</span>
          ) : (
            d.mount === "/" && (
              <span className="block text-sm text-warning" title={t.destinations.systemDiskHint}>
                {t.destinations.systemDisk}
              </span>
            )
          )}
        </>
      ),
    },
    {
      id: "free",
      header: t.destinations.free,
      width: "18%",
      align: "end",
      sortBy: (d) => d.free ?? 0,
      cell: (d) =>
        d.capacity ? t.storage.sizeOf(formatSize(d.free ?? 0, locale), formatSize(d.capacity, locale)) : "–",
    },
    {
      id: "backups",
      header: t.destinations.count,
      width: "14%",
      align: "end",
      sortBy: (d) => d.backups,
      cell: (d) => (
        <>
          {d.backups}
          {!!d.size && <span className="block text-muted text-sm">{formatSize(d.size, locale)}</span>}
        </>
      ),
    },
    {
      id: "actions",
      header: t.backups.actions,
      width: "13rem",
      align: "end",
      cell: (d) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button
            size="sm"
            denied={denied("admin")}
            busy={scanning === d.name}
            aria-label={t.destinations.scanOf(d.name)}
            onClick={() => scan(d)}
          >
            {t.destinations.scan}
          </Button>
          <Button
            size="sm"
            aria-label={t.destinations.removeOf(d.name)}
            denied={denied("admin") ?? (d.schedules.length ? t.destinations.usedBy(d.schedules) : undefined)}
            onClick={() => removal.ask(d)}
          >
            {t.destinations.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.backups.view.destinations}
        note={t.destinations.note}
        actions={<AddDestination known={items} />}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table
            label={t.backups.view.destinations}
            columns={columns}
            rows={items}
            rowKey={(d) => d.name}
            minWidth={820}
          />
        ) : (
          !list.isError && <EmptyState title={t.destinations.empty}>{t.destinations.emptyHint}</EmptyState>
        )}
      </Card>
      {can("admin") && (
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(24rem,100%),1fr))] items-start gap-5">
          <Card title={t.backupKey.title}>
            <div className="flex flex-col items-start gap-3 pt-1.5">
              <p className="m-0">{t.backupKey.hint}</p>
              <TakeKey />
            </div>
          </Card>
          <Card title={t.backupKey.stateTitle} note={t.backupKey.stateNote}>
            <div className="flex flex-col items-start gap-3 pt-1.5">
              <p className="m-0">{t.backupKey.stateHint}</p>
              <div className="w-full">
                <CodeBlock
                  label={t.backupKey.command}
                  code="vfctl restore-state virtualfleet.state --key virtualfleet-backup.key"
                />
              </div>
              <a href="/api/v1/state" download="virtualfleet.state" className={buttonClass()}>
                {t.backupKey.download}
              </a>
            </div>
          </Card>
        </div>
      )}
      <ConfirmDialog
        {...removal.dialog}
        title={t.destinations.removeTitle(removal.target?.name ?? "")}
        action={t.destinations.remove}
      >
        {t.destinations.removeBody(removal.target?.path ?? "")}
      </ConfirmDialog>
    </>
  );
}

/** Gives the key as a file. VirtualFleet then stops asking for it. */
export function TakeKey() {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const take = async () => {
    setBusy(true);
    try {
      const { key } = await ask(api.POST("/backup-key"));
      const address = URL.createObjectURL(new Blob([`${key}\n`], { type: "text/plain" }));
      const link = document.createElement("a");
      link.href = address;
      link.download = "virtualfleet-backup.key";
      link.click();
      setTimeout(() => URL.revokeObjectURL(address), 60_000);
      client.invalidateQueries({ queryKey: destinationsQuery.queryKey });
    } catch (error) {
      toast.failure(t.backupKey.failed, errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Button denied={denied("admin")} busy={busy} onClick={take}>
      {t.backupKey.take}
    </Button>
  );
}

function AddDestination({ known }: { known: readonly BackupDestination[] }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [folder, setFolder] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const badName =
    name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
      ? t.create.badName
      : known.some((d) => d.name === name)
        ? t.destinations.nameTaken
        : "";
  const badPath = /^(\/[^/]+)+$/.test(folder) ? "" : t.destinations.badPath;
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
      await ask(api.PUT("/backup-destinations/{name}", { ...path(name), body: { path: folder } }));
      client.invalidateQueries({ queryKey: ["backups"] });
      close(false);
      setName("");
      setFolder("");
      toast.success(t.destinations.added(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;
  return (
    <>
      <Button denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.destinations.add}
      </Button>
      <Dialog
        open={open}
        onOpenChange={close}
        busy={busy}
        title={t.destinations.add}
        footer={
          <>
            <Button onClick={() => close(false)}>{t.cancel}</Button>
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.destinations.submit}
            </Button>
          </>
        }
      >
        <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
          <TextField
            {...plain}
            label={t.destinations.name}
            hint={t.create.nameHint}
            error={tried ? badName : undefined}
            value={name}
            onValueChange={(next) => setName(next.trim())}
          />
          <TextField
            {...plain}
            label={t.destinations.path}
            hint={t.destinations.pathHint}
            error={tried ? badPath : undefined}
            value={folder}
            onValueChange={(next) => setFolder(next.trim())}
          />
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.destinations.addFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock
            label={t.create.command}
            code={`vfctl add destination ${name || "…"} path=${folder || "…"}`}
          />
        </form>
      </Dialog>
    </>
  );
}
