import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { api, ask, type Entrypoint, type EntrypointChange } from "@/api/client";
import { entrypointQuery, entrypointsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { TextAreaField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { useErrorText } from "./actions";
import { useRights } from "./rights";

const longest = 500;

function useMaintenance(e: Entrypoint) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const change = async (body: Pick<EntrypointChange, "maintenance" | "message">) => {
    setBusy(true);
    try {
      const after = await ask(api.PATCH("/entrypoints/{name}", { params: { path: { name: e.name } }, body }));
      client.setQueryData(entrypointQuery(e.name).queryKey, after as Entrypoint);
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      toast.success((body.maintenance ? t.maintenance.started : t.maintenance.over)(e.name));
      return true;
    } catch (error) {
      toast.failure(t.maintenance.failed(e.name), errorText(error));
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { change, busy };
}

/** Says that the visitors only see a page, and how to let them in again. */
export function MaintenanceNotice({ e, onChange }: { e: Entrypoint; onChange: () => void }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const { change, busy } = useMaintenance(e);
  if (!e.maintenance) return null;
  return (
    <Notice
      tone="warning"
      title={t.maintenance.on}
      actions={
        <>
          <Button denied={denied("admin")} onClick={onChange}>
            {t.maintenance.change}
          </Button>
          <Button
            variant="primary"
            busy={busy}
            denied={denied("admin")}
            onClick={() => change({ maintenance: false })}
          >
            {t.maintenance.end}
          </Button>
        </>
      }
    >
      <span className="whitespace-pre-line break-words">{e.message || t.maintenance.usual}</span>
    </Notice>
  );
}

export function MaintenanceDialog({
  e,
  open,
  onOpenChange,
}: {
  e: Entrypoint;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const { change, busy } = useMaintenance(e);
  const [typed, setTyped] = useState<string>();
  const message = typed ?? e.message ?? "";
  const tooLong = [...message.trim()].length > longest;
  const close = (next: boolean) => {
    if (!next) setTyped(undefined);
    onOpenChange(next);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!tooLong && (await change({ maintenance: true, message: message.trim() }))) close(false);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      busy={busy}
      title={e.maintenance ? t.maintenance.change : t.maintenance.question(e.name)}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button type="submit" form="maintenance" variant="primary" busy={busy}>
            {e.maintenance ? t.settings.save : t.maintenance.start}
          </Button>
        </>
      }
    >
      <form id="maintenance" noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className="m-0">{t.maintenance.what}</p>
        <TextAreaField
          label={t.maintenance.message}
          hint={t.maintenance.messageHint}
          error={tooLong ? t.maintenance.tooLong(longest) : undefined}
          optional
          rows={3}
          placeholder={t.maintenance.usual}
          value={message}
          onValueChange={setTyped}
        />
        <CodeBlock
          label={t.traffic.commands}
          code={`vfctl set entrypoint ${quote(e.name)} maintenance=on ${quote(`message=${message.trim()}`)}`}
        />
      </form>
    </Dialog>
  );
}
