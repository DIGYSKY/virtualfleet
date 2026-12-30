import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, api, ask, type Backup, type BackupFile } from "@/api/client";
import { backupFilesQuery, destinationsQuery, restorePlanQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatMoment, formatSize } from "@/lib/format";
import { useErrorText, useFollow } from "./actions";
import { download, shortId } from "./backups";

const nameOf = (path: string) => path.slice(path.lastIndexOf("/") + 1) || path;

/** Every directory above a path, and itself: /data/a gives /data, then /data/a. */
const steps = (path: string) =>
  path
    .split("/")
    .filter(Boolean)
    .map((name, i, all) => ({ name, path: `/${all.slice(0, i + 1).join("/")}` }));

const quoted = (path: string) =>
  /^[\w./@%+=:,-]+$/.test(path) ? path : `'${path.replaceAll("'", "'\\''")}'`;

/** The files of a container in a backup: to take one, or to put it back. */
export function FilesDialog({
  backup: b,
  open,
  onOpenChange,
}: {
  backup: Backup;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const [path, setPath] = useState("/");
  const [chosen, setChosen] = useState<BackupFile>();
  const [asking, setAsking] = useState(false);
  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        size="workspace"
        title={t.files.title(b.instance)}
        description={t.restoring.from(formatAt(b.created_at, locale), b.destination)}
      >
        <Browser
          b={b}
          path={path}
          onOpen={setPath}
          onPutBack={(file) => {
            setChosen(file);
            setAsking(true);
          }}
        />
      </Dialog>
      {chosen && <PutBack key={chosen.path} b={b} file={chosen} open={asking} onOpenChange={setAsking} />}
    </>
  );
}

function Browser({
  b,
  path,
  onOpen,
  onPutBack,
}: {
  b: Backup;
  path: string;
  onOpen: (path: string) => void;
  onPutBack: (file: BackupFile) => void;
}) {
  const { t, locale } = useI18n();
  const errorText = useErrorText();
  const files = useQuery(backupFilesQuery(b.id, path));
  const data = files.data;
  if (files.isError) {
    return (
      <Notice
        tone="danger"
        title={t.files.failed}
        actions={<Button onClick={() => files.refetch()}>{t.retry}</Button>}
      >
        {errorText(files.error)}
      </Notice>
    );
  }
  if (data && data.state !== "ready") return <Unread b={b} size={data.size ?? 0} read={data.read} />;

  const columns: Column<BackupFile>[] = [
    {
      id: "name",
      header: t.files.name,
      sortBy: (f) => nameOf(f.path),
      cell: (f) => {
        const name = path === "/" ? f.path : nameOf(f.path);
        const note =
          f.kind === "link"
            ? t.files.link(f.target ?? "")
            : f.kind === "hardlink"
              ? t.files.same(f.target ?? "")
              : f.kind === "other" && t.files.special;
        return (
          <>
            {f.kind === "directory" ? (
              <button
                type="button"
                onClick={() => onOpen(f.path)}
                className="cursor-pointer break-all text-left font-medium font-mono text-ink text-sm underline-offset-3 hover:underline"
              >
                {name}/
              </button>
            ) : (
              <span className="break-all font-mono text-sm">{name}</span>
            )}
            {note && <span className="block break-all text-muted text-sm">{note}</span>}
          </>
        );
      },
    },
    {
      id: "size",
      header: t.files.size,
      width: "8rem",
      align: "end",
      sortBy: (f) => (f.kind === "file" ? (f.size ?? 0) : -1),
      cell: (f) => (f.kind === "file" ? formatSize(f.size ?? 0, locale) : "–"),
    },
    {
      id: "modified",
      header: t.files.modified,
      width: "12rem",
      sortBy: (f) => f.modified_at ?? "",
      cell: (f) => (f.modified_at ? formatMoment(f.modified_at, locale) : "–"),
    },
    {
      id: "actions",
      header: t.files.actions,
      width: "18rem",
      align: "end",
      cell: (f) =>
        f.kind !== "link" &&
        f.kind !== "other" && (
          <div className="flex flex-wrap items-center justify-end gap-1.5">
            <Button
              size="sm"
              aria-label={t.files.downloadOf(f.path)}
              onClick={() =>
                download(
                  `/api/v1/backups/${encodeURIComponent(b.id)}/files/content?path=${encodeURIComponent(f.path)}`,
                )
              }
            >
              {t.files.download}
            </Button>
            {b.exists && (
              <Button size="sm" aria-label={t.files.backOf(f.path)} onClick={() => onPutBack(f)}>
                {t.files.back}
              </Button>
            )}
          </div>
        ),
    },
  ];
  const here = steps(path);
  return (
    <div className="flex flex-col gap-4">
      {!b.exists && <Notice title={t.files.gone(b.instance)} />}
      <nav aria-label={t.files.where}>
        <ol className="m-0 flex list-none flex-wrap items-center gap-x-1.5 gap-y-1 p-0 text-sm">
          {[{ name: t.files.root, path: "/" }, ...here].map((s, i) => (
            <li key={s.path} className="flex items-center gap-1.5">
              {i > 0 && (
                <span aria-hidden className="text-muted">
                  /
                </span>
              )}
              {s.path === path ? (
                <span aria-current="location" className="break-all py-1 font-medium">
                  {s.name}
                </span>
              ) : (
                <button
                  type="button"
                  onClick={() => onOpen(s.path)}
                  className="cursor-pointer break-all py-1 text-muted underline-offset-3 hover:text-ink hover:underline"
                >
                  {s.name}
                </button>
              )}
            </li>
          ))}
        </ol>
      </nav>
      {!data ? (
        <Skeleton lines={5} />
      ) : data.items.length ? (
        <Table
          key={path}
          label={t.files.list(path)}
          columns={columns}
          rows={data.items}
          rowKey={(f) => f.path}
        />
      ) : (
        <EmptyState title={t.files.empty} />
      )}
      {!!data && data.total > data.items.length && (
        <p className="m-0 text-muted text-sm">{t.files.more(data.items.length, data.total)}</p>
      )}
      <CodeBlock
        label={t.create.command}
        code={`vfctl files ${shortId(b.id)}${path === "/" ? "" : ` ${quoted(path)}`}`}
      />
    </div>
  );
}

/** A backup that says nothing of its files: reading it takes a while, and may cost money. */
function Unread({ b, size, read }: { b: Backup; size: number; read?: number }) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const { data: destinations } = useQuery(destinationsQuery);
  const far = destinations?.items.some((d) => d.name === b.destination && d.s3);
  if (read !== undefined) {
    return (
      <div role="status">
        <Notice title={t.files.reading}>
          {t.files.readingHint(formatSize(read, locale), formatSize(size, locale))}
        </Notice>
      </div>
    );
  }
  const start = async () => {
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.POST("/backups/{id}/files", { params: { path: { id: b.id } } }));
      await client.invalidateQueries({ queryKey: ["backups", "files", b.id] });
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.files.readFailed}>
          {errorText(refusal)}
        </Notice>
      )}
      <Notice
        title={t.files.unread}
        actions={
          <Button variant="primary" busy={busy} onClick={start}>
            {t.files.read}
          </Button>
        }
      >
        {t.files.unreadHint(formatSize(size, locale))}
        {far && <p className="m-0 mt-1">{t.files.billed}</p>}
      </Notice>
    </div>
  );
}

function PutBack({
  b,
  file,
  open,
  onOpenChange,
}: {
  b: Backup;
  file: BackupFile;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const errorText = useErrorText();
  const follow = useFollow();
  const [safety, setSafety] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const body = { file: file.path, safety };
  const plan = useQuery({ ...restorePlanQuery(b.id, body), enabled: open });
  const failure = refusal ?? plan.error;
  const confirm = async () => {
    setBusy(true);
    setRefusal(undefined);
    try {
      const op = await ask(api.POST("/backups/{id}/restore", { params: { path: { id: b.id } }, body }));
      if (!("id" in op)) throw new ApiError("internal");
      onOpenChange(false);
      follow(op);
    } catch (e) {
      setRefusal(e);
    } finally {
      setBusy(false);
    }
  };
  const at = formatAt(b.created_at, locale);
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.files.backTitle(file.path)}
      action={t.files.back}
      onConfirm={confirm}
      busy={busy}
      danger={!safety}
    >
      <div className="flex flex-col gap-3">
        <p className="m-0">
          {(file.kind === "directory" ? t.files.backDirectory : t.files.backFile)(b.instance, at)}
        </p>
        <p className="m-0 text-muted text-sm">{t.files.backWarning}</p>
        <CheckboxField
          label={t.restoring.safety}
          hint={safety ? t.files.safetyHint : undefined}
          error={safety ? undefined : t.restoring.noSafety}
          checked={safety}
          onCheckedChange={setSafety}
        />
        {!!failure && (
          <Notice tone="danger" announce title={t.files.backFailed}>
            {errorText(failure)}
          </Notice>
        )}
        <CodeBlock
          label={t.create.command}
          code={`vfctl restore ${shortId(b.id)} file=${quoted(file.path)}${safety ? "" : " safety=no"}`}
        />
      </div>
    </ConfirmDialog>
  );
}
