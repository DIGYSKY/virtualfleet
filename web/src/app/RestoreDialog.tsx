import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, useEffect, useId, useState } from "react";
import { ApiError, api, ask, type Backup } from "@/api/client";
import { groupsQuery, instancesQuery, restorePlanQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { useSettled } from "@/lib/useSettled";
import { useErrorText, useFollow } from "./actions";
import { shortId } from "./backups";
import { nameMistake } from "./draft";
import { GroupField } from "./GroupField";

/**
 * Gives the data of a backup back. What an instance holds is only replaced when the
 * person has chosen it: a new instance comes first.
 */
export function RestoreDialog({
  backup,
  open,
  onOpenChange,
}: {
  backup: Backup;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const id = useId();
  const [busy, setBusy] = useState(false);
  const [inPlace, setInPlace] = useState(false);
  const [ready, setReady] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={t.restoring.title(backup.instance)}
      description={t.restoring.from(formatAt(backup.created_at, locale), backup.destination)}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={id}
            variant={inPlace ? "danger" : "primary"}
            busy={busy}
            disabled={!ready}
            focusableWhenDisabled
          >
            {inPlace ? t.restoring.replace : t.restoring.submit}
          </Button>
        </>
      }
    >
      <RestoreForm
        key={backup.id}
        id={id}
        b={backup}
        inPlace={inPlace}
        setInPlace={setInPlace}
        setBusy={setBusy}
        setReady={setReady}
        ready={ready}
        close={() => onOpenChange(false)}
      />
    </Dialog>
  );
}

function RestoreForm({
  id,
  b,
  inPlace,
  setInPlace,
  setBusy,
  setReady,
  ready,
  close,
}: {
  id: string;
  b: Backup;
  inPlace: boolean;
  setInPlace: (inPlace: boolean) => void;
  setBusy: (busy: boolean) => void;
  setReady: (ready: boolean) => void;
  ready: boolean;
  close: () => void;
}) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const router = useRouter();
  const errorText = useErrorText();
  const follow = useFollow();
  const { data: instances } = useQuery(instancesQuery);
  const { data: groups } = useQuery(groupsQuery);
  const [name, setName] = useState(b.exists ? `${b.instance}-${t.restoring.suffix}` : b.instance);
  const [group, setGroup] = useState("");
  const [safety, setSafety] = useState(true);
  const [typed, setTyped] = useState("");
  const [refusal, setRefusal] = useState<unknown>();

  const taken = inPlace ? "" : nameMistake(name, instances?.items ?? [], t);
  // The server puts it in the default group when its own is gone.
  const usual = !groups || groups.items.some((g) => g.name === b.group) ? b.group : "default";
  const moved = !!group && group !== usual;
  const body = inPlace ? { safety } : { name, ...(moved && { group }) };
  const asked = useSettled(JSON.stringify(body));
  const wrong = !!taken;
  const plan = useQuery({ ...restorePlanQuery(b.id, JSON.parse(asked)), enabled: !wrong });
  const current = asked === JSON.stringify(body) && plan.isSuccess && !plan.isPlaceholderData;
  const sure = !inPlace || safety || typed === b.instance;
  const now = !wrong && current && sure;
  useEffect(() => setReady(now), [now, setReady]);
  const at = formatAt(b.created_at, locale);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!now || !ready) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      const op = await ask(
        api.POST("/backups/{id}/restore", {
          params: { path: { id: b.id } },
          // The window has said that it stops.
          body: { ...body, ...(inPlace && { restart: true }) },
        }),
      );
      if (!("id" in op)) throw new ApiError("internal");
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
      close();
      router.history.push(`/instances/${encodeURIComponent(op.instance)}`);
      follow(op);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const words = [
    `vfctl restore ${shortId(b.id)}`,
    !inPlace && (b.exists || name !== b.instance) && `as=${name || "…"}`,
    !inPlace && moved && `group=${group}`,
    inPlace && !safety && "safety=no",
  ];
  return (
    <form id={id} noValidate onSubmit={submit} className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.restoring.failed}>
          {errorText(refusal)}
        </Notice>
      )}
      {b.exists ? (
        <div className="flex flex-col gap-1.25">
          <SegmentedControl
            label={t.restoring.where}
            look="separate"
            value={inPlace ? "place" : "beside"}
            onValueChange={(next) => setInPlace(next === "place")}
            segments={[
              { value: "beside", label: t.restoring.beside },
              { value: "place", label: t.restoring.inPlace(b.instance) },
            ]}
          />
          <p className="m-0 text-muted text-sm">
            {inPlace ? t.restoring.inPlaceHint : t.restoring.besideHint}
          </p>
        </div>
      ) : (
        <p className="m-0">{t.restoring.gone(b.instance)}</p>
      )}
      {inPlace ? (
        <>
          <Notice tone="warning" title={t.restoring.replaces(b.instance, at)}>
            {t.restoring.replacesHint}
            {!!plan.data?.interrupts?.filter((n) => n !== b.instance).length && (
              <p className="m-0 mt-1">
                {t.restoring.stops(plan.data.interrupts.filter((n) => n !== b.instance))}
              </p>
            )}
          </Notice>
          <CheckboxField
            label={t.restoring.safety}
            hint={safety ? t.restoring.safetyHint : undefined}
            error={safety ? undefined : t.restoring.noSafety}
            checked={safety}
            onCheckedChange={setSafety}
          />
          {!safety && (
            <TextField
              label={t.confirm.typeName(b.instance)}
              mono
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              value={typed}
              onValueChange={setTyped}
            />
          )}
        </>
      ) : (
        <>
          <TextField
            label={t.restoring.name}
            hint={t.create.nameHint}
            error={taken || undefined}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={name}
            onValueChange={(next) => setName(next.trim())}
          />
          <GroupField
            label={t.restoring.group}
            value={group || usual || "default"}
            onValueChange={setGroup}
          />
        </>
      )}
      <div role="status" className="flex flex-col gap-4 empty:hidden">
        {!wrong && plan.isError && (
          <Notice tone="danger" title={t.restoring.refused}>
            {errorText(plan.error)}
          </Notice>
        )}
        {!wrong && !!plan.data?.warnings?.length && (
          <Notice tone="warning" title={t.restoring.server}>
            <ul className="m-0 pl-4">
              {plan.data.warnings.map((w) => (
                <li key={w} className="break-words">
                  {w}
                </li>
              ))}
            </ul>
          </Notice>
        )}
      </div>
      <p className="m-0 text-muted text-sm">{t.restoring.checks}</p>
      <CodeBlock label={t.create.command} code={words.filter(Boolean).join(" ")} />
    </form>
  );
}
