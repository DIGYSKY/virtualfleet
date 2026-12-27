import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { type FormEvent, type RefObject, useId, useRef, useState } from "react";
import { api, ask, type CatalogApp, type Project } from "@/api/client";
import { catalogQuery, groupsQuery, instancesQuery, projectsQuery } from "@/api/queries";
import { Button, type ButtonVariant } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import {
  categories,
  checkInstall,
  freeName,
  type InstallDraft,
  installCommand,
  newInstall,
  toInstallation,
} from "./catalog";
import { HostField } from "./HostField";
import { focusFirstError } from "./passwords";
import { appHref, projectMistake } from "./projects";
import { useRights } from "./rights";

const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** The button and its window: the apps, then the settings of the chosen one. */
export function InstallApp({
  project,
  variant = "secondary",
}: {
  project: Project;
  variant?: ButtonVariant;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={variant}
        denied={denied("admin")}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {t.catalog.install}
      </Button>
      <InstallWindow key={round} project={project} open={open} onOpenChange={setOpen} />
    </>
  );
}

const fresh = "+"; // no project has this name

/** Installs an app: in this project, or in one that is chosen or made there. */
export function InstallWindow({
  project,
  start,
  open,
  onOpenChange,
}: {
  project?: Project;
  /** The app that was chosen before. */
  start?: CatalogApp;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const catalog = useQuery({ ...catalogQuery, enabled: open });
  const { data: instances } = useQuery(instancesQuery);
  const { data: projects } = useQuery(projectsQuery);
  const [draft, setDraft] = useState<InstallDraft | undefined>(start && newInstall(start));
  const [picked, setPicked] = useState<string>();
  const [typed, setTyped] = useState<string>();
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const id = useId();

  const apps = projects?.items.flatMap((p) => p.apps) ?? [];
  const chosen = catalog.data?.items.find((a) => a.name === draft?.template);
  const name =
    draft?.name ??
    (draft
      ? freeName(
          draft.template,
          [...apps, ...(instances?.items ?? [])].map((a) => a.name),
        )
      : "");
  const known = projects?.items ?? [];
  // One project, or none, leaves nothing to choose.
  const target = project?.name ?? picked ?? (!projects || known.length > 1 ? "" : (known[0]?.name ?? fresh));
  const made = typed ?? freeName(draft?.template ?? "", ["default", ...known.map((p) => p.name)]);
  const into = target === fresh ? made : target;
  const all = draft && chosen ? checkInstall(draft, name, chosen, apps, instances?.items ?? [], t) : {};
  if (!target) all.project = t.catalog.chooseProject;
  const badProject = target === fresh && projectMistake(made, known, t);
  if (badProject) all["project.name"] = badProject;
  const request = draft && chosen && toInstallation(draft, name, chosen);
  const pick = (next?: CatalogApp) => {
    setTried(false);
    setRefusal(undefined);
    setDraft(next && newInstall(next));
    if (next) requestAnimationFrame(() => first.current?.focus());
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!request || !chosen) return;
    if (Object.keys(all).length) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      if (target === fresh) {
        await ask(api.POST("/projects", { body: { name: into } }));
        // It is there from now on, even if the app is refused.
        await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
        client.invalidateQueries({ queryKey: groupsQuery.queryKey });
        setPicked(into);
      }
      await ask(
        api.POST("/projects/{name}/installations", { params: { path: { name: into } }, body: request }),
      );
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.catalog.asked(chosen.title));
      router.history.push(appHref(name));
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
      title={chosen ? chosen.title : project ? t.catalog.installIn(project.name) : t.catalog.install}
      description={chosen ? undefined : t.catalog.pick}
      toolbar={
        chosen && (
          <Button disabled={busy} icon={<ArrowLeft aria-hidden size={16} />} onClick={() => pick()}>
            {t.catalog.others}
          </Button>
        )
      }
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          {chosen && (
            <Button type="submit" form={id} variant="primary" busy={busy}>
              {t.catalog.submit}
            </Button>
          )}
        </>
      }
    >
      {catalog.isError ? (
        <Notice
          tone="danger"
          title={t.catalog.unread}
          actions={<Button onClick={() => catalog.refetch()}>{t.retry}</Button>}
        >
          {errorText(catalog.error)}
        </Notice>
      ) : !catalog.data ? (
        <Skeleton lines={8} />
      ) : draft && chosen && request ? (
        <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_24rem]">
          <form id={id} ref={form} noValidate onSubmit={submit} className="min-w-0">
            <Card title={t.catalog.settings}>
              {!project && (
                <div className="mb-4">
                  <Fields>
                    <SelectField
                      label={t.catalog.project}
                      hint={t.catalog.projectHint}
                      error={tried ? all.project : undefined}
                      options={[
                        ...(target ? [] : [{ value: "", label: t.catalog.choice, disabled: true }]),
                        ...known.map((p) => ({
                          value: p.name,
                          label: p.vm ? t.catalog.inVm(p.name, p.vm.name) : p.name,
                        })),
                        { value: fresh, label: t.catalog.newProject },
                      ]}
                      value={target}
                      onValueChange={setPicked}
                    />
                    {target === fresh && (
                      <TextField
                        label={t.catalog.projectName}
                        hint={t.projects.nameHint}
                        error={tried || typed ? all["project.name"] : undefined}
                        {...plain}
                        value={made}
                        onValueChange={(next) => {
                          setRefusal(undefined);
                          setTyped(next.trim());
                        }}
                      />
                    )}
                  </Fields>
                </div>
              )}
              <Settings
                app={chosen}
                draft={draft}
                name={name}
                wrong={tried ? all : draft.name && all.name ? { name: all.name } : {}}
                first={first}
                edit={(next) => {
                  setRefusal(undefined);
                  setDraft({ ...draft, ...next });
                }}
              />
            </Card>
          </form>
          <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.catalog.failed}>
                {errorText(refusal)}
              </Notice>
            )}
            {tried && Object.keys(all).length > 0 && (
              <Notice tone="danger" title={t.create.fix(Object.keys(all).length)} />
            )}
            <About app={chosen} />
            <CodeBlock
              label={t.create.command}
              code={[
                ...(target === fresh ? [`vfctl add project ${made || "NAME"}`] : []),
                installCommand(request, into || "PROJECT", chosen),
              ].join("\n")}
            />
          </aside>
        </div>
      ) : (
        <Choice apps={catalog.data.items} onPick={pick} />
      )}
    </Dialog>
  );
}

/** The apps, by category. */
export function Choice({
  apps,
  onPick,
  disabled,
}: {
  apps: readonly CatalogApp[];
  onPick: (a: CatalogApp) => void;
  disabled?: boolean;
}) {
  const { t, locale } = useI18n();
  return (
    <div className="flex flex-col gap-6">
      {categories.map((category) => {
        const list = apps.filter((a) => a.category === category);
        return (
          !!list.length && (
            <section key={category} aria-label={t.catalog.category[category]}>
              <h3 className="heading m-0 mb-2.5 text-lg">{t.catalog.category[category]}</h3>
              <ul className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(17rem,100%),1fr))] gap-3.5 p-0">
                {list.map((a) => (
                  <li key={a.name} className="flex">
                    <button
                      type="button"
                      disabled={disabled}
                      onClick={() => onPick(a)}
                      className="flex w-full flex-col gap-1 rounded-lg border border-line bg-surface p-4 text-left enabled:hover:border-accent disabled:cursor-not-allowed"
                    >
                      <span className="flex w-full flex-wrap items-baseline justify-between gap-x-3">
                        <span className="font-semibold text-accent">{a.title}</span>
                        <span className="text-muted text-sm">{a.lines[0]?.version}</span>
                      </span>
                      <span>{a.summary[locale]}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )
        );
      })}
    </div>
  );
}

function Settings({
  app: a,
  draft,
  name,
  wrong,
  first,
  edit,
}: {
  app: CatalogApp;
  draft: InstallDraft;
  name: string;
  wrong: Record<string, string>;
  first: RefObject<HTMLInputElement | null>;
  edit: (next: Partial<InstallDraft>) => void;
}) {
  const { t } = useI18n();
  return (
    <Fields>
      <TextField
        ref={first}
        label={t.apps.name}
        hint={t.catalog.nameHint}
        error={wrong.name}
        {...plain}
        value={name}
        onValueChange={(next) => edit({ name: next.trim() })}
      />
      {a.lines.length > 1 && (
        <SelectField
          label={t.catalog.version}
          options={a.lines.map((l, n) => ({
            value: l.line,
            label: n ? l.version : t.catalog.advised(l.version),
          }))}
          value={draft.line}
          onValueChange={(line) => edit({ line })}
        />
      )}
      {a.domain !== "none" && (
        <HostField
          label={t.apps.domain}
          hint={t.apps.domainHint}
          madeHint={t.apps.domainMade}
          optional={a.domain === "optional"}
          error={wrong.domain}
          value={draft.domain}
          onValueChange={(domain) => edit({ domain })}
        />
      )}
      {a.domain !== "none" &&
        (a.https ? (
          <p className="m-0 text-muted text-sm">
            {t.catalog.needsHttps} {t.apps.httpsHint}
          </p>
        ) : (
          draft.domain && (
            <CheckboxField
              label={t.apps.https}
              hint={t.apps.httpsHint}
              checked={draft.https}
              onCheckedChange={(https) => edit({ https })}
            />
          )
        ))}
      <Questions
        app={a}
        answers={draft.answers}
        wrong={wrong}
        onChange={(answers) => edit({ answers })}
        installing
      />
    </Fields>
  );
}

/** What an app asks. Once it is installed, only what can still change. */
export function Questions({
  app: a,
  answers,
  wrong,
  onChange,
  installing,
}: {
  app: CatalogApp;
  answers: Record<string, string>;
  wrong: Record<string, string>;
  onChange: (answers: Record<string, string>) => void;
  installing?: boolean;
}) {
  const { t, locale } = useI18n();
  return a.questions
    .filter((q) => installing || !q.fixed)
    .map((q) => {
      const set = (value: string) => onChange({ ...answers, [q.name]: value });
      return q.option ? (
        <CheckboxField
          key={q.name}
          label={q.label[locale]}
          hint={q.hint?.[locale]}
          checked={answers[q.name] === "true"}
          onCheckedChange={(on) => set(String(on))}
        />
      ) : (
        <TextField
          key={q.name}
          label={q.label[locale]}
          hint={[q.hint?.[locale], installing && q.fixed && t.catalog.fixed].filter(Boolean).join(" ")}
          error={wrong[`answer.${q.name}`]}
          {...plain}
          value={answers[q.name] ?? ""}
          onValueChange={(value) => set(value.trim())}
        />
      );
    });
}

function About({ app: a }: { app: CatalogApp }) {
  const { t, locale } = useI18n();
  return (
    <Card title={t.catalog.about}>
      <div className="flex flex-col gap-2.5">
        <p className="m-0">{a.summary[locale]}</p>
        {a.note && <p className="m-0">{a.note[locale]}</p>}
        <p className="m-0">{t.catalog.passwords}</p>
        {a.gives.length > 0 && (
          <p className="m-0 text-muted text-sm">
            {t.catalog.givesTo}
            {locale === "fr" ? " : " : ": "}
            <span className="break-words font-mono">{a.gives.join(", ")}</span>
          </p>
        )}
        <p className="m-0 text-muted text-sm">
          <a
            href={a.website}
            target="_blank"
            rel="noreferrer"
            className="text-accent underline-offset-3 hover:underline"
          >
            {t.catalog.site}
          </a>
          , {t.catalog.license(a.license)}
        </p>
      </div>
    </Card>
  );
}
