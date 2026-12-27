import { ChevronDown, ChevronUp, Download } from "lucide-react";
import { type KeyboardEvent, useMemo, useState } from "react";
import type { InstanceDetail } from "@/api/client";
import { useErrorText } from "@/app/actions";
import { keptLines, type LogsStatus, logsFile, useLogs } from "@/app/logs";
import { Button, buttonClass, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import { CheckboxField, SearchField } from "@/components/Field";
import { LogView, toFind } from "@/components/LogView";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

/** What the program of a container writes, or the serial console of a VM, as it comes. */
export function InstanceLogs({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const vm = i.type === "vm"; // its lines have neither a time nor a source
  const type = i.ownership === "managed" ? undefined : i.type;
  const { lines, status, error, retry } = useLogs(i.name, type);
  const [times, setTimes] = useState(true);
  const [text, setText] = useState("");
  const [only, setOnly] = useState(false);
  const [current, setCurrent] = useState<number>();

  const find = useMemo(() => toFind(text), [text]);
  const found = useMemo(() => (find ? lines.filter((l) => l.text.search(find) >= 0) : []), [lines, find]);
  const at = found.findIndex((l) => l.id === current);
  // From the last line to the first one, and back.
  const go = (step: 1 | -1) => {
    const from = at < 0 && step < 0 ? 0 : at;
    setCurrent(found[(from + step + found.length) % found.length]?.id);
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== "Enter" || !found.length) return;
    e.preventDefault();
    go(e.shiftKey ? -1 : 1);
  };

  if (status === "refused") {
    return (
      <Notice tone="danger" title={t.logs.refused} actions={<Button onClick={retry}>{t.retry}</Button>}>
        {error && <p className="m-0 break-words">{errorText(error)}</p>}
        {vm && <p className="m-0 mt-1">{t.logs.recorded}</p>}
      </Notice>
    );
  }
  const states: Record<Exclude<LogsStatus, "refused">, string> = {
    connecting: t.logs.connecting,
    lost: t.logs.lost,
    ended: t.logs.waiting,
    open: i.state === "running" ? t.logs.live : t.logs.waiting,
  };
  const filtered = only && !!find;
  return (
    <Card
      title={vm ? t.logs.serial : t.logs.title}
      note={<span role="status">{states[status]}</span>}
      actions={
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div className="flex flex-wrap items-center gap-1">
            <SearchField
              label={t.logs.find}
              value={text}
              onValueChange={(next) => {
                setText(next);
                setCurrent(undefined);
              }}
              onKeyDown={onKeyDown}
              className="w-64 max-w-full"
            />
            {find && (
              <>
                <span role="status" className="min-w-20 px-1.5 text-center text-muted text-sm">
                  {t.logs.found(found.length, at + 1)}
                </span>
                <IconButton label={t.logs.previous} size="sm" disabled={!found.length} onClick={() => go(-1)}>
                  <ChevronUp aria-hidden size={18} />
                </IconButton>
                <IconButton label={t.logs.next} size="sm" disabled={!found.length} onClick={() => go(1)}>
                  <ChevronDown aria-hidden size={18} />
                </IconButton>
              </>
            )}
          </div>
          {find && <CheckboxField label={t.logs.onlyFound} checked={only} onCheckedChange={setOnly} />}
          {!vm && <CheckboxField label={t.logs.times} checked={times} onCheckedChange={setTimes} />}
          <a
            href={logsFile(i.name, type)}
            download
            title={t.logs.download}
            aria-label={t.logs.download}
            className={buttonClass("secondary", "sm")}
          >
            <Download aria-hidden size={16} />
          </a>
        </div>
      }
    >
      <LogView
        label={t.logs.of(i.name)}
        lines={filtered ? found : lines}
        times={times}
        find={find}
        current={current}
        empty={
          filtered && lines.length
            ? t.logs.noneFound
            : status === "connecting"
              ? t.logs.connecting
              : vm
                ? t.logs.silent
                : t.logs.empty
        }
      />
      <p className="m-0 mt-2.5 text-muted text-sm">
        {lines.length >= keptLines ? t.logs.cut(keptLines) : vm ? t.logs.recorded : t.logs.hint}
      </p>
    </Card>
  );
}
