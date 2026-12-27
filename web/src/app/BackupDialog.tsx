import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";
import { api, ask, type BackupMode } from "@/api/client";
import { destinationsQuery, instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { SelectField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { useErrorText } from "./actions";
import { canBeSaved } from "./backups";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Without it, the person chooses. */
  name?: string;
};

/** Never the name of an instance. */
const stateOf = "/state";

/** Saves an instance now, or what VirtualFleet itself knows. */
export function BackupDialog({ open, onOpenChange, name }: Props) {
  const { t } = useI18n();
  const id = useId();
  const [busy, setBusy] = useState(false);
  const destinations = useQuery({ ...destinationsQuery, enabled: open });
  const ready = !!destinations.data?.items.length;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={name ? `${t.backups.start} ${name}` : t.backups.startTitle}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          {ready && (
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.backups.start}
            </Button>
          )}
        </>
      }
    >
      {ready ? (
        <BackupForm id={id} name={name} setBusy={setBusy} close={() => onOpenChange(false)} />
      ) : destinations.data ? (
        <EmptyState
          title={t.backups.noDestination}
          action={
            <Link href="/backups?view=destinations" className="font-semibold text-accent">
              {t.destinations.add}
            </Link>
          }
        >
          {t.backups.noDestinationHint}
        </EmptyState>
      ) : (
        <Skeleton />
      )}
    </Dialog>
  );
}

function BackupForm({
  id,
  name,
  setBusy,
  close,
}: {
  id: string;
  name?: string;
  setBusy: (busy: boolean) => void;
  close: () => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: instances } = useQuery(instancesQuery);
  const { data: destinations } = useQuery(destinationsQuery);
  const items = (instances?.items ?? []).filter(canBeSaved);
  const usable = destinations?.items ?? [];
  const [chosen, setChosen] = useState(name ?? "");
  const [to, setTo] = useState("");
  const [mode, setMode] = useState<BackupMode>("pause");
  const [refusal, setRefusal] = useState<unknown>();
  const what = chosen || items[0]?.name || stateOf;
  const isState = what === stateOf;
  const type = items.find((i) => i.name === what)?.type;
  const destination = to || (usable.find((d) => !d.problem) ?? usable[0])?.name || "";

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setRefusal(undefined);
    try {
      if (isState) await ask(api.POST("/state", { body: { destination } }));
      else {
        await ask(
          api.POST("/instances/{name}/backups", {
            params: { path: { name: what } },
            body: { destination, ...(type === "ctr" && { mode }) },
          }),
        );
      }
      client.invalidateQueries({ queryKey: ["backups"] });
      toast.success(t.backups.asked(isState ? t.backups.state : what));
      close();
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const words = [
    isState ? "vfctl backup-state" : `vfctl backup ${what}`,
    `to=${destination}`,
    type === "ctr" && mode !== "pause" && `mode=${mode}`,
  ];
  return (
    <form id={id} onSubmit={submit} className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.backups.startFailed}>
          {errorText(refusal)}
        </Notice>
      )}
      {!name && (
        <SelectField
          label={t.backups.what}
          options={[
            ...items.map((i) => ({ value: i.name, label: i.name })),
            { value: stateOf, label: t.backups.state },
          ]}
          value={what}
          onValueChange={setChosen}
        />
      )}
      <SelectField
        label={t.backups.to}
        options={usable.map((d) => ({
          value: d.name,
          label: d.problem ? `${d.name} (${t.destinations.unavailable})` : d.name,
        }))}
        value={destination}
        onValueChange={setTo}
      />
      {type === "ctr" && (
        <SelectField
          label={t.backups.mode}
          hint={t.backups.modeHints[mode]}
          options={(["pause", "stop", "live"] as const).map((value) => ({
            value,
            label: t.backups.modes[value],
          }))}
          value={mode}
          onValueChange={setMode}
        />
      )}
      <p className="m-0 text-muted text-sm">
        {isState ? t.backups.stateHint : type === "vm" ? t.backups.vmHint : t.backups.folders}
      </p>
      <CodeBlock label={t.create.command} code={words.filter(Boolean).join(" ")} />
    </form>
  );
}
