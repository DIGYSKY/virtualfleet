import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Copy, X } from "lucide-react";
import { type FormEvent, useId, useRef, useState } from "react";
import { type App, api, ask, type Previews, type PullRequest } from "@/api/client";
import { domainsQuery, previewsQuery, projectsQuery } from "@/api/queries";
import { Button, buttonClass, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { PasswordField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDay } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "@/pages/LoadFailure";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { causeText } from "./causes";
import { ReleaseBadge } from "./deployments";
import { domainsHref, lookOf, needsRepair } from "./domains";
import { HostField } from "./HostField";
import { PreviewDatabases } from "./PreviewDatabases";
import { PreviewTriggers, StartPreview } from "./PreviewTriggers";
import { focusFirstError } from "./passwords";
import {
  checkPreviews,
  draftOf,
  type PreviewsDraft,
  previewsCommand,
  toPreviewsChange,
  whose,
} from "./previews";
import { appHref, soundsSecret } from "./projects";
import { useRemoval } from "./removal";
import { useRights } from "./rights";

const inText = "text-accent underline-offset-3 hover:underline";
const pathOf = (name: string) => ({ params: { path: { name } } });

/** Opens the settings, on a fresh form each time. */
function useSettings(app: App, previews?: Previews) {
  const { data: domains } = useQuery(domainsQuery);
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return {
    ready: !!previews && !!domains,
    edit: () => {
      setRound(round + 1);
      setOpen(true);
    },
    dialog: previews && domains && (
      <Settings key={round} app={app} previews={previews} open={open} onOpenChange={setOpen} />
    ),
  };
}

/** What the previews are for, while the app has none. */
export function PreviewsOffer({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const possible = !!app.forge && !!app.port;
  const { data } = useQuery({ ...previewsQuery(app.name), enabled: possible });
  const { ready, edit, dialog } = useSettings(app, data);
  return (
    <Card title={t.previews.title}>
      <p className="m-0 text-muted text-sm">{t.previews.pitch}</p>
      {possible ? (
        <Button size="sm" className="mt-3" denied={denied("admin")} disabled={!ready} onClick={edit}>
          {t.previews.start}
        </Button>
      ) : (
        <p className="m-0 mt-2 text-muted text-sm">{t.previews.needsForge}</p>
      )}
      {dialog}
    </Card>
  );
}

/** The open pull requests of an app and what else has a preview, each with its own. */
export function PreviewsCard({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(previewsQuery(app.name));
  const p = list.data;
  const settings = useSettings(app, p);
  const [asked, setAsked] = useState("");
  const [byHand, setByHand] = useState(false);
  const refresh = [projectsQuery.queryKey];
  const online = p?.items.filter((i) => i.app).length ?? 0;
  const removal = useRemoval<PullRequest>({
    call: ({ key }) =>
      ask(
        api.DELETE("/apps/{name}/previews/{preview}", {
          params: { path: { name: app.name, preview: key } },
        }),
      ),
    done: (r) => t.previews.removed(whose(r, t)),
    failed: (r) => t.previews.removeFailed(whose(r, t)),
    refresh,
  });
  const stop = useRemoval<string>({
    call: (name) => ask(api.PATCH("/apps/{name}/previews", { ...pathOf(name), body: { enabled: false } })),
    done: () => t.previews.stopped,
    failed: () => t.previews.stopFailed,
    refresh,
  });
  const renewal = useRemoval<PullRequest>({
    call: ({ key }) =>
      ask(
        api.POST("/apps/{name}/previews/{preview}", {
          params: { path: { name: app.name, preview: key }, query: { fresh: true } },
        }),
      ),
    done: (r) => t.previews.asked(whose(r, t)),
    failed: (r) => t.previews.deployFailed(whose(r, t)),
    refresh,
  });
  const renewable = !!p?.databases.some((d) => d.mode !== "staging");
  const deploy = async (r: PullRequest) => {
    setAsked(r.key);
    try {
      await ask(
        api.POST("/apps/{name}/previews/{preview}", { params: { path: { name: app.name, preview: r.key } } }),
      );
      toast.success(t.previews.asked(whose(r, t)));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
    } catch (failure) {
      toast.failure(t.previews.deployFailed(whose(r, t)), errorText(failure));
    } finally {
      setAsked("");
    }
  };
  const columns: Column<PullRequest>[] = [
    {
      id: "pull",
      header: t.previews.pull,
      width: "34%",
      cell: (r) => (
        <span className="break-words">
          {r.url ? (
            <a href={r.url} target="_blank" rel="noreferrer" className={inText}>
              {r.title || r.branch} <span className="whitespace-nowrap">{t.previews.number(r.number)}</span>
            </a>
          ) : (
            `${r.title || r.branch}${r.kind === "pull" ? ` ${t.previews.number(r.number)}` : ""}`
          )}
          <span className="block break-all text-muted text-sm">
            {r.kind === "pull" ? t.previews.from(r.branch, r.author) : t.previews.kinds[r.kind]}
            {r.manual && `, ${t.previews.manual}`}
          </span>
        </span>
      ),
    },
    { id: "preview", header: t.previews.preview, cell: (r) => <State pull={r} /> },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      width: "8.5rem",
      cell: (r) =>
        !r.fork && (
          <div className="flex flex-wrap justify-end gap-1.5">
            <Button
              size="sm"
              aria-label={(r.app ? t.previews.deployOf : t.previews.makeOf)(whose(r, t))}
              busy={asked === r.key}
              denied={denied("operator")}
              onClick={() => deploy(r)}
            >
              {r.app ? t.previews.deploy : t.previews.make}
            </Button>
            {r.app && renewable && (
              <Button
                size="sm"
                aria-label={t.previews.renewOf(whose(r, t))}
                denied={denied("operator")}
                onClick={() => renewal.ask(r)}
              >
                {t.previews.renew}
              </Button>
            )}
            {r.app && (
              <Button
                size="sm"
                aria-label={t.previews.removeOf(whose(r, t))}
                denied={denied("operator")}
                onClick={() => removal.ask(r)}
              >
                {t.previews.remove}
              </Button>
            )}
          </div>
        ),
    },
  ];
  const subdomain = p?.subdomain && needsRepair(p.subdomain) ? lookOf(p.subdomain, t) : undefined;
  const certificate = p?.certificate?.state === "failed" || p?.certificate?.state === "expired";
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.previews.title}
        note={p && t.previews.limits(online, p.max, p.days)}
        flush
        actions={
          <>
            <Button size="sm" denied={denied("operator")} onClick={() => setByHand(true)}>
              {t.previews.byHand}
            </Button>
            <Button size="sm" denied={denied("admin")} disabled={!settings.ready} onClick={settings.edit}>
              {t.previews.edit}
            </Button>
            <Button size="sm" denied={denied("admin")} onClick={() => stop.ask(app.name)}>
              {t.previews.stop}
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-3 px-5 pb-3 empty:hidden">
          {p?.error && (
            <Notice tone="danger" title={t.previews.failed}>
              <span className="break-words">{causeText(t, p.error)}</span> {t.previews.failedHint}
            </Notice>
          )}
          {!!p?.missing.length && (
            <Notice
              tone="warning"
              title={t.previews.missing(p.missing)}
              actions={
                <Button denied={denied("admin")} disabled={!settings.ready} onClick={settings.edit}>
                  {t.previews.give}
                </Button>
              }
            >
              {t.previews.missingHint}
            </Notice>
          )}
          {subdomain && p?.subdomain && (
            <Notice
              tone="warning"
              title={`${t.previews.address(p.subdomain.host)} : ${subdomain.text}`}
              actions={
                <Link href={domainsHref} className={buttonClass()}>
                  {t.domains.title}
                </Link>
              }
            >
              {subdomain.why}
            </Notice>
          )}
          {certificate && (
            <Notice tone="warning" title={t.previews.certificate}>
              <span className="break-words">{p?.certificate?.failure}</span>
            </Notice>
          )}
        </div>
        {!p ? (
          <div className="px-5 pb-5">{list.isPending && <Skeleton />}</div>
        ) : p.items.length ? (
          <Table
            label={t.previews.title}
            columns={columns}
            rows={p.items}
            rowKey={(r) => r.key}
            minWidth={480}
          />
        ) : (
          <EmptyState title={p.looked_at ? t.previews.none : t.previews.notYet}>
            {t.previews.noneHint}
          </EmptyState>
        )}
        <div className="border-line border-t px-5 py-4">
          <Password app={app} />
        </div>
      </Card>
      {settings.dialog}
      <StartPreview
        app={app}
        open={byHand}
        onOpenChange={setByHand}
        onDone={(kind, title) => {
          toast.success(t.previews.asked(whose({ kind, title, number: 0 }, t)));
          void client.invalidateQueries({ queryKey: projectsQuery.queryKey });
        }}
      />
      <ConfirmDialog
        {...removal.dialog}
        title={t.previews.removeTitle(removal.target ? whose(removal.target, t) : "")}
        action={t.previews.remove}
      >
        {t.previews.removeBody}
      </ConfirmDialog>
      <ConfirmDialog
        {...renewal.dialog}
        title={t.previews.renewTitle(renewal.target ? whose(renewal.target, t) : "")}
        action={t.previews.renew}
      >
        {t.previews.renewBody}
      </ConfirmDialog>
      <ConfirmDialog {...stop.dialog} title={t.previews.stopTitle} action={t.previews.stop}>
        {t.previews.stopBody(online)}
      </ConfirmDialog>
    </>
  );
}

/** The previews that are online, on the summary of the app. */
export function PreviewsBrief({ app }: { app: App }) {
  const { t } = useI18n();
  const { data } = useQuery(previewsQuery(app.name));
  const online = data?.items.filter((r) => r.app) ?? [];
  const columns: Column<PullRequest>[] = [
    {
      id: "pull",
      header: t.previews.pull,
      cell: (r) => (
        <span className="break-words">{`${r.title || r.branch} ${t.previews.number(r.number)}`}</span>
      ),
    },
    { id: "preview", header: t.previews.preview, cell: (r) => <State pull={r} /> },
  ];
  if (!online.length && !data?.error) return null;
  return (
    <Card
      title={t.previews.title}
      actions={
        <Link href={`${appHref(app.name)}?view=previews`} className={inText}>
          {t.previews.see}
        </Link>
      }
      flush
    >
      {data?.error && (
        <div className="px-5 pb-3">
          <Notice tone="danger" title={t.previews.failed}>
            <span className="break-words">{causeText(t, data.error)}</span>
          </Notice>
        </div>
      )}
      {online.length > 0 && (
        <Table
          label={t.previews.title}
          columns={columns}
          rows={online}
          rowKey={(r) => String(r.number)}
          minWidth={320}
        />
      )}
    </Card>
  );
}

/** Where the preview of a pull request is, or why there is none. */
function State({ pull: r }: { pull: PullRequest }) {
  const { t, locale } = useI18n();
  const last = r.app?.latest;
  return (
    <span className="flex flex-col items-start">
      {r.app && (
        <span className="flex flex-wrap items-baseline gap-x-2">
          {last && <ReleaseBadge status={last.status} />}
          <Link href={appHref(r.app.name)} className={`break-all py-0.5 ${inText}`}>
            {r.app.name}
          </Link>
        </span>
      )}
      {r.app?.live && r.address && (
        <a href={r.address} target="_blank" rel="noreferrer" className={`break-all py-0.5 ${inText}`}>
          {r.address.replace("https://", "")}
        </a>
      )}
      {(r.problem || last?.error) && (
        <span className="break-words text-danger text-sm">
          {r.problem || causeText(t, last?.error ?? "")}
        </span>
      )}
      {r.reason && !r.problem && <span className="text-muted text-sm">{t.previews.reason[r.reason]}</span>}
      {r.waiting && <span className="text-sm text-warning">{t.previews.waiting}</span>}
      {r.app && r.until && (
        <span className="text-muted text-sm">{t.previews.until(formatDay(r.until, locale))}</span>
      )}
    </span>
  );
}

function Settings({
  app,
  previews,
  open,
  onOpenChange,
}: {
  app: App;
  previews: Previews;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data } = useQuery(domainsQuery);
  const domains = data?.items ?? [];
  // What was there when the window opened: the page may read it again meanwhile.
  const [before] = useState(previews);
  const [draft, setDraft] = useState<PreviewsDraft>(() =>
    draftOf(previews, domains, locale === "fr" ? "apercu" : "preview"),
  );
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const edit = (change: Partial<PreviewsDraft>) => setDraft((d) => ({ ...d, ...change }));
  const found = checkPreviews(draft, domains, t);
  const wrong = tried ? found : {};
  const change = toPreviewsChange(before, draft);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(found).length) {
      requestAnimationFrame(() => focusFirstError(form.current));
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      const saved = await ask(api.PATCH("/apps/{name}/previews", { ...pathOf(app.name), body: change }));
      client.setQueryData(previewsQuery(app.name).queryKey, saved);
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(
        before.enabled ? t.previews.saved : t.previews.started,
        before.enabled ? t.previews.savedHint : t.previews.startedHint,
      );
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const setVariable = (at: number, over: Partial<PreviewsDraft["variables"][number]>) =>
    edit({ variables: draft.variables.map((v, i) => (i === at ? { ...v, ...over } : v)) });
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={t.previews.dialog(app.name)}
      description={t.previews.dialogHint}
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
            disabled={!domains.length || !Object.keys(change).length}
          >
            {before.enabled ? t.previews.save : t.previews.start}
          </Button>
        </>
      }
    >
      {!domains.length ? (
        <Notice
          tone="warning"
          title={t.previews.noDomain}
          actions={
            <Link href={domainsHref} className={buttonClass()}>
              {t.previews.addDomain}
            </Link>
          }
        >
          {t.previews.noDomainHint}
        </Notice>
      ) : (
        <form id={id} ref={form} noValidate onSubmit={submit}>
          <Fields>
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.previews.saveFailed}>
                {errorText(refusal)}
              </Notice>
            )}
            <HostField
              managedOnly
              label={t.previews.host}
              hint={t.previews.hostHint(`${app.name}-12.${draft.host || "apercu.exemple.fr"}`)}
              error={wrong.host}
              value={draft.host}
              onValueChange={(host) => edit({ host })}
            />
            {before.enabled && draft.host !== before.domain && before.items.some((i) => i.app) && (
              <Notice tone="warning" title={t.previews.movesAll} />
            )}
            <div className="grid grid-cols-2 gap-4 max-sm:grid-cols-1">
              <TextField
                label={t.previews.most}
                hint={t.previews.mostHint}
                error={wrong.most}
                inputMode="numeric"
                autoComplete="off"
                value={draft.most}
                onValueChange={(most) => edit({ most: most.trim() })}
              />
              <TextField
                label={t.previews.days}
                hint={t.previews.daysHint}
                error={wrong.days}
                unit={t.previews.daysUnit}
                inputMode="numeric"
                autoComplete="off"
                value={draft.days}
                onValueChange={(days) => edit({ days: days.trim() })}
              />
            </div>
            <PreviewTriggers
              triggers={draft.triggers}
              wrong={wrong}
              onChange={(triggers) => edit({ triggers })}
            />
            <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
              <legend className="mb-1 p-0 font-semibold">{t.previews.variables}</legend>
              <p className="m-0 text-muted text-sm">
                {draft.variables.length ? t.previews.variablesHint : t.previews.noVariables}
              </p>
              {draft.variables.map((v, i) => {
                const value = {
                  className: "flex-1",
                  label: v.own ? t.previews.variableValue : v.name,
                  hint: v.kept ? t.previews.kept : undefined,
                  value: v.value,
                  onValueChange: (value: string) => setVariable(i, { value }),
                };
                return (
                  // biome-ignore lint/suspicious/noArrayIndexKey: the name of a new one changes as it is typed
                  <div key={i} className="flex items-start gap-2">
                    {v.own && (
                      <TextField
                        className="flex-1"
                        label={t.previews.variableName}
                        error={wrong[`variable ${i}`]}
                        mono
                        autoComplete="off"
                        autoCapitalize="characters"
                        spellCheck={false}
                        value={v.name}
                        onValueChange={(name) => setVariable(i, { name: name.trim() })}
                      />
                    )}
                    {v.name.startsWith("/") || soundsSecret(v.name) ? (
                      <PasswordField {...value} />
                    ) : (
                      <TextField {...value} mono autoComplete="off" spellCheck={false} />
                    )}
                    {(v.own || v.kept) && (
                      <IconButton
                        label={t.previews.removeVariable(v.name || t.previews.variableName)}
                        className="mt-6.5"
                        onClick={() =>
                          edit({
                            variables: draft.variables.filter((_, j) => j !== i),
                            ...(v.kept && { removed: [...draft.removed, v.name] }),
                          })
                        }
                      >
                        <X aria-hidden size={18} />
                      </IconButton>
                    )}
                  </div>
                );
              })}
              <Button
                size="sm"
                className="self-start"
                onClick={() =>
                  edit({ variables: [...draft.variables, { name: "", value: "", kept: false, own: true }] })
                }
              >
                {t.previews.add}
              </Button>
            </fieldset>
            {!!draft.databases.length && (
              <PreviewDatabases
                app={app}
                databases={draft.databases}
                wrong={wrong}
                onChange={(databases) => edit({ databases })}
              />
            )}
            {!!Object.keys(change).length && (
              <CodeBlock label={t.create.command} code={previewsCommand(app.name, change)} />
            )}
          </Fields>
        </form>
      )}
    </Dialog>
  );
}

/** The password that opens the previews, for who asks for it. */
function Password({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  // Out of the cache of the queries: it goes away with the page.
  const [password, setPassword] = useState<string>();
  const [copied, setCopied] = useState(false);
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const [next, setNext] = useState("");
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const short = !!next && next.length < 8;
  const show = async () => {
    setBusy(true);
    try {
      setPassword((await ask(api.GET("/apps/{name}/previews-password", pathOf(app.name)))).password ?? "");
    } catch (failure) {
      toast.failure(t.previews.passwordFailed, errorText(failure));
    } finally {
      setBusy(false);
    }
  };
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(password ?? "");
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.failure(t.copyFailed);
    }
  };
  const change = async (e: FormEvent) => {
    e.preventDefault();
    if (short) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      const made = await ask(
        api.PUT("/apps/{name}/previews-password", { ...pathOf(app.name), body: { password: next } }),
      );
      setPassword(made.password);
      setOpen(false);
      toast.success(t.previews.passwordChanged);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2.5">
      <div className="min-w-0 flex-1 basis-72">
        <h3 className="m-0 font-semibold text-base">{t.previews.password}</h3>
        <p className="m-0 text-muted text-sm">{t.previews.passwordHint(app.project)}</p>
        {password !== undefined && (
          <p className="m-0 mt-1 flex items-center gap-2">
            <span className="min-w-0 break-all font-mono text-sm">{password}</span>
            <IconButton
              size="sm"
              label={copied ? t.copied : t.catalog.copyOf(t.previews.password)}
              onClick={copy}
            >
              {copied ? <Check aria-hidden size={16} /> : <Copy aria-hidden size={16} />}
            </IconButton>
          </p>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        {password === undefined ? (
          <Button size="sm" busy={busy && !open} denied={denied("operator")} onClick={show}>
            {t.previews.show}
          </Button>
        ) : (
          <Button size="sm" onClick={() => setPassword(undefined)}>
            {t.previews.hide}
          </Button>
        )}
        <Button
          size="sm"
          denied={denied("admin")}
          onClick={() => {
            setNext("");
            setRefusal(undefined);
            setOpen(true);
          }}
        >
          {t.previews.change}
        </Button>
      </div>
      <Dialog
        open={open}
        onOpenChange={setOpen}
        busy={busy}
        title={t.previews.changeTitle}
        description={t.previews.changeHint}
        footer={
          <>
            <Button disabled={busy} onClick={() => setOpen(false)}>
              {t.cancel}
            </Button>
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.previews.change}
            </Button>
          </>
        }
      >
        <form id={id} noValidate onSubmit={change}>
          <Fields>
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.previews.passwordNotChanged}>
                {errorText(refusal)}
              </Notice>
            )}
            <PasswordField
              label={t.previews.newPassword}
              hint={t.previews.newPasswordHint}
              error={short ? t.previews.shortPassword : undefined}
              optional
              value={next}
              onValueChange={setNext}
            />
          </Fields>
        </form>
      </Dialog>
    </div>
  );
}

/** On the page of a preview: what it is, and the way back. */
export function PreviewOf({ of }: { of: NonNullable<App["preview"]> }) {
  const { t } = useI18n();
  return (
    <Notice
      title={t.previews.of(whose(of, t), of.app)}
      actions={
        <>
          <Link href={appHref(of.app)} className={buttonClass()}>
            {t.previews.seeApp(of.app)}
          </Link>
          {of.url && (
            <a href={of.url} target="_blank" rel="noreferrer" className={buttonClass()}>
              {t.previews.seePull}
            </a>
          )}
        </>
      }
    >
      {of.title && <p className="m-0 break-words font-semibold">{of.title}</p>}
      <p className="m-0">{t.previews.ofHint}</p>
    </Notice>
  );
}
