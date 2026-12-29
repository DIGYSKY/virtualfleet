import { Button } from "@/components/Button";
import { LogView } from "@/components/LogView";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import type { LogsStatus, useScriptLog } from "./logs";

/** What a script prints, while it runs and after. */
export function ScriptOutput({
  log,
  label,
  ended,
  empty,
}: {
  log: ReturnType<typeof useScriptLog>;
  label: string;
  /** How the script ended. */
  ended: string;
  /** Said while it has printed nothing. */
  empty: string;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const { lines, status, error, retry } = log;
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
    ended,
  };
  return (
    <div className="flex flex-col gap-3">
      <span role="status" className="text-muted">
        {notes[status]}
      </span>
      <LogView label={label} lines={lines} times empty={empty} />
    </div>
  );
}
