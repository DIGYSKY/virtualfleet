import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Schemas } from "@/api/client";
import { settingsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { Fields } from "@/app/CreateEntrypoint";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SelectField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

const intervals = [1, 5, 15, 30, 60];

/** The sign of life that a monitor outside the node expects: a node that is off cannot warn. */
export function HeartbeatCard() {
  const { t, locale } = useI18n();
  const settings = useQuery(settingsQuery);
  const sign = settings.data?.heartbeat;
  // The window keeps its content while it closes.
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = () => {
    setRound(round + 1);
    setOpen(true);
  };
  const stop = useRemoval<Schemas["Heartbeat"]>({
    call: () => ask(api.PATCH("/settings", { body: { heartbeat: { url: "" } } })),
    done: () => t.heartbeat.stopped,
    failed: () => t.heartbeat.stopFailed,
    refresh: [settingsQuery.queryKey],
  });
  const on = !!sign?.host;
  return (
    <>
      {settings.isError && <LoadFailure error={settings.error} retry={settings.refetch} />}
      <Card
        title={t.heartbeat.title}
        note={t.heartbeat.note}
        actions={
          sign &&
          (on ? (
            <>
              <Button onClick={edit}>{t.heartbeat.edit}</Button>
              <Button className="text-danger!" onClick={() => stop.ask(sign)}>
                {t.heartbeat.stop}
              </Button>
            </>
          ) : (
            <Button onClick={edit}>{t.heartbeat.start}</Button>
          ))
        }
      >
        {settings.isPending ? (
          <Skeleton lines={2} />
        ) : !sign ? null : !on ? (
          <p className="m-0 text-muted">{t.heartbeat.off}</p>
        ) : (
          <>
            <p className="m-0 break-words">{t.heartbeat.calls(sign.host, sign.every_minutes)}</p>
            {sign.error ? (
              <div className="mt-3">
                <Notice
                  tone="danger"
                  title={t.heartbeat.failing(sign.failing_since ? formatAt(sign.failing_since, locale) : "")}
                >
                  <span className="break-words">{sign.error}</span>
                </Notice>
              </div>
            ) : (
              sign.sent_at && (
                <p className="m-0 mt-1 text-muted text-sm">
                  {t.heartbeat.sent(formatAt(sign.sent_at, locale))}
                </p>
              )
            )}
          </>
        )}
      </Card>
      {sign && <HeartbeatDialog key={round} open={open} onOpenChange={setOpen} saved={sign} />}
      <ConfirmDialog {...stop.dialog} title={t.heartbeat.stopTitle} action={t.heartbeat.stop}>
        {t.heartbeat.stopBody}
      </ConfirmDialog>
    </>
  );
}

function HeartbeatDialog({
  open,
  onOpenChange,
  saved,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saved: Schemas["Heartbeat"];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [url, setUrl] = useState("");
  const [every, setEvery] = useState(saved.every_minutes);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const kept = !!saved.host;
  const address = url.trim();
  const wrong =
    !(kept && !address) && !/^https?:\/\/[^\s/]+(\/\S*)?$/i.test(address) ? t.heartbeat.badUrl : undefined;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (wrong) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.PATCH("/settings", {
          body: { heartbeat: { every_minutes: every, ...(address && { url: address }) } },
        }),
      );
      client.invalidateQueries({ queryKey: settingsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.heartbeat.saved);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  // The one that was given on the command line stays in the list.
  const options = [...new Set([...intervals, saved.every_minutes])]
    .sort((a, b) => a - b)
    .map((n) => ({ value: String(n), label: t.heartbeat.minutes(n) }));
  const command = [
    "vfctl settings",
    ...(address || !kept ? ["heartbeat-file=…"] : []),
    `heartbeat-every=${every}m`,
  ].join(" ");
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={t.heartbeat.title}
      description={t.heartbeat.checked}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.heartbeat.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          <TextField
            label={t.heartbeat.url}
            hint={kept ? t.heartbeat.urlKept : t.heartbeat.urlHint}
            optional={kept}
            error={tried ? wrong : undefined}
            type="url"
            inputMode="url"
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={url}
            onValueChange={setUrl}
          />
          <SelectField
            label={t.heartbeat.every}
            hint={t.heartbeat.everyHint}
            options={options}
            value={String(every)}
            onValueChange={(next) => setEvery(Number(next))}
          />
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.heartbeat.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock label={t.create.command} code={command} />
        </Fields>
      </form>
    </Dialog>
  );
}
