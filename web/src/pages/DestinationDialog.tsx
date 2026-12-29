import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type BackupDestination } from "@/api/client";
import { useErrorText } from "@/app/actions";
import {
  checkDestination,
  type DestinationForm,
  destinationCommand,
  destinationForm,
  toPlace,
} from "@/app/backups";
import { focusFirstError } from "@/app/passwords";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { PasswordField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";

/** Adds a directory or an S3 storage, or changes the settings of such a storage. */
export function DestinationDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: BackupDestination;
  known: readonly string[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [f, setForm] = useState<DestinationForm>(() => destinationForm(edited));
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const set = (next: Partial<DestinationForm>) => setForm((now) => ({ ...now, ...next }));
  const found = checkDestination(f, edited ? undefined : known, t);
  const wrong = tried ? found : {};
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(found).length) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.PUT("/backup-destinations/{name}", { params: { path: { name: f.name } }, body: toPlace(f) }),
      );
      client.invalidateQueries({ queryKey: ["backups"] });
      onOpenChange(false);
      toast.success(edited ? t.destinations.changed(f.name) : t.destinations.added(f.name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;
  const text = (key: "name" | "path" | "endpoint" | "bucket" | "prefix" | "region" | "accessKey") => ({
    ...plain,
    error: wrong[key],
    value: f[key],
    onValueChange: (value: string) => set({ [key]: value.trim() }),
  });
  const pair = "grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3.5";
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? t.destinations.editTitle(edited.name) : t.destinations.add}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {edited ? t.destinations.save : t.destinations.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        {!edited && (
          <>
            <SegmentedControl
              label={t.destinations.kind}
              look="separate"
              value={f.kind}
              onValueChange={(kind) => set({ kind })}
              segments={[
                { value: "directory", label: t.destinations.kinds.directory },
                { value: "s3", label: t.destinations.kinds.s3 },
              ]}
            />
            <TextField {...text("name")} label={t.destinations.name} hint={t.create.nameHint} />
          </>
        )}
        {f.kind === "directory" ? (
          <TextField {...text("path")} label={t.destinations.path} hint={t.destinations.pathHint} />
        ) : (
          <>
            <TextField
              {...text("endpoint")}
              label={t.destinations.endpoint}
              hint={/^http:/i.test(f.endpoint) ? t.destinations.noTls : t.destinations.endpointHint}
              placeholder="https://s3.example.org"
            />
            <div className={pair}>
              <TextField {...text("bucket")} label={t.destinations.bucket} hint={t.destinations.bucketHint} />
              <TextField {...text("prefix")} label={t.destinations.prefix} hint={t.destinations.prefixHint} />
            </div>
            <TextField {...text("region")} label={t.destinations.region} hint={t.destinations.regionHint} />
            <TextField
              {...text("accessKey")}
              label={t.destinations.accessKey}
              hint={edited ? t.destinations.keysKept : undefined}
            />
            <PasswordField
              label={t.destinations.secretKey}
              hint={t.destinations.secretKeyHint}
              error={wrong.secretKey}
              value={f.secretKey}
              onValueChange={(secretKey) => set({ secretKey: secretKey.trim() })}
            />
            <TextField
              label={t.destinations.limit}
              hint={t.destinations.limitHint}
              unit={t.destinations.limitUnit}
              error={wrong.limit}
              inputMode="numeric"
              autoComplete="off"
              maxLength={6}
              value={f.limit}
              onValueChange={(limit) => set({ limit: limit.trim() })}
            />
          </>
        )}
        {refusal !== undefined && (
          <Notice
            tone="danger"
            announce
            title={edited ? t.destinations.changeFailed : t.destinations.addFailed}
          >
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock label={t.create.command} code={destinationCommand(f)} />
      </form>
    </Dialog>
  );
}
