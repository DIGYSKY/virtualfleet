import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";
import { api, ask, type InstanceType, type Schemas, type StoredImage } from "@/api/client";
import { loadQuery, storedImagesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { ImageField } from "@/app/ImageField";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { type Messages, useI18n } from "@/i18n/i18n";
import { formatDay, formatSize } from "@/lib/format";
import { BuildCacheCard } from "./BuildCacheCard";
import { InstanceNames } from "./InstanceNames";
import { LoadFailure } from "./LoadFailure";
import { RegistriesCard } from "./RegistriesCard";

const types = ["vm", "ctr"] as const;
const isOld = (i: StoredImage) => i.update === "old" && i.state === "ready" && !i.used_by.length;
const nameOf = (i: StoredImage, t: Messages) => i.title || i.name || t.images.unnamed;

/** Downloads an image in the background: the list then shows it. */
function useDownload() {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  return async (type: InstanceType, name: string) => {
    await ask(api.POST("/stored-images", { body: { type, name } }));
    client.invalidateQueries({ queryKey: storedImagesQuery.queryKey });
    toast.success(t.images.started(name));
  };
}

export function ImagesView() {
  const { t, locale } = useI18n();
  const { can, denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(storedImagesQuery);
  const [checking, setChecking] = useState(false);
  const [unchecked, setUnchecked] = useState<string[]>([]);
  const removal = useRemoval<StoredImage>({
    call: ({ type, id }) => ask(api.DELETE("/stored-images", { params: { query: { type, id } } })),
    done: (i) => t.images.removed(nameOf(i, t)),
    failed: (i) => t.images.removeFailed(nameOf(i, t)),
    refresh: [storedImagesQuery.queryKey, loadQuery.queryKey],
  });
  const old = (list.data?.items ?? []).filter(isOld);
  const cleaning = useRemoval<StoredImage[]>({
    call: () => ask(api.DELETE("/stored-images/old")),
    done: () => t.images.oldRemoved,
    failed: () => t.images.oldFailed,
    refresh: [storedImagesQuery.queryKey, loadQuery.queryKey],
  });
  const cleaned = cleaning.target ?? [];

  const check = async () => {
    setChecking(true);
    try {
      const found = await ask(api.POST("/stored-images/check"));
      client.setQueryData(storedImagesQuery.queryKey, found);
      setUnchecked(found.warnings ?? []);
    } catch (error) {
      toast.failure(t.images.checkFailed, errorText(error));
    } finally {
      setChecking(false);
    }
  };
  const warnings = unchecked.length ? unchecked : (list.data?.warnings ?? []);
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {warnings.length > 0 && (
        <Notice tone="warning" title={unchecked.length ? t.images.partial : t.incomplete}>
          {warnings.join(" ")}
        </Notice>
      )}
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2.5">
        <p className="m-0 max-w-[70ch] flex-1 basis-80 text-muted">
          {t.images.note} {t.images.checkHint}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button busy={checking} denied={denied("admin")} onClick={check}>
            {t.images.check}
          </Button>
          {old.length > 0 && (
            <Button denied={denied("admin")} onClick={() => cleaning.ask(old)}>
              {t.images.old(old.length)}
            </Button>
          )}
          <Download />
        </div>
      </div>
      {types.map((type) => {
        const items = (list.data?.items ?? []).filter((i) => i.type === type);
        return (
          <Card key={type} title={t.images[type]} flush>
            {list.isPending ? (
              <div className="px-5 pb-5">
                <Skeleton lines={3} />
              </div>
            ) : items.length ? (
              <ImageTable type={type} items={items} onRemove={removal.ask} />
            ) : (
              !list.isError && <EmptyState title={t.images.empty[type]} />
            )}
          </Card>
        );
      })}
      <BuildCacheCard />
      {can("admin") && <RegistriesCard />}
      <ConfirmDialog
        {...removal.dialog}
        title={t.images.removeTitle(removal.target ? nameOf(removal.target, t) : "")}
        action={t.images.remove}
      >
        {t.images.removeBody} {removal.target?.type === "ctr" && t.images.removeLocal}
      </ConfirmDialog>
      <ConfirmDialog
        {...cleaning.dialog}
        title={t.images.oldTitle(cleaned.length)}
        action={t.images.old(cleaned.length)}
      >
        {t.images.oldBody(
          formatSize(
            cleaned.reduce((sum, i) => sum + (i.size ?? 0), 0),
            locale,
          ),
        )}{" "}
        {cleaned.some((i) => i.type === "ctr" && !i.title) && t.images.oldLocal}
      </ConfirmDialog>
    </>
  );
}

function ImageTable({
  type,
  items,
  onRemove,
}: {
  type: InstanceType;
  items: readonly StoredImage[];
  onRemove: (i: StoredImage) => void;
}) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const download = useDownload();
  const [starting, setStarting] = useState("");
  const start = async (i: StoredImage) => {
    setStarting(i.id);
    try {
      await download(i.type, i.name ?? i.id);
    } catch (error) {
      toast.failure(t.images.startFailed, errorText(error));
    } finally {
      setStarting("");
    }
  };

  const state = (i: StoredImage) => {
    if (i.state === "downloading")
      return <StateBadge state="creating">{t.images.state.downloading}</StateBadge>;
    if (i.state === "failed") return <StateBadge state="failed">{t.images.state.failed}</StateBadge>;
    if (i.outdated?.length) return <StateBadge state="attention">{t.images.behind}</StateBadge>;
    if (i.update === "available")
      return <StateBadge state="attention">{t.images.updates.available}</StateBadge>;
    return i.update && <span className="text-muted">{t.images.updates[i.update]}</span>;
  };
  const [renewing, setRenewing] = useState<StoredImage>();
  const columns: Column<StoredImage>[] = [
    {
      id: "name",
      header: t.images.name,
      width: "30%",
      sortBy: (i) => nameOf(i, t),
      cell: (i) => (
        <>
          <span className={i.title ? "font-medium" : "break-all font-mono text-sm"}>{nameOf(i, t)}</span>
          {i.title && <span className="block break-all font-mono text-muted text-xs">{i.name || i.id}</span>}
        </>
      ),
    },
    {
      id: "version",
      header: t.images.version,
      width: "26%",
      cell: (i) => (
        <div className="py-0.5">
          {i.version && (
            <div className="flex flex-wrap gap-x-2.5">
              <span className="font-mono text-sm">{i.version}</span>
              {i.created_at && <span className="text-muted text-sm">{formatDay(i.created_at, locale)}</span>}
            </div>
          )}
          {state(i)}
          {i.error && <span className="block break-words text-danger text-sm">{i.error}</span>}
        </div>
      ),
    },
    {
      id: "used_by",
      header: t.images.usedBy,
      width: "20%",
      sortBy: (i) => i.used_by.join(),
      cell: (i) => <InstanceNames names={i.used_by} type={type} />,
    },
    {
      id: "size",
      header: t.images.size,
      width: "8%",
      align: "end",
      sortBy: (i) => i.size ?? 0,
      cell: (i) => (i.size ? formatSize(i.size, locale) : "–"),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (i) => {
        const failed = i.state === "failed";
        if (i.state === "downloading") return null;
        return (
          <div className="flex flex-wrap justify-end gap-1.5">
            {!failed && !!i.outdated?.length && (
              <Button
                size="sm"
                denied={denied("admin")}
                aria-label={t.images.updateOf(nameOf(i, t))}
                onClick={() => setRenewing(i)}
              >
                {t.images.update}
              </Button>
            )}
            {(failed || (i.update === "available" && !i.outdated?.length)) && (
              <Button
                size="sm"
                busy={starting === i.id}
                denied={denied("admin")}
                aria-label={failed ? t.images.retryOf(nameOf(i, t)) : t.images.updateOf(nameOf(i, t))}
                onClick={() => start(i)}
              >
                {failed ? t.images.retry : t.images.update}
              </Button>
            )}
            {!i.used_by.length && (
              <Button
                size="sm"
                className="text-danger!"
                denied={denied("admin")}
                aria-label={t.images.removeOf(nameOf(i, t))}
                onClick={() => onRemove(i)}
              >
                {t.images.remove}
              </Button>
            )}
          </div>
        );
      },
    },
  ];
  return (
    <>
      <Table
        label={t.images[type]}
        minWidth={900}
        columns={columns}
        rows={items}
        rowKey={(i) => `${i.type}/${i.id}/${i.version}`}
      />
      <RenewDialog image={renewing} onClose={() => setRenewing(undefined)} />
    </>
  );
}

/** Replaces the containers that do not run the latest version of an image, once confirmed. */
function RenewDialog({ image, onClose }: { image?: StoredImage; onClose: () => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  // Kept while the window closes.
  const [target, setTarget] = useState(image);
  if (image && image !== target) setTarget(image);
  const [busy, setBusy] = useState(false);
  const name = target?.name ?? "";
  const names = target?.outdated ?? [];
  const plan = useQuery({
    queryKey: [...storedImagesQuery.queryKey, "update", name],
    queryFn: async () =>
      (await ask<unknown>(
        api.POST("/stored-images/update", { params: { query: { dry_run: true } }, body: { name } }),
      )) as Schemas["Plan"],
    enabled: !!image,
    gcTime: 0,
    retry: false,
  });
  const confirm = async () => {
    setBusy(true);
    try {
      await ask(api.POST("/stored-images/update", { body: { name } }));
      toast.success(t.images.renewed(name));
      client.invalidateQueries({ queryKey: storedImagesQuery.queryKey });
      onClose();
    } catch (error) {
      toast.failure(t.images.renewFailed, errorText(error));
    } finally {
      setBusy(false);
    }
  };
  const stops = plan.data?.interrupts ?? [];
  return (
    <ConfirmDialog
      open={!!image}
      onOpenChange={(open) => !open && onClose()}
      title={t.images.renewTitle(name)}
      action={t.images.update}
      busy={busy}
      onConfirm={confirm}
    >
      <div className="flex flex-col gap-2">
        <span>{t.images.renewBody(names.join(", "), names.length > 1)}</span>
        {stops.length > 0 && <span>{t.images.renewStops(stops.join(", "))}</span>}
        {plan.isError && <span className="text-danger">{errorText(plan.error)}</span>}
      </div>
    </ConfirmDialog>
  );
}

function Download() {
  const { t } = useI18n();
  const { denied } = useRights();
  const errorText = useErrorText();
  const download = useDownload();
  const [open, setOpen] = useState(false);
  const [type, setType] = useState<InstanceType>("vm");
  const [name, setName] = useState("");
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const change = (next: { type?: InstanceType; name?: string }) => {
    setProblem("");
    setRefusal(undefined);
    if (next.type) setType(next.type);
    setName(next.name ?? "");
  };
  const close = (next: boolean) => {
    change({});
    setOpen(next);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const image = name.trim();
    if (!image) return setProblem(t.images.missing);
    if (image.endsWith(":")) return setProblem(t.create.noTag);
    setBusy(true);
    setRefusal(undefined);
    try {
      await download(type, image);
      close(false);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button variant="primary" denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.images.download}
      </Button>
      <Dialog
        open={open}
        onOpenChange={close}
        busy={busy}
        title={t.images.download}
        description={t.images.downloadHint}
        footer={
          <>
            <Button onClick={() => close(false)}>{t.cancel}</Button>
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.images.submit}
            </Button>
          </>
        }
      >
        <form id={id} noValidate onSubmit={submit} className="flex flex-col gap-4">
          <SegmentedControl
            label={t.networks.for}
            value={type}
            onValueChange={(next) => change({ type: next })}
            segments={types.map((value) => ({ value, label: t.images[value] }))}
          />
          <ImageField
            key={type}
            type={type}
            value={name}
            onValueChange={(next) => change({ name: next })}
            error={problem || undefined}
          />
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.images.startFailed}>
              {errorText(refusal)}
            </Notice>
          )}
        </form>
      </Dialog>
    </>
  );
}
