import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { api, ask, type Settings } from "@/api/client";
import { settingsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { ReadOnly } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { InterfaceCard } from "./InterfaceCard";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

/** The settings as the fields show them, numbers being typed. */
type Form = {
  storage: string;
  memory: string;
  minutes: string;
  connections: string;
  stopped: boolean;
  health: boolean;
  drift: boolean;
  operation: boolean;
  certificate: boolean;
  entrypoint: boolean;
  backup: boolean;
  image: boolean;
  days: string;
  console: string;
};

const toForm = ({ alerts, history_days, console_idle_minutes }: Settings): Form => ({
  storage: String(alerts.storage_percent),
  memory: String(alerts.memory_percent),
  minutes: String(alerts.memory_minutes),
  connections: String(alerts.connections_percent),
  stopped: alerts.stopped,
  health: alerts.health,
  drift: alerts.drift,
  operation: alerts.operation,
  certificate: alerts.certificate,
  entrypoint: alerts.entrypoint,
  backup: alerts.backup,
  image: alerts.image,
  days: String(history_days),
  console: String(console_idle_minutes),
});

const whole = (text: string, max: number) => /^\d{1,4}$/.test(text.trim()) && +text >= 1 && +text <= max;
const onOff = (on: boolean) => (on ? "on" : "off");

/** The same change for the API and for the command line. */
const changes: Record<
  keyof Form,
  { word: (f: Form) => string; body: (f: Form) => Partial<Settings["alerts"]> }
> = {
  storage: {
    word: (f) => `storage-alert=${+f.storage}%`,
    body: (f) => ({ storage_percent: +f.storage }),
  },
  memory: { word: (f) => `memory-alert=${+f.memory}%`, body: (f) => ({ memory_percent: +f.memory }) },
  minutes: {
    word: (f) => `memory-alert-after=${+f.minutes}m`,
    body: (f) => ({ memory_minutes: +f.minutes }),
  },
  connections: {
    word: (f) => `connections-alert=${+f.connections}%`,
    body: (f) => ({ connections_percent: +f.connections }),
  },
  stopped: { word: (f) => `stop-alert=${onOff(f.stopped)}`, body: (f) => ({ stopped: f.stopped }) },
  health: { word: (f) => `health-alert=${onOff(f.health)}`, body: (f) => ({ health: f.health }) },
  drift: { word: (f) => `drift-alert=${onOff(f.drift)}`, body: (f) => ({ drift: f.drift }) },
  operation: {
    word: (f) => `operation-alert=${onOff(f.operation)}`,
    body: (f) => ({ operation: f.operation }),
  },
  certificate: {
    word: (f) => `certificate-alert=${onOff(f.certificate)}`,
    body: (f) => ({ certificate: f.certificate }),
  },
  entrypoint: {
    word: (f) => `entrypoint-alert=${onOff(f.entrypoint)}`,
    body: (f) => ({ entrypoint: f.entrypoint }),
  },
  backup: { word: (f) => `backup-alert=${onOff(f.backup)}`, body: (f) => ({ backup: f.backup }) },
  image: { word: (f) => `image-alert=${onOff(f.image)}`, body: (f) => ({ image: f.image }) },
  days: { word: (f) => `history=${f.days}d`, body: () => ({}) },
  console: { word: (f) => `console-idle=${+f.console}m`, body: () => ({}) },
};
const keys = Object.keys(changes) as (keyof Form)[];

export function SettingsPage() {
  const { t } = useI18n();
  const settings = useQuery(settingsQuery);
  useTitle(t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      {settings.data && <InterfaceCard access={settings.data.interface} />}
      {settings.isError && <LoadFailure error={settings.error} retry={settings.refetch} />}
      {settings.data ? (
        <ReadOnly need="admin">
          <SettingsForm saved={settings.data} />
        </ReadOnly>
      ) : (
        settings.isPending && (
          <Card>
            <Skeleton lines={6} />
          </Card>
        )
      )}
    </>
  );
}

function SettingsForm({ saved }: { saved: Settings }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  // Only what was touched: a change made elsewhere shows up in the other fields.
  const [draft, setDraft] = useState<Partial<Form>>({});
  const [saving, setSaving] = useState(false);

  const before = toForm(saved);
  const form = { ...before, ...draft };
  const change = (next: Partial<Form>) => setDraft((now) => ({ ...now, ...next }));
  const changed = keys.filter((k) => String(form[k]).trim() !== String(before[k]));
  const errors = {
    storage: whole(form.storage, 99) ? undefined : t.settings.badPercent,
    memory: whole(form.memory, 99) ? undefined : t.settings.badPercent,
    connections: whole(form.connections, 99) ? undefined : t.settings.badPercent,
    minutes: whole(form.minutes, 1440) ? undefined : t.settings.badMinutes,
    console: whole(form.console, 1440) ? undefined : t.settings.badMinutes,
  };
  const wrong = Object.values(errors).some(Boolean);
  const erases = +form.days < saved.history_days;

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (wrong || !changed.length || saving) return;
    setSaving(true);
    try {
      const next = await ask(
        api.PATCH("/settings", {
          body: {
            alerts: Object.assign({}, ...changed.map((k) => changes[k].body(form))),
            ...(changed.includes("days") && { history_days: +form.days }),
            ...(changed.includes("console") && { console_idle_minutes: +form.console }),
          },
        }),
      );
      client.setQueryData(settingsQuery.queryKey, next);
      if (erases) client.invalidateQueries({ queryKey: ["history"] });
      setDraft({});
      toast.success(t.settings.saved);
    } catch (error) {
      toast.failure(t.settings.failed, errorText(error));
    } finally {
      setSaving(false);
    }
  };

  const durations = [
    { value: "30", label: t.settings.month },
    { value: "182", label: t.settings.halfYear },
    { value: "365", label: t.settings.year },
    { value: "1095", label: t.settings.threeYears },
  ];
  // The command line accepts any number of days.
  if (!durations.some((d) => d.value === before.days)) {
    durations.push({ value: before.days, label: t.settings.days(saved.history_days) });
    durations.sort((a, b) => +a.value - +b.value);
  }
  const number = { inputMode: "numeric", autoComplete: "off", maxLength: 4 } as const;
  return (
    <form onSubmit={save} noValidate className="flex flex-col gap-4.5">
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(26rem,100%),1fr))] items-start gap-5">
        <Card title={t.settings.alerts}>
          <div className="flex flex-col gap-3.5 pt-1.5">
            <div className="grid grid-cols-[repeat(auto-fit,minmax(min(13rem,100%),1fr))] gap-3.5">
              <TextField
                {...number}
                label={t.settings.storage}
                unit="%"
                value={form.storage}
                error={errors.storage}
                onValueChange={(storage) => change({ storage })}
              />
              <TextField
                {...number}
                label={t.settings.memory}
                unit="%"
                value={form.memory}
                error={errors.memory}
                onValueChange={(memory) => change({ memory })}
              />
              <TextField
                {...number}
                label={t.settings.minutes}
                unit={t.settings.minutesUnit}
                value={form.minutes}
                error={errors.minutes}
                onValueChange={(minutes) => change({ minutes })}
              />
              <TextField
                {...number}
                label={t.databases.setting}
                hint={t.databases.settingHint}
                unit="%"
                value={form.connections}
                error={errors.connections}
                onValueChange={(connections) => change({ connections })}
              />
            </div>
            <CheckboxField
              label={t.settings.stopped}
              checked={form.stopped}
              onCheckedChange={(stopped) => change({ stopped })}
            />
            <CheckboxField
              label={t.settings.health}
              checked={form.health}
              onCheckedChange={(health) => change({ health })}
            />
            <CheckboxField
              label={t.settings.drift}
              checked={form.drift}
              onCheckedChange={(drift) => change({ drift })}
            />
            <CheckboxField
              label={t.settings.operation}
              checked={form.operation}
              onCheckedChange={(operation) => change({ operation })}
            />
            <CheckboxField
              label={t.settings.certificate}
              checked={form.certificate}
              onCheckedChange={(certificate) => change({ certificate })}
            />
            <CheckboxField
              label={t.settings.entrypoint}
              checked={form.entrypoint}
              onCheckedChange={(entrypoint) => change({ entrypoint })}
            />
            <CheckboxField
              label={t.backups.alertSetting}
              checked={form.backup}
              onCheckedChange={(backup) => change({ backup })}
            />
            <CheckboxField
              label={t.settings.image}
              hint={t.settings.imageHint}
              checked={form.image}
              onCheckedChange={(image) => change({ image })}
            />
          </div>
        </Card>
        <Card title={t.settings.measures}>
          <div className="flex flex-col gap-3.5 pt-1.5">
            <SelectField
              label={t.settings.keep}
              options={durations}
              value={form.days}
              onValueChange={(days) => change({ days })}
            />
            <div role="status">{erases && <Notice tone="warning" title={t.settings.erases} />}</div>
          </div>
        </Card>
        <Card title={t.console.title}>
          <div className="pt-1.5">
            <TextField
              {...number}
              label={t.settings.consoleIdle}
              hint={t.settings.consoleIdleHint}
              unit={t.settings.minutesUnit}
              value={form.console}
              error={errors.console}
              onValueChange={(console) => change({ console })}
            />
          </div>
        </Card>
      </div>
      {changed.length > 0 && (
        <Card>
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <strong role="status" className="flex-1 basis-60 font-semibold">
                {t.settings.changed(changed.length)}
              </strong>
              <Button onClick={() => setDraft({})} disabled={saving}>
                {t.cancel}
              </Button>
              <Button type="submit" variant="primary" disabled={wrong} busy={saving}>
                {t.settings.save}
              </Button>
            </div>
            {!wrong && (
              <CodeBlock
                label={t.create.command}
                code={`vfctl settings ${changed.map((k) => changes[k].word(form)).join(" ")}`}
              />
            )}
          </div>
        </Card>
      )}
    </form>
  );
}
