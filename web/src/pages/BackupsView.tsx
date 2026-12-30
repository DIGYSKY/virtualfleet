import { useQuery } from "@tanstack/react-query";
import { Ellipsis } from "lucide-react";
import { useState } from "react";
import { api, ask, type Backup } from "@/api/client";
import { backupsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { BackupDialog } from "@/app/BackupDialog";
import { browsable, download, isGoing, isGood, subjectOf } from "@/app/backups";
import { FilesDialog } from "@/app/FilesDialog";
import { RestoreDialog } from "@/app/RestoreDialog";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { SearchField } from "@/components/Field";
import { Menu } from "@/components/Menu";
import { EmptyState, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatDay, formatMoment, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const tones = {
  waiting: "text-muted",
  running: "text-warning",
  succeeded: "text-success",
  failed: "text-danger",
} as const;

/** The backups of the node, or those of one instance. */
/** What became of the copy that was restored from a backup. */
function TrialResult({ trial }: { trial: NonNullable<Backup["trial"]> }) {
  const { t } = useI18n();
  const more = [...(trial.error ? trial.error.split("\n") : []), ...(trial.notes ?? [])];
  const tone = trial.status === "failed" ? "text-danger" : "text-muted";
  if (!more.length) return <span className={`block text-sm ${tone}`}>{t.backups.trial[trial.status]}</span>;
  return (
    <details className="text-sm">
      <summary className={`cursor-pointer ${tone}`}>{t.backups.trial[trial.status]}</summary>
      {more.map((line, n) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the lines never move
        <span key={n} className="block break-words">
          {line}
        </span>
      ))}
    </details>
  );
}

export function BackupsView({
  instance,
  savable = true,
  q = "",
  onSearch,
}: {
  instance?: string;
  /** Whether this instance can be saved. */
  savable?: boolean;
  q?: string;
  onSearch?: (q: string) => void;
}) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(backupsQuery(instance));
  const items = list.data?.items ?? [];
  const [starting, setStarting] = useState(false);
  // The window keeps its content while it closes.
  const [restored, setRestored] = useState<Backup>();
  const [restoring, setRestoring] = useState(false);
  const [browsed, setBrowsed] = useState<Backup>();
  const [browsing, setBrowsing] = useState(false);
  const words = q.trim().toLowerCase();
  const visible = items.filter((b) =>
    [b.instance, subjectOf(b, t), b.schedule, b.destination, b.group].join(" ").toLowerCase().includes(words),
  );
  const removal = useRemoval<Backup>({
    call: (b) => ask(api.DELETE("/backups/{id}", { params: { path: { id: b.id } } })),
    done: (b) => (isGoing(b) ? t.backups.canceled : t.backups.removed)(subjectOf(b, t)),
    failed: (b) => t.backups.removeFailed(subjectOf(b, t)),
    refresh: [["backups"]],
  });
  const check = async (b: Backup) => {
    try {
      await ask(api.POST("/backups/{id}/check", { params: { path: { id: b.id } } }));
      toast.success(t.backups.checking);
    } catch (error) {
      toast.failure(t.backups.checkFailed, errorText(error));
    }
  };
  const at = (b: Backup) => formatAt(b.created_at, locale);

  const columns: Column<Backup>[] = [
    {
      id: "made",
      header: t.backups.made,
      width: "19%",
      sortBy: (b) => b.created_at,
      cell: (b) => (
        <>
          <span className="whitespace-nowrap">{formatMoment(b.created_at, locale)}</span>
          {b.expires_at && (
            <span className="block text-muted text-sm">
              {t.backups.until(formatDay(b.expires_at, locale))}
            </span>
          )}
        </>
      ),
    },
    ...(instance
      ? []
      : [
          {
            id: "instance",
            header: t.backups.of,
            sortBy: (b) => subjectOf(b, t),
            cell: (b) => (
              <span className="flex flex-wrap items-baseline gap-x-2">
                {b.state ? (
                  t.backups.state
                ) : b.exists ? (
                  <Link
                    href={`/instances/${encodeURIComponent(b.instance)}?view=backups`}
                    className="break-all font-mono text-ink text-sm underline-offset-3 hover:underline"
                  >
                    {b.instance}
                  </Link>
                ) : (
                  <>
                    <span className="break-all font-mono text-sm">{b.instance}</span>
                    <Tag>{t.backups.gone}</Tag>
                  </>
                )}
              </span>
            ),
          } satisfies Column<Backup>,
        ]),
    {
      id: "status",
      header: t.tasks.result,
      width: "24%",
      sortBy: (b) => b.status,
      cell: (b) => {
        const damaged = b.status === "succeeded" && !!b.error;
        return (
          <>
            <span className={`font-medium ${damaged ? "text-danger" : tones[b.status]}`}>
              {damaged ? t.backups.damaged : t.backups.status[b.status]}
            </span>
            <span className="block break-words text-muted text-sm">
              {b.error ||
                (b.status === "running" && b.read
                  ? t.backups.readSoFar(formatSize(b.read, locale))
                  : b.consistency && t.backups.qualities[b.consistency])}
            </span>
            {b.export && (
              <span className={`block text-sm ${b.export.error ? "text-warning" : "text-muted"}`}>
                {b.export.error
                  ? t.backups.exportFailed
                  : t.backups.exported(formatSize(b.export.size, locale))}
              </span>
            )}
            {b.trial && <TrialResult trial={b.trial} />}
            {!!b.warnings?.length && (
              <details className="text-sm">
                <summary className="cursor-pointer text-warning">{t.backups.missing}</summary>
                {b.warnings.map((w) => (
                  <span key={w} className="block break-words">
                    {w}
                  </span>
                ))}
              </details>
            )}
          </>
        );
      },
    },
    {
      id: "size",
      header: t.backups.size,
      width: "10%",
      align: "end",
      sortBy: (b) => b.size,
      cell: (b) => (b.size ? formatSize(b.size, locale) : "–"),
    },
    {
      id: "to",
      header: t.backups.to,
      width: "17%",
      sortBy: (b) => b.destination,
      cell: (b) => (
        <>
          <span className="break-all font-mono text-sm">{b.destination}</span>
          <span className="block text-muted text-sm">{b.schedule || t.backups.reasons[b.reason]}</span>
        </>
      ),
    },
    {
      id: "actions",
      header: t.backups.actions,
      width: "11rem",
      align: "end",
      cell: (b) => (
        <div className="flex items-center justify-end gap-1.5">
          {b.status === "succeeded" && !b.state && (
            <Button
              size="sm"
              denied={denied("admin")}
              aria-label={t.backups.restoreOf(b.instance, at(b))}
              onClick={() => {
                setRestored(b);
                setRestoring(true);
              }}
            >
              {t.backups.restore}
            </Button>
          )}
          <Menu
            trigger={
              <IconButton size="sm" label={t.backups.actionsOf(subjectOf(b, t), at(b))}>
                <Ellipsis aria-hidden size={18} />
              </IconButton>
            }
            actions={[
              ...(browsable(b)
                ? [
                    {
                      label: t.files.browse,
                      denied: denied("admin"),
                      onSelect: () => {
                        setBrowsed(b);
                        setBrowsing(true);
                      },
                    },
                  ]
                : []),
              ...(b.status === "succeeded"
                ? [{ label: t.backups.check, denied: denied("operator"), onSelect: () => check(b) }]
                : []),
              ...(b.export && !b.export.error
                ? [
                    {
                      label: t.backups.download,
                      denied: denied("admin"),
                      onSelect: () => download(`/api/v1/backups/${encodeURIComponent(b.id)}/export`),
                    },
                  ]
                : []),
              {
                label: isGoing(b) ? t.backups.cancel : t.backups.remove,
                danger: true,
                denied: denied("admin"),
                onSelect: () => removal.ask(b),
              },
            ]}
          />
        </div>
      ),
    },
  ];

  const target = removal.target;
  const last =
    !!target &&
    isGood(target) &&
    !items.some((b) => b.id !== target.id && b.instance === target.instance && isGood(b));
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.backups.view.list}
        note={t.backups.note}
        actions={
          savable && (
            <Button denied={denied("operator")} onClick={() => setStarting(true)}>
              {t.backups.start}
            </Button>
          )
        }
        flush
      >
        {onSearch && items.length > 0 && (
          <div className="px-5 pt-1 pb-3">
            <SearchField label={t.backups.search} value={q} onValueChange={onSearch} className="max-w-120" />
          </div>
        )}
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={4} />
          </div>
        ) : visible.length ? (
          <Table
            label={t.backups.view.list}
            columns={columns}
            rows={visible}
            rowKey={(b) => b.id}
            minWidth={860}
          />
        ) : items.length ? (
          <EmptyState title={t.backups.noMatch} />
        ) : (
          !list.isError && (
            <EmptyState title={instance ? t.backups.emptyOne : t.backups.empty}>
              {t.backups.emptyHint}
            </EmptyState>
          )
        )}
      </Card>
      <BackupDialog open={starting} onOpenChange={setStarting} name={instance} />
      {restored && (
        <RestoreDialog key={restored.id} backup={restored} open={restoring} onOpenChange={setRestoring} />
      )}
      {browsed && (
        <FilesDialog key={browsed.id} backup={browsed} open={browsing} onOpenChange={setBrowsing} />
      )}
      <ConfirmDialog
        {...removal.dialog}
        title={
          target && isGoing(target)
            ? t.backups.cancelTitle(subjectOf(target, t))
            : target
              ? t.backups.removeTitle(subjectOf(target, t), at(target))
              : ""
        }
        action={target && isGoing(target) ? t.backups.cancel : t.backups.remove}
        typeName={last && !target.exists && !target.state ? target.instance : undefined}
      >
        {target && isGoing(target) && t.backups.cancelBody}
        {target && !isGoing(target) && (
          <div className="flex flex-col gap-2">
            <p className="m-0">{t.backups.removeBody}</p>
            {last && <p className="m-0 font-medium">{t.backups.removeOnly}</p>}
            {last && !target.exists && !target.state && (
              <p className="m-0 font-medium">{t.backups.removeGone}</p>
            )}
          </div>
        )}
      </ConfirmDialog>
    </>
  );
}
