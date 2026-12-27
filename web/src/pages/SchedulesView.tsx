import { Fieldset } from "@base-ui/react/fieldset";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";
import { api, ask, type BackupSchedule } from "@/api/client";
import { destinationsQuery, instancesQuery, schedulesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import {
  canBeSaved,
  checkSchedule,
  formOf,
  newSchedule,
  type ScheduleForm,
  scheduleCommand,
  toChange,
  weekdays,
} from "@/app/backups";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { type Messages, useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

const path = (name: string) => ({ params: { path: { name } } });

function savedBy(s: BackupSchedule, t: Messages) {
  const what = [
    ...(s.all ? [t.schedules.all] : []),
    ...s.groups.map((g) => t.schedules.groupOf(g)),
    ...s.instances,
    ...(s.state ? [t.backups.state] : []),
  ].join(", ");
  return s.except.length ? `${what}, ${t.schedules.exceptList(s.except)}` : what;
}

export function SchedulesView() {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(schedulesQuery);
  const { data: destinations } = useQuery(destinationsQuery);
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<BackupSchedule>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (s?: BackupSchedule) => {
    setEdited(s);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<BackupSchedule>({
    call: (s) => ask(api.DELETE("/backup-schedules/{name}", path(s.name))),
    done: (s) => t.schedules.removed(s.name),
    failed: (s) => t.schedules.removeFailed(s.name),
    refresh: [["backups"]],
  });
  const run = async (s: BackupSchedule) => {
    try {
      await ask(api.POST("/backup-schedules/{name}/run", path(s.name)));
      toast.success(t.schedules.ran);
      client.invalidateQueries({ queryKey: ["backups"] });
    } catch (error) {
      toast.failure(t.schedules.runFailed(s.name), errorText(error));
    }
  };
  const columns: Column<BackupSchedule>[] = [
    {
      id: "name",
      header: t.schedules.name,
      width: "16%",
      sortBy: (s) => s.name,
      cell: (s) => (
        <span className="flex flex-wrap items-baseline gap-x-2">
          <span className="break-all font-mono text-sm">{s.name}</span>
          {s.paused && <Tag tone="warning">{t.schedules.paused}</Tag>}
        </span>
      ),
    },
    {
      id: "saves",
      header: t.schedules.saves,
      cell: (s) => (
        <>
          <span className="break-words">{savedBy(s, t)}</span>
          <span className="block break-all text-muted text-sm">
            {t.backups.to.toLowerCase()} {s.destination}
          </span>
          {s.problem && (
            <span className="block break-words text-danger text-sm">{t.schedules.failing(s.problem)}</span>
          )}
        </>
      ),
    },
    {
      id: "when",
      header: t.schedules.when,
      width: "16%",
      sortBy: (s) => s.time,
      cell: (s) => (
        <>
          {s.time}
          <span className="block text-muted text-sm">
            {s.days.length
              ? s.days.map((d) => t.schedules.day[d].slice(0, 3).toLowerCase()).join(", ")
              : t.schedules.daily}
          </span>
        </>
      ),
    },
    {
      id: "keeps",
      header: t.schedules.kept,
      width: "13%",
      cell: (s) => t.schedules.keeps(s.keep, s.keep_days),
    },
    {
      id: "next",
      header: t.schedules.next,
      width: "14%",
      sortBy: (s) => s.next_run_at ?? "",
      cell: (s) => (
        <>
          {s.paused || !s.next_run_at ? "–" : formatMoment(s.next_run_at, locale)}
          <span className="block text-muted text-sm">
            {t.schedules.lastAt(s.last_run_at ? formatMoment(s.last_run_at, locale) : t.schedules.never)}
          </span>
        </>
      ),
    },
    {
      id: "actions",
      header: t.backups.actions,
      width: "11rem",
      align: "end",
      cell: (s) => (
        <div className="flex flex-wrap justify-end gap-1.5 py-1">
          <Button
            size="sm"
            denied={denied("operator")}
            aria-label={t.schedules.runOf(s.name)}
            onClick={() => run(s)}
          >
            {t.schedules.run}
          </Button>
          <Button
            size="sm"
            denied={denied("admin")}
            aria-label={t.schedules.editOf(s.name)}
            onClick={() => edit(s)}
          >
            {t.schedules.edit}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            denied={denied("admin")}
            aria-label={t.schedules.removeOf(s.name)}
            onClick={() => removal.ask(s)}
          >
            {t.schedules.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.backups.view.schedules}
        note={t.schedules.note}
        actions={
          <Button
            denied={
              denied("admin") ??
              (destinations && !destinations.items.length ? t.backups.noDestination : undefined)
            }
            onClick={() => edit()}
          >
            {t.schedules.add}
          </Button>
        }
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table
            label={t.backups.view.schedules}
            columns={columns}
            rows={items}
            rowKey={(s) => s.name}
            minWidth={920}
          />
        ) : (
          !list.isError && <EmptyState title={t.schedules.empty}>{t.schedules.emptyHint}</EmptyState>
        )}
      </Card>
      <ScheduleDialog
        key={round}
        open={open}
        onOpenChange={setOpen}
        edited={edited}
        known={items.map((s) => s.name)}
      />
      <ConfirmDialog
        {...removal.dialog}
        title={t.schedules.removeTitle(removal.target?.name ?? "")}
        action={t.schedules.remove}
      >
        {t.schedules.removeBody}
      </ConfirmDialog>
    </>
  );
}

/** Several choices under one question. */
function Choices<V extends string>({
  label,
  error,
  options,
  chosen,
  onChange,
  row,
}: {
  label: string;
  error?: string;
  options: readonly { value: V; label: ReactNode & string }[];
  chosen: readonly V[];
  onChange: (next: V[]) => void;
  row?: boolean;
}) {
  if (!options.length) return null;
  return (
    <Fieldset.Root className="m-0 min-w-0 border-0 p-0">
      <Fieldset.Legend className="mb-1.25 font-medium">{label}</Fieldset.Legend>
      <div
        className={
          row ? "flex flex-wrap gap-x-4 gap-y-1.5" : "flex max-h-48 flex-col gap-1.5 overflow-y-auto"
        }
      >
        {options.map((o) => (
          <CheckboxField
            key={o.value}
            label={o.label}
            checked={chosen.includes(o.value)}
            onCheckedChange={(on) =>
              onChange(on ? [...chosen, o.value] : chosen.filter((v) => v !== o.value))
            }
          />
        ))}
      </div>
      {error && (
        <p role="alert" className="m-0 mt-1 text-danger text-sm">
          {error}
        </p>
      )}
    </Fieldset.Root>
  );
}

function ScheduleDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: BackupSchedule;
  known: readonly string[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: instances } = useQuery(instancesQuery);
  const { data: destinations } = useQuery(destinationsQuery);
  const places = destinations?.items ?? [];
  const [draft, setDraft] = useState<Partial<ScheduleForm>>({});
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const f = { ...(edited ? formOf(edited) : newSchedule(places[0]?.name ?? "")), ...draft };
  const set = (next: Partial<ScheduleForm>) => setDraft((now) => ({ ...now, ...next }));
  const found = checkSchedule(f, edited ? [] : known, t);
  const wrong = tried ? found : {};
  const items = (instances?.items ?? []).filter(canBeSaved);
  // What the schedule names may be gone.
  const names = [...new Set([...items.map((i) => i.name), ...f.instances, ...f.except])].sort();
  const groups = [...new Set([...items.map((i) => i.group), ...f.groups])].filter(Boolean).sort();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(found).length) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.PUT("/backup-schedules/{name}", { ...path(f.name), body: toChange(f) }));
      client.invalidateQueries({ queryKey: ["backups"] });
      onOpenChange(false);
      toast.success(t.schedules.saved(f.name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const number = { inputMode: "numeric", autoComplete: "off", maxLength: 5 } as const;
  const options = (values: readonly string[]) => values.map((value) => ({ value, label: value }));
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? t.schedules.editTitle(edited.name) : t.schedules.add}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.schedules.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.schedules.failed}>
            {errorText(refusal)}
          </Notice>
        )}
        {!edited && (
          <TextField
            label={t.schedules.name}
            hint={t.create.nameHint}
            error={wrong.name}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={f.name}
            onValueChange={(name) => set({ name: name.trim() })}
          />
        )}
        <SegmentedControl
          label={t.schedules.saves}
          look="separate"
          value={f.all ? "all" : "chosen"}
          onValueChange={(next) => set({ all: next === "all" })}
          segments={[
            { value: "all", label: t.schedules.everything },
            { value: "chosen", label: t.schedules.chosen },
          ]}
        />
        {f.all ? (
          <Choices
            label={t.schedules.except}
            options={options(names)}
            chosen={f.except}
            onChange={(except) => set({ except })}
          />
        ) : (
          <>
            <Choices
              label={t.schedules.groups}
              options={options(groups)}
              chosen={f.groups}
              onChange={(next) => set({ groups: next })}
            />
            <Choices
              label={t.schedules.instances}
              options={options(names)}
              chosen={f.instances}
              onChange={(next) => set({ instances: next })}
            />
          </>
        )}
        <CheckboxField
          label={t.schedules.state}
          error={wrong.what}
          checked={f.state}
          onCheckedChange={(state) => set({ state })}
        />
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3.5">
          <TextField
            label={t.schedules.time}
            type="time"
            error={wrong.time}
            value={f.time}
            onValueChange={(time) => set({ time })}
          />
          <SelectField
            label={t.schedules.destination}
            options={options(places.map((d) => d.name))}
            value={f.destination}
            onValueChange={(destination) => set({ destination })}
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
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3.5">
          <TextField
            {...number}
            label={t.schedules.keep}
            unit={t.schedules.keepUnit}
            error={wrong.keep}
            value={f.keep}
            onValueChange={(keep) => set({ keep: keep.trim() })}
          />
          <TextField
            {...number}
            label={t.schedules.keepDays}
            unit={t.schedules.keepDaysUnit}
            error={wrong.keepDays}
            value={f.keepDays}
            onValueChange={(keepDays) => set({ keepDays: keepDays.trim() })}
          />
        </div>
        <p className="m-0 text-muted text-sm">{t.schedules.keepHint}</p>
        <SelectField
          label={t.backups.mode}
          hint={t.backups.modeHints[f.mode]}
          options={(["pause", "stop", "live"] as const).map((value) => ({
            value,
            label: t.backups.modes[value],
          }))}
          value={f.mode}
          onValueChange={(mode) => set({ mode })}
        />
        <CheckboxField
          label={t.schedules.paused}
          checked={f.paused}
          onCheckedChange={(paused) => set({ paused })}
        />
        <CodeBlock label={t.create.command} code={scheduleCommand(f)} />
      </form>
    </Dialog>
  );
}
