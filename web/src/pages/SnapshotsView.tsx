import { useQuery } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";
import { ApiError, api, ask, type Snapshot } from "@/api/client";
import { revertPlanQuery, snapshotsQuery } from "@/api/queries";
import { useErrorText, useFollow } from "@/app/actions";
import { nameMistake } from "@/app/draft";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatDay, formatMoment } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

/** The snapshots of a VM: moments that it can go back to. */
export function SnapshotsView({ vm, possible }: { vm: string; possible: boolean }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const list = useQuery(snapshotsQuery(vm));
  const items = list.data?.items ?? [];
  const [taking, setTaking] = useState(false);
  // The windows keep their content while they close.
  const [target, setTarget] = useState<Snapshot>();
  const [open, setOpen] = useState<"revert" | "remove">();
  const [busy, setBusy] = useState(false);

  const remove = async () => {
    if (!target) return;
    setBusy(true);
    try {
      const op = await ask(
        api.DELETE("/instances/{name}/snapshots/{snapshot}", {
          params: { path: { name: vm, snapshot: target.name } },
        }),
      );
      if (!("id" in op)) throw new ApiError("internal");
      setOpen(undefined);
      follow(op);
    } catch (error) {
      toast.failure(t.done.failed["drop-snapshot"](vm), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  const choose = (what: "revert" | "remove", s: Snapshot) => {
    setTarget(s);
    setOpen(what);
  };

  const columns: Column<Snapshot>[] = [
    {
      id: "name",
      header: t.snapshots.name,
      sortBy: (s) => s.name,
      cell: (s) => (
        <span className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <span className="break-all font-mono text-sm">{s.name}</span>
          {s.current && <Tag>{t.snapshots.current}</Tag>}
          {s.auto && <Tag>{t.snapshots.auto}</Tag>}
        </span>
      ),
    },
    {
      id: "made",
      header: t.snapshots.made,
      width: "22%",
      sortBy: (s) => s.created_at,
      cell: (s) => (
        <>
          <span className="whitespace-nowrap">{formatMoment(s.created_at, locale)}</span>
          {s.expires_at && (
            <span className="block text-muted text-sm">
              {t.snapshots.until(formatDay(s.expires_at, locale))}
            </span>
          )}
        </>
      ),
    },
    {
      id: "disks",
      header: t.snapshots.disks,
      width: "22%",
      cell: (s) =>
        s.status === "ready" ? (
          t.backups.qualities[s.off ? "clean" : s.frozen ? "frozen" : "crash"]
        ) : (
          <span className={s.status === "lost" ? "font-medium text-danger" : "text-muted"}>
            {t.snapshots.status[s.status]}
          </span>
        ),
    },
    {
      id: "actions",
      header: t.backups.actions,
      width: "14rem",
      align: "end",
      cell: (s) => (
        <div className="flex items-center justify-end gap-1.5">
          <Button
            size="sm"
            denied={denied("admin")}
            disabled={s.status !== "ready"}
            aria-label={t.snapshots.revertOf(s.name)}
            onClick={() => choose("revert", s)}
          >
            {t.snapshots.revert}
          </Button>
          <Button
            size="sm"
            denied={denied("admin") ?? (s.needed_by.length ? t.snapshots.neededBy(s.needed_by) : undefined)}
            disabled={s.status === "busy" || s.status === "unknown"}
            aria-label={t.snapshots.removeOf(s.name)}
            onClick={() => choose("remove", s)}
          >
            {t.snapshots.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.snapshots.title}
        note={t.snapshots.note}
        actions={
          possible && (
            <Button denied={denied("operator")} onClick={() => setTaking(true)}>
              {t.snapshots.take}
            </Button>
          )
        }
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table
            label={t.snapshots.title}
            columns={columns}
            rows={items}
            rowKey={(s) => s.name}
            minWidth={760}
          />
        ) : (
          !list.isError && <EmptyState title={t.snapshots.empty}>{t.snapshots.emptyHint}</EmptyState>
        )}
      </Card>
      <TakeDialog vm={vm} open={taking} onOpenChange={setTaking} others={items.map((s) => s.name)} />
      {target && (
        <RevertDialog
          key={target.name}
          vm={vm}
          s={target}
          open={open === "revert"}
          onOpenChange={(next) => setOpen(next ? "revert" : undefined)}
        />
      )}
      <ConfirmDialog
        open={open === "remove"}
        onOpenChange={(next) => setOpen(next ? "remove" : undefined)}
        title={target ? t.snapshots.removeTitle(target.name) : ""}
        action={t.snapshots.remove}
        danger
        busy={busy}
        onConfirm={remove}
      >
        {t.snapshots.removeBody}
      </ConfirmDialog>
    </>
  );
}

const two = (n: number) => String(n).padStart(2, "0");

/** A name that nobody has to think about. */
const nowName = (d = new Date()) =>
  `s${d.getFullYear()}${two(d.getMonth() + 1)}${two(d.getDate())}-${two(d.getHours())}${two(d.getMinutes())}${two(d.getSeconds())}`;

function TakeDialog({
  vm,
  open,
  onOpenChange,
  others,
}: {
  vm: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  others: readonly string[];
}) {
  const { t } = useI18n();
  const id = useId();
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={t.snapshots.takeTitle(vm)}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.snapshots.take}
          </Button>
        </>
      }
    >
      <TakeForm id={id} vm={vm} others={others} setBusy={setBusy} close={() => onOpenChange(false)} />
    </Dialog>
  );
}

function TakeForm({
  id,
  vm,
  others,
  setBusy,
  close,
}: {
  id: string;
  vm: string;
  others: readonly string[];
  setBusy: (busy: boolean) => void;
  close: () => void;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const follow = useFollow();
  const [name, setName] = useState(nowName);
  const [refusal, setRefusal] = useState<unknown>();
  const wrong = others.includes(name) ? t.snapshots.taken : nameMistake(name, [], t);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (wrong) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      const op = await ask(
        api.POST("/instances/{name}/snapshots", { params: { path: { name: vm } }, body: { name } }),
      );
      close();
      follow(op);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form id={id} noValidate onSubmit={submit} className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.snapshots.takeFailed}>
          {errorText(refusal)}
        </Notice>
      )}
      <TextField
        label={t.snapshots.name}
        hint={t.create.nameHint}
        error={wrong || undefined}
        mono
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        value={name}
        onValueChange={(next) => setName(next.trim())}
      />
      <p className="m-0 text-muted text-sm">{t.snapshots.takeHint}</p>
      <CodeBlock label={t.create.command} code={`vfctl snapshot ${vm} name=${name || "…"}`} />
    </form>
  );
}

function RevertDialog({
  vm,
  s,
  open,
  onOpenChange,
}: {
  vm: string;
  s: Snapshot;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const [safety, setSafety] = useState(true);
  const [busy, setBusy] = useState(false);
  const plan = useQuery({ ...revertPlanQuery(vm, s.name, safety), enabled: open });
  const stops = plan.data?.interrupts?.filter((n) => n !== vm) ?? [];
  const confirm = async () => {
    setBusy(true);
    try {
      const op = await ask(
        api.POST("/instances/{name}/snapshots/{snapshot}/revert", {
          params: { path: { name: vm, snapshot: s.name } },
          // The window has said that it stops.
          body: { safety, restart: true },
        }),
      );
      if (!("id" in op)) throw new ApiError("internal");
      onOpenChange(false);
      follow(op);
    } catch (error) {
      toast.failure(t.done.failed.revert(vm), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.snapshots.revertTitle(vm, s.name)}
      action={t.snapshots.revert}
      danger
      busy={busy}
      typeName={safety ? undefined : vm}
      onConfirm={confirm}
    >
      <div className="flex flex-col gap-4">
        <p className="m-0">{t.snapshots.revertBody(formatAt(s.created_at, locale))}</p>
        {stops.length > 0 && <p className="m-0">{t.restoring.stops(stops)}</p>}
        <CheckboxField
          label={t.snapshots.safety}
          hint={safety ? t.snapshots.safetyHint : undefined}
          error={safety ? undefined : t.snapshots.noSafety}
          checked={safety}
          onCheckedChange={setSafety}
        />
        {plan.isError && (
          <Notice tone="danger" title={t.snapshots.refused}>
            {errorText(plan.error)}
          </Notice>
        )}
        {!!plan.data?.warnings?.length && (
          <Notice tone="warning" title={t.restoring.server}>
            <ul className="m-0 pl-4">
              {plan.data.warnings.map((w) => (
                <li key={w} className="break-words">
                  {w}
                </li>
              ))}
            </ul>
          </Notice>
        )}
      </div>
    </ConfirmDialog>
  );
}
