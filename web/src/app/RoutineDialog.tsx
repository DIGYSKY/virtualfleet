import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Routine } from "@/api/client";
import { instancesQuery, routinesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, PasswordField, SelectField, TextAreaField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { weekdays } from "./backups";
import { Choices } from "./Choices";
import { focusFirstError } from "./passwords";
import {
  aboutAlerts,
  canRun,
  checkRoutine,
  formOf,
  inputsIn,
  newRoutine,
  type RoutineForm,
  repeats,
  routineCommand,
  routineEvents,
  secretsOf,
  toChange,
} from "./routines";

const columns = "grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3.5";
const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** Writes a routine, or changes one. Give it a new key each time it opens. */
export function RoutineDialog({
  open,
  onOpenChange,
  edited,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Routine;
  onSaved?: (name: string) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: routines } = useQuery(routinesQuery);
  const { data: instances } = useQuery(instancesQuery);
  const [f, setForm] = useState<RoutineForm>(() => (edited ? formOf(edited) : newRoutine()));
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const set = (next: Partial<RoutineForm>) => setForm((now) => ({ ...now, ...next }));
  const kept = secretsOf(edited);
  const found = checkRoutine(f, edited ? [] : (routines?.items ?? []).map((r) => r.name), kept, t);
  const wrong = tried ? found : {};
  const inputs = inputsIn(f.text);
  const places = [
    ...new Set([
      ...(instances?.items ?? []).filter(canRun).map((i) => i.name),
      ...(f.instance ? [f.instance] : []),
    ]),
  ].sort();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(found).length) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.PUT("/routines/{name}", { params: { path: { name: f.name } }, body: toChange(f) }));
      client.invalidateQueries({ queryKey: routinesQuery.queryKey });
      onOpenChange(false);
      toast.success(t.routines.saved(f.name));
      onSaved?.(f.name);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="workspace"
      busy={busy}
      title={edited ? t.routines.editOf(edited.name) : t.routines.add}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.routines.submit}
          </Button>
        </>
      }
    >
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
          {!edited && (
            <TextField
              {...plain}
              label={t.routines.name}
              hint={t.create.nameHint}
              error={wrong.name}
              mono
              value={f.name}
              onValueChange={(name) => set({ name: name.trim() })}
            />
          )}
          <TextField
            label={t.routines.about}
            optional
            autoComplete="off"
            maxLength={500}
            value={f.about}
            onValueChange={(about) => set({ about })}
          />
          <TextAreaField
            label={t.routines.text}
            hint={t.routines.textHint}
            error={wrong.text}
            mono
            rows={14}
            value={f.text}
            onValueChange={(text) => set({ text })}
          />
          {inputs.length > 0 && (
            <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
              <legend className="mb-3 p-0 font-medium">{t.routines.inputs}</legend>
              {inputs.map((i) => {
                const field = {
                  label: i.description || i.name,
                  hint:
                    i.secret && kept.includes(i.name)
                      ? t.routines.secretKept
                      : i.default && t.library.usual(i.default),
                  error: wrong[`value.${i.name}`],
                  optional: !i.required,
                  value: f.values[i.name] ?? "",
                  onValueChange: (value: string) => set({ values: { ...f.values, [i.name]: value } }),
                };
                return i.secret ? (
                  <PasswordField key={i.name} autoComplete="new-password" {...field} />
                ) : (
                  <TextField key={i.name} {...plain} {...field} />
                );
              })}
            </fieldset>
          )}

          <SegmentedControl
            label={t.routines.where}
            look="separate"
            value={f.place}
            onValueChange={(place) => set({ place })}
            segments={(["own", "instance"] as const).map((value) => ({
              value,
              label: t.routines.places[value],
            }))}
          />
          {f.place === "own" ? (
            <>
              <p className="m-0 text-muted text-sm">{t.routines.ownHint}</p>
              <TextField
                {...plain}
                label={t.routines.image}
                hint={t.routines.imageHint}
                optional
                mono
                maxLength={500}
                value={f.image}
                onValueChange={(image) => set({ image: image.trim() })}
              />
              <SelectField
                label={t.routines.role}
                hint={t.routines.roleHints[f.role]}
                options={(["none", "viewer", "operator"] as const).map((value) => ({
                  value,
                  label: t.routines.roles[value],
                }))}
                value={f.role}
                onValueChange={(role) => set({ role })}
              />
            </>
          ) : (
            <SelectField
              label={t.routines.instance}
              hint={t.routines.instanceHint}
              error={wrong.instance}
              options={places.map((value) => ({ value, label: value }))}
              value={f.instance}
              onValueChange={(instance) => set({ instance })}
            />
          )}

          <CheckboxField
            label={t.routines.fixed}
            checked={f.fixed}
            onCheckedChange={(fixed) => set({ fixed })}
          />
          {f.fixed && (
            <>
              <div className={columns}>
                <TextField
                  label={+f.every ? t.routines.firstTime : t.routines.time}
                  type="time"
                  error={wrong.time}
                  value={f.time}
                  onValueChange={(time) => set({ time })}
                />
                <SelectField
                  label={t.routines.repeat}
                  options={repeats(+f.every, t)}
                  value={f.every}
                  onValueChange={(every) => set({ every })}
                />
              </div>
              <Choices
                row
                label={t.schedules.days}
                error={wrong.days}
                options={weekdays.map((value) => ({ value, label: t.schedules.day[value] }))}
                chosen={f.days}
                onChange={(days) => set({ days })}
              />
            </>
          )}
          <Choices
            label={t.routines.onEvents}
            options={routineEvents.map((value) => ({ value, label: t.routines.events[value] }))}
            chosen={f.events}
            onChange={(events) => set({ events })}
          />
          {f.events.length > 0 && (
            <TextField
              {...plain}
              label={t.routines.only}
              hint={t.routines.onlyHint}
              optional
              value={f.only}
              onValueChange={(only) => set({ only })}
            />
          )}
          {aboutAlerts(f.events) && (
            <Choices
              label={t.routines.alerts}
              hint={t.routines.alertsHint}
              options={(Object.keys(t.channels.kinds) as (keyof typeof t.channels.kinds)[])
                .filter((kind) => kind !== "routine") // one that fails would start others
                .map((value) => ({ value, label: t.channels.kinds[value] }))}
              chosen={f.alerts}
              onChange={(alerts) => set({ alerts })}
            />
          )}
          <TextField
            label={t.routines.timeout}
            hint={t.routines.timeoutHint}
            error={wrong.timeout}
            unit={t.routines.timeoutUnit}
            inputMode="numeric"
            autoComplete="off"
            maxLength={4}
            value={f.timeout}
            onValueChange={(timeout) => set({ timeout: timeout.trim() })}
          />
          <CheckboxField
            label={t.routines.pause}
            hint={t.routines.pauseHint}
            checked={f.paused}
            onCheckedChange={(paused) => set({ paused })}
          />
        </form>
        <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.routines.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          <p className="m-0 text-muted text-sm">{t.routines.safe}</p>
          <CodeBlock label={t.library.declare} code={t.library.declareExample} />
          <p className="m-0 text-muted text-sm">{t.routines.declareAfter}</p>
          {f.events.length > 0 && <p className="m-0 text-muted text-sm">{t.routines.variables}</p>}
          <CodeBlock label={t.create.command} code={routineCommand(f)} />
        </aside>
      </div>
    </Dialog>
  );
}
