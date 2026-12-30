import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Copy } from "lucide-react";
import { type FormEvent, useId, useRef, useState } from "react";
import { type App, type AppAccess, api, ask, type CatalogApp, type Schemas } from "@/api/client";
import { catalogQuery, destinationsQuery, projectsQuery } from "@/api/queries";
import { Button, buttonClass, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { actionIcons, useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { updateCommand } from "./catalog";
import { Questions } from "./InstallApp";
import { useRights } from "./rights";

/** The template of an app of the catalog, once it is read. */
export function useTemplate(app: App) {
  const { data } = useQuery({ ...catalogQuery, enabled: !!app.template });
  return data?.items.find((a) => a.name === app.template);
}

/** Changes what an app of the catalog asked, but not what only counts for its first start. */
export function ChangeInstalled({
  app,
  template,
  label,
}: {
  app: App;
  template?: CatalogApp;
  label?: string;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={label ? "quiet" : undefined}
        size={label ? "sm" : undefined}
        icon={label ? undefined : actionIcons.change}
        denied={denied("admin")}
        disabled={!template}
        aria-label={label ? undefined : t.catalog.edit}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {label ?? t.actions.change}
      </Button>
      {template && <Change key={round} app={app} template={template} open={open} onOpenChange={setOpen} />}
    </>
  );
}

function Change({
  app,
  template,
  open,
  onOpenChange,
}: {
  app: App;
  template: CatalogApp;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [before] = useState(() => ({ answers: app.args ?? {}, keep: String(app.keep) }));
  const [answers, setAnswers] = useState<Record<string, string>>(before.answers);
  const [keep, setKeep] = useState(before.keep);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const badKeep = !/^\d{1,2}$/.test(keep) || Number(keep) > 50 ? t.apps.badKeep : undefined;
  const args = Object.fromEntries(
    template.questions
      .filter((q) => !q.fixed && answers[q.name] !== before.answers[q.name])
      .map((q) => [q.name, answers[q.name] ?? ""]),
  );
  const change = {
    ...(Object.keys(args).length && { args }),
    ...(keep !== before.keep && { keep: Number(keep) }),
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (badKeep) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.PATCH("/apps/{name}", { params: { path: { name: app.name } }, body: change }));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.catalog.saved, t.catalog.nextVersion);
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
      busy={busy}
      title={t.catalog.editTitle(app.name)}
      description={t.catalog.editHint}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={id}
            variant="primary"
            busy={busy}
            disabled={!Object.keys(change).length || !!badKeep}
          >
            {t.apps.save}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.catalog.saveFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <Questions app={template} answers={answers} wrong={{}} onChange={setAnswers} />
          <TextField
            label={t.apps.keep}
            hint={t.apps.keepHint}
            error={badKeep}
            inputMode="numeric"
            autoComplete="off"
            value={keep}
            onValueChange={(next) => setKeep(next.trim())}
          />
          {template.domain !== "none" && <p className="m-0 text-muted text-sm">{t.catalog.domainHint}</p>}
        </Fields>
      </form>
    </Dialog>
  );
}

/** A new version, and the backup that comes first. */
export function CatalogUpdates({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [asked, setAsked] = useState<Schemas["CatalogLine"]>();
  const [open, setOpen] = useState(false);
  const running = !!app.next || (app.latest && !app.latest.finished_at);
  if (running) return null;
  return (
    <>
      {(app.updates ?? []).map((u) => (
        <Notice
          key={u.version}
          title={t.catalog.update(u.version)}
          actions={
            <Button
              variant="primary"
              aria-label={t.catalog.updateTo(u.version)}
              denied={denied("admin")}
              onClick={() => {
                setAsked(u);
                setOpen(true);
              }}
            >
              {t.catalog.updateNow}
            </Button>
          }
        >
          {t.catalog.updateHint}
        </Notice>
      ))}
      {asked && <Update key={asked.version} app={app} to={asked} open={open} onOpenChange={setOpen} />}
    </>
  );
}

function Update({
  app,
  to,
  open,
  onOpenChange,
}: {
  app: App;
  to: Schemas["CatalogLine"];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data } = useQuery({ ...destinationsQuery, enabled: open });
  const [chosen, setChosen] = useState("");
  const [without, setWithout] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const usable = data?.items ?? [];
  const destination = chosen || (usable.find((d) => !d.problem) ?? usable[0])?.name || "";
  const major = to.line !== app.line;
  const body = {
    ...(major && { line: to.line }),
    ...(without ? { without_backup: true } : destination && { destination }),
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setRefusal(undefined);
    try {
      const made = await ask(api.POST("/apps/{name}/update", { params: { path: { name: app.name } }, body }));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.apps.asked(made.number));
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
      busy={busy}
      title={t.catalog.updateTitle(app.name, to.version)}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={id}
            variant="primary"
            busy={busy}
            disabled={!data || (!without && !destination)}
          >
            {t.catalog.updateNow}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.catalog.updateFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <p className="m-0">{t.catalog.updateBody}</p>
          {major && <p className="m-0">{t.catalog.updateMajor}</p>}
          <p className="m-0 text-muted">{t.catalog.updateStops}</p>
          {data && !usable.length ? (
            <Notice
              tone="warning"
              title={t.catalog.noDestination}
              actions={
                <Link href="/backups?view=destinations" className={buttonClass()}>
                  {t.catalog.addDestination}
                </Link>
              }
            />
          ) : (
            !without && (
              <SelectField
                label={t.catalog.destination}
                options={usable.map((d) => ({
                  value: d.name,
                  label: d.problem ? `${d.name} (${t.destinations.unavailable})` : d.name,
                }))}
                value={destination}
                onValueChange={setChosen}
              />
            )
          )}
          <CheckboxField label={t.catalog.withoutBackup} checked={without} onCheckedChange={setWithout} />
          <CodeBlock label={t.create.command} code={updateCommand(app.name, app.line, body)} />
        </Fields>
      </form>
    </Dialog>
  );
}

/** The address and the passwords, for an administrator who asks for them. */
export function AccessCard({ app }: { app: App }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const errorText = useErrorText();
  // Out of the cache of the queries: they go away with the page.
  const [way, setWay] = useState<AppAccess>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<unknown>();
  const last = useRef(0);
  const show = async () => {
    const call = ++last.current;
    setBusy(true);
    setFailure(undefined);
    try {
      const read = await ask(api.GET("/apps/{name}/access", { params: { path: { name: app.name } } }));
      if (call === last.current) setWay(read);
    } catch (error) {
      setFailure(error);
    } finally {
      setBusy(false);
    }
  };
  const values = way && [
    ...(way.url ? [{ name: t.catalog.address, value: way.url }] : []),
    ...way.values.map((v) => ({ name: v.label?.[locale] ?? v.name, value: v.value })),
  ];
  return (
    <Card
      title={t.catalog.access}
      actions={
        way ? (
          <Button size="sm" onClick={() => setWay(undefined)}>
            {t.catalog.hide}
          </Button>
        ) : (
          <Button size="sm" busy={busy} denied={denied("admin")} onClick={show}>
            {t.catalog.show}
          </Button>
        )
      }
    >
      {failure !== undefined && (
        <Notice tone="danger" announce title={t.catalog.accessFailed}>
          {errorText(failure)}
        </Notice>
      )}
      {!way ? (
        <p className="m-0 text-muted text-sm">
          {t.catalog.accessHint} {t.catalog.logged}
        </p>
      ) : (
        <div className="flex flex-col gap-3">
          {!values?.length && !way.gives.length && <p className="m-0">{t.catalog.noPassword}</p>}
          {!!values?.length && <Values items={values} />}
          {!!way.gives.length && (
            <div>
              <h3 className="m-0 mb-1 font-semibold text-base">{t.catalog.variables}</h3>
              <Values items={way.gives} mono />
            </div>
          )}
        </div>
      )}
    </Card>
  );
}

function Values({ items, mono }: { items: readonly { name: string; value: string }[]; mono?: boolean }) {
  return (
    <dl className="m-0">
      {items.map((v) => (
        <div key={v.name} className="border-line border-t py-2 first:border-t-0">
          <dt className={mono ? "break-all font-mono text-muted text-sm" : "text-muted"}>{v.name}</dt>
          <dd className="m-0 flex items-start justify-between gap-2">
            <span className="min-w-0 break-all py-1 font-mono text-sm">{v.value}</span>
            <CopyValue {...v} />
          </dd>
        </div>
      ))}
    </dl>
  );
}

function CopyValue({ name, value }: { name: string; value: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.failure(t.copyFailed);
    }
  };
  return (
    <IconButton size="sm" label={copied ? t.copied : t.catalog.copyOf(name)} onClick={copy}>
      {copied ? <Check aria-hidden size={16} /> : <Copy aria-hidden size={16} />}
    </IconButton>
  );
}
