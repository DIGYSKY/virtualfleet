import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, useId, useRef, useState } from "react";
import { ApiError, api, ask, type Instance, type Operation } from "@/api/client";
import { instanceQuery, instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useErrorText, useFollow } from "./actions";
import { fullName, nameMistake } from "./draft";
import { GroupField } from "./GroupField";
import { childrenOf, shortName } from "./instances";

type Props = { target: Instance; open: boolean; onOpenChange: (open: boolean) => void };

/** Copies a stopped instance. */
export function CloneDialog({ target, open, onOpenChange }: Props) {
  const { t } = useI18n();
  const formId = useId();
  const first = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const { data: instances } = useQuery(instancesQuery);
  // The page behind follows its state.
  const i = instances?.items.find((one) => one.name === target.name && one.type === target.type) ?? target;
  const stopped = i.state === "stopped" || i.state === "failed";
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.clone.title(target.name)}
      initialFocus={first}
      busy={busy}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            busy={busy}
            disabled={!stopped}
            focusableWhenDisabled
          >
            {t.clone.submit}
          </Button>
        </>
      }
    >
      <CloneForm
        i={i}
        stopped={stopped}
        formId={formId}
        first={first}
        busy={busy}
        setBusy={setBusy}
        close={() => onOpenChange(false)}
      />
    </Dialog>
  );
}

// Its own component, so that what was typed is forgotten when the dialog closes.
function CloneForm({
  i,
  stopped,
  formId,
  first,
  busy,
  setBusy,
  close,
}: {
  i: Instance;
  stopped: boolean;
  formId: string;
  first: React.RefObject<HTMLInputElement | null>;
  busy: boolean;
  setBusy: (busy: boolean) => void;
  close: () => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const router = useRouter();
  const errorText = useErrorText();
  const follow = useFollow();
  const { data: instances } = useQuery(instancesQuery);
  const { data: detail } = useQuery(instanceQuery(i.name));
  const [name, setName] = useState(`${shortName(i)}-${t.clone.suffix}`);
  const [group, setGroup] = useState(i.group);
  const [tried, setTried] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();

  const parent = i.parent ?? "";
  const full = fullName({ name, parent });
  const stops = childrenOf(i, instances?.items).filter((c) => c.state === "running");
  const taken = nameMistake(name, instances?.items ?? [], t, parent);
  const s = detail?.settings;
  const folders = (s?.volumes ?? []).map((v) => v.source).filter((source) => source?.startsWith("/"));
  const notes = [
    t.clone.body[i.type],
    s?.ports?.some((p) => p.host) && t.clone.ports[i.type],
    !!(s?.pci?.length || s?.usb?.length) && t.clone.devices,
    folders.length > 0 && t.clone.folders(folders.join(", ")),
  ].filter(Boolean);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (taken) {
      first.current?.focus();
      return;
    }
    if (!stopped || busy) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      const asked = await ask(
        api.POST("/instances/{name}/clone", {
          params: { path: { name: i.name } },
          body: { name: full, ...(group && { group }) },
        }),
      );
      if (!("id" in asked)) throw new ApiError("internal");
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
      close();
      router.history.push(`/instances/${encodeURIComponent(full)}`);
      follow(asked);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const stop = async () => {
    setStopping(true);
    setRefusal(undefined);
    try {
      const asked = await ask(api.POST("/instances/{name}/stop", { params: { path: { name: i.name } } }));
      await follow(asked as Operation);
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setStopping(false);
    }
  };

  return (
    <form id={formId} noValidate onSubmit={submit} className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.clone.refused}>
          {errorText(refusal)}
        </Notice>
      )}
      {!stopped && (
        <Notice
          tone="warning"
          title={t.clone.running(i.name)}
          actions={
            <Button busy={stopping} onClick={stop}>
              {stopping ? t.clone.stopping : t.clone.stop}
            </Button>
          }
        >
          {t.clone.runningHint} {stops.length > 0 && t.inside.stops(stops.map((c) => c.name))}
        </Notice>
      )}
      <TextField
        ref={first}
        label={t.clone.name}
        hint={parent ? t.inside.nameHint(parent) : t.create.nameHint}
        error={tried || (name && taken) ? taken : undefined}
        mono
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        value={name}
        onValueChange={setName}
      />
      <GroupField label={t.create.group} value={group} onValueChange={setGroup} />
      {notes.map((note) => (
        <p key={String(note)} className="m-0 text-muted text-sm">
          {note}
        </p>
      ))}
      <CodeBlock
        label={t.create.command}
        code={`vfctl clone ${i.name} ${name ? full : "NAME"}${group && group !== i.group ? ` group=${group}` : ""}`}
      />
    </form>
  );
}
