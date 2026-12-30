import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, useEffect, useId, useState } from "react";
import { ApiError, api, ask, type Backup } from "@/api/client";
import { groupsQuery, instancesQuery, restorePlanQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { useSettled } from "@/lib/useSettled";
import { useErrorText, useFollow } from "./actions";
import { holds, loadable, shortId } from "./backups";
import { nameMistake } from "./draft";
import { GroupField } from "./GroupField";

/** In a new instance, in place of the one that was saved, or only its database in one that runs. */
type Way = "beside" | "place" | "export";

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
  const [way, setWay] = useState<Way>("beside");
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
            variant={way === "beside" ? "primary" : "danger"}
            busy={busy}
            disabled={!ready}
            focusableWhenDisabled
          >
            {{ beside: t.restoring.submit, place: t.restoring.replace, export: t.restoring.load }[way]}
          </Button>
        </>
      }
    >
      <RestoreForm
        key={backup.id}
        id={id}
        b={backup}
        way={way}
        setWay={setWay}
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
  way,
  setWay,
  setBusy,
  setReady,
  ready,
  close,
}: {
  id: string;
  b: Backup;
  way: Way;
  setWay: (way: Way) => void;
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

  const database = loadable(b);
  const bases = (instances?.items ?? []).filter((i) => database && holds(i, database));
  const [chosen, setChosen] = useState("");
  const into = chosen || (bases.some((i) => i.name === b.instance) ? b.instance : (bases[0]?.name ?? ""));
  const beside = way === "beside";
  // What it holds today is replaced.
  const target = way === "export" ? into : b.instance;

  const taken = !beside ? "" : nameMistake(name, instances?.items ?? [], t);
  // The server puts it in the default group when its own is gone.
  const usual = !groups || groups.items.some((g) => g.name === b.group) ? b.group : "default";
  const moved = !!group && group !== usual;
  const body = beside
    ? { name, ...(moved && { group }) }
    : { safety, ...(way === "export" && { export: true, into }) };
  const asked = useSettled(JSON.stringify(body));
  const wrong = !!taken || !target;
  const plan = useQuery({ ...restorePlanQuery(b.id, JSON.parse(asked)), enabled: !wrong });
  const current = asked === JSON.stringify(body) && plan.isSuccess && !plan.isPlaceholderData;
  const sure = beside || safety || typed === target;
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
          body: { ...body, ...(!beside && { restart: true }) },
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
    beside && (b.exists || name !== b.instance) && `as=${name || "…"}`,
    beside && moved && `group=${group}`,
    way === "export" && `export=yes into=${into || "…"}`,
    !beside && !safety && "safety=no",
  ];
  return (
    <form id={id} noValidate onSubmit={submit} className="flex flex-col gap-4">
      {refusal !== undefined && (
        <Notice tone="danger" announce title={t.restoring.failed}>
          {errorText(refusal)}
        </Notice>
      )}
      {b.exists || database ? (
        <div className="flex flex-col gap-1.25">
          <SegmentedControl
            label={t.restoring.where}
            look="separate"
            value={way}
            onValueChange={(next) => {
              setTyped("");
              setWay(next);
            }}
            segments={[
              { value: "beside" as Way, label: t.restoring.beside },
              ...(b.exists ? [{ value: "place" as Way, label: t.restoring.inPlace(b.instance) }] : []),
              ...(database ? [{ value: "export" as Way, label: t.restoring.onlyExport }] : []),
            ]}
          />
          <p className="m-0 text-muted text-sm">
            {
              {
                beside: t.restoring.besideHint,
                place: t.restoring.inPlaceHint,
                export: t.restoring.onlyExportHint,
              }[way]
            }
          </p>
        </div>
      ) : (
        <p className="m-0">{t.restoring.gone(b.instance)}</p>
      )}
      {way === "export" &&
        (bases.length ? (
          <SelectField
            label={t.restoring.into}
            options={bases.map((i) => ({ value: i.name, label: `${i.name} (${i.image})` }))}
            value={into}
            onValueChange={(next) => {
              setTyped("");
              setChosen(next);
            }}
          />
        ) : (
          <Notice title={t.restoring.noDatabase} />
        ))}
      {!beside && !!target && (
        <>
          <Notice
            tone="warning"
            title={(way === "export" ? t.restoring.replacesBase : t.restoring.replaces)(target, at)}
          >
            {way === "export" ? t.restoring.replacesBaseHint : t.restoring.replacesHint}
            {!!plan.data?.interrupts?.filter((n) => n !== target).length && (
              <p className="m-0 mt-1">
                {t.restoring.stops(plan.data.interrupts.filter((n) => n !== target))}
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
              label={t.confirm.typeName(target)}
              mono
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              value={typed}
              onValueChange={setTyped}
            />
          )}
        </>
      )}
      {beside && (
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
