import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type InstanceDetail, type ScriptRun } from "@/api/client";
import { instancesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { runLooks } from "@/app/library";
import { type LogsStatus, useScriptLog } from "@/app/logs";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { Dialog } from "@/components/Dialog";
import { LogView } from "@/components/LogView";
import { Notice } from "@/components/Notice";
import { StateBadge } from "@/components/State";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";

/** What the scripts of its creation did in a VM. */
export function InstanceScripts({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const [shown, setShown] = useState<number>();
  const [open, setOpen] = useState(false);
  const run = i.scripts?.find((r) => r.number === shown);
  return (
    <Card title={t.library.ran}>
      <ol className="m-0 list-none p-0">
        {i.scripts?.map((r) => (
          <li
            key={r.number}
            className="flex flex-wrap items-center gap-x-3.5 gap-y-1 border-line border-t py-2 first:border-t-0"
          >
            <span className="min-w-0 flex-1 basis-40 break-words">
              {r.script}
              {(r.error || r.status === "skipped") && (
                <span className="block text-muted text-sm">{r.error || t.library.skipped}</span>
              )}
            </span>
            <StateBadge state={runLooks[r.status]}>{t.library.status[r.status]}</StateBadge>
            <Button
              size="sm"
              aria-label={t.library.logOf(r.script)}
              disabled={r.status === "waiting" || r.status === "skipped"}
              onClick={() => {
                setShown(r.number);
                setOpen(true);
              }}
            >
              {t.library.log}
            </Button>
          </li>
        ))}
      </ol>
      <Dialog open={open} onOpenChange={setOpen} size="workspace" title={t.library.logOf(run?.script ?? "")}>
        {/* A new try has a new log. */}
        {run && <ScriptLog key={`${run.number} ${run.started_at}`} vm={i.name} run={run} />}
      </Dialog>
    </Card>
  );
}

function ScriptLog({ vm, run }: { vm: string; run: ScriptRun }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const { lines, status, error, retry } = useScriptLog(vm, run.number);
  if (status === "refused") {
    return (
      <Notice tone="danger" title={t.library.logRefused} actions={<Button onClick={retry}>{t.retry}</Button>}>
        {error && errorText(error)}
      </Notice>
    );
  }
  const notes: Record<Exclude<LogsStatus, "refused">, string> = {
    connecting: t.logs.connecting,
    lost: t.library.logLost,
    open: t.logs.live,
    ended: t.library.status[run.status],
  };
  return (
    <div className="flex flex-col gap-3">
      <span role="status" className="text-muted">
        {notes[status]}
      </span>
      <LogView label={t.library.logOf(run.script)} lines={lines} times empty={t.library.logEmpty} />
    </div>
  );
}

/** A script that failed can run again: the ones that succeeded do not. */
export function ScriptFailure({ i, busy }: { i: InstanceDetail; busy: boolean }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { denied } = useRights();
  const [asking, setAsking] = useState(false);
  const failed = i.scripts?.find((r) => r.status === "failed");
  if (!failed) return null;
  const again = async () => {
    setAsking(true);
    try {
      await ask(api.POST("/instances/{name}/scripts/retry", { params: { path: { name: i.name } } }));
      toast.success(t.library.retried);
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
    } catch (failure) {
      toast.failure(t.library.retryFailed, errorText(failure));
    } finally {
      setAsking(false);
    }
  };
  return (
    <Notice
      tone="danger"
      title={t.library.failed(failed.script)}
      actions={
        <Button
          busy={asking}
          disabled={busy || i.state !== "running"}
          denied={denied("operator")}
          onClick={again}
        >
          {t.library.retry}
        </Button>
      }
    >
      <span className="break-words">{failed.error}</span>
      <p className="m-0 mt-1">{t.library.failedHint}</p>
    </Notice>
  );
}
