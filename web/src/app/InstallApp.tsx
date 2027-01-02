import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import { ArrowLeft } from "lucide-react";
import { type FormEvent, type RefObject, useId, useRef, useState } from "react";
import { api, ask, type CatalogApp, type Project } from "@/api/client";
import { catalogQuery, groupsQuery, instancesQuery, projectsQuery } from "@/api/queries";
import { AppLogo } from "@/components/AppLogo";
import { Button, type ButtonVariant } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SearchField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { usePhone } from "@/lib/phone";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import {
  type Category,
  categories,
  checkInstall,
  findApps,
  freeName,
  type InstallDraft,
  installCommand,
  newInstall,
  shortName,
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
  const phone = usePhone();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={variant}
        aria-label={t.catalog.install}
        denied={denied("admin")}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {phone ? t.catalog.installShort : t.catalog.install}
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
          shortName(draft.template),
          [...apps, ...(instances?.items ?? [])].map((a) => a.name),
        )
      : "");
  const known = projects?.items ?? [];
  // One project, or none, leaves nothing to choose.
  const alone = known.filter((p) => p.vm);
  const usual = !projects || known.length > 1 ? "" : (known[0]?.name ?? fresh);
  // Nobody has tried an app of the community: a VM of its own is a better place.
  const target =
    project?.name ?? picked ?? (chosen?.community && alone.length === 1 ? (alone[0]?.name ?? usual) : usual);
  const exposed = chosen?.community && !(project ?? known.find((p) => p.name === target))?.vm;
  const made = typed ?? freeName(shortName(draft?.template ?? ""), ["default", ...known.map((p) => p.name)]);
  const into = target === fresh ? made : target;
  const all = draft && chosen ? checkInstall(draft, name, chosen, apps, instances?.items ?? [], t) : {};
  if (!target) all.project = t.catalog.chooseProject;
  const badProject = target === fresh && projectMistake(made, known, t);
  if (badProject) all["project.name"] = badProject;
  const small = !!chosen && chosen.questions.length <= 2;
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
      // Two answers do not need the whole screen.
      size={small ? "form" : "workspace"}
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
        <div className={clsx("grid items-start gap-5", !small && "xl:grid-cols-[minmax(0,1fr)_24rem]")}>
          <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
            {chosen.community && (
              <Notice tone="warning" title={t.catalog.untried}>
                <p className="m-0">{t.catalog.untriedHint}</p>
                {exposed && <p className="m-0 mt-1.5">{t.catalog.preferVm}</p>}
              </Notice>
            )}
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

/** The apps that VirtualFleet has tried, or those of the community, by category. */
export function Choice({
  apps,
  onPick,
  disabled,
  asked,
}: {
  apps: readonly CatalogApp[];
  onPick: (a: CatalogApp) => void;
  disabled?: boolean;
  /** The name of one that must be in sight. */
  asked?: string;
}) {
  const { t, locale } = useI18n();
  const [part, setPart] = useState<"tried" | "community">(() =>
    apps.some((a) => a.name === asked && a.community) ? "community" : "tried",
  );
  const [text, setText] = useState("");
  const [only, setOnly] = useState<Category | "all">("all");
  const community = part === "community";
  const found = findApps(apps, { community, category: only, text });
  const elsewhere = findApps(apps, { community: !community, category: only, text }).length;
  const present = categories.filter((c) => apps.some((a) => a.category === c && !!a.community === community));
  const other = () => setPart(community ? "tried" : "community");
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-end gap-3">
          <SegmentedControl
            label={t.catalog.part}
            segments={[
              { value: "tried", label: t.catalog.tried, count: apps.filter((a) => !a.community).length },
              {
                value: "community",
                label: t.catalog.community,
                count: apps.filter((a) => a.community).length,
              },
            ]}
            value={part}
            onValueChange={(next) => {
              setPart(next);
              setOnly("all");
            }}
          />
          <SearchField
            label={t.catalog.search}
            value={text}
            onValueChange={setText}
            className="min-w-0 flex-1 basis-56"
          />
          <div className="w-full sm:w-56">
            <SelectField
              label={t.catalog.kind}
              options={[
                { value: "all", label: t.catalog.allKinds },
                ...present.map((c) => ({ value: c, label: t.catalog.category[c] })),
              ]}
              value={only}
              onValueChange={setOnly}
            />
          </div>
        </div>
        <p className="m-0 text-muted text-sm">{community ? t.catalog.communityHint : t.catalog.triedHint}</p>
      </div>
      {!found.length && (
        <EmptyState
          title={t.catalog.nothing}
          action={
            elsewhere > 0 && <Button onClick={other}>{t.catalog.lookThere(elsewhere, !community)}</Button>
          }
        />
      )}
      {categories.map((category) => {
        const list = found.filter((a) => a.category === category);
        return (
          !!list.length && (
            <section key={category} aria-label={t.catalog.category[category]}>
              <h3 className="heading m-0 mb-2.5 text-lg">{t.catalog.category[category]}</h3>
              <ul className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(17rem,100%),1fr))] gap-3.5 p-0">
                {list.map((a) => (
                  <li key={a.name} data-spot={a.name} className="flex">
                    <button
                      type="button"
                      disabled={disabled}
                      onClick={() => onPick(a)}
                      className="flex w-full items-start gap-3 rounded-lg border border-line bg-surface p-4 text-left enabled:hover:border-accent disabled:cursor-not-allowed"
                    >
                      <AppLogo file={a.logo} title={a.title} />
                      <span className="flex min-w-0 flex-1 flex-col gap-1">
                        <span className="flex w-full flex-wrap items-baseline justify-between gap-x-3">
                          <span className="font-semibold text-accent">{a.title}</span>
                          <span className="min-w-0 break-all text-muted text-sm">{a.lines[0]?.version}</span>
                        </span>
                        {/* Nobody has translated those of the community. */}
                        <span lang={a.community ? "en" : undefined}>{a.summary[locale]}</span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )
        );
      })}
      <p className="m-0 text-muted text-sm">{t.catalog.marks}</p>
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
  const asked = a.questions.filter((q) => installing || !q.fixed);
  const fields = (list: typeof asked) =>
    list.map((q) => {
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
          optional={q.optional}
          hint={[q.hint?.[locale], installing && q.fixed && t.catalog.fixed].filter(Boolean).join(" ")}
          error={wrong[`answer.${q.name}`]}
          {...plain}
          value={answers[q.name] ?? ""}
          onValueChange={(value) => set(value.trim())}
        />
      );
    });
  const more = asked.filter((q) => q.optional);
  return (
    <>
      {fields(asked.filter((q) => !q.optional))}
      {more.length > 0 && (
        <details>
          <summary className="cursor-pointer font-medium">{t.catalog.more(more.length)}</summary>
          <p className="mt-1.5 mb-3 text-muted text-sm">{t.catalog.moreHint}</p>
          <Fields>{fields(more)}</Fields>
        </details>
      )}
    </>
  );
}

function About({ app: a }: { app: CatalogApp }) {
  const { t, locale } = useI18n();
  return (
    <Card title={t.catalog.about}>
      <div className="flex flex-col gap-2.5">
        <div className="flex items-start gap-3">
          <AppLogo file={a.logo} title={a.title} />
          <p className="m-0 min-w-0" lang={a.community ? "en" : undefined}>
            {a.summary[locale]}
          </p>
        </div>
        {a.note && <p className="m-0">{a.note[locale]}</p>}
        <p className="m-0">{t.catalog.passwords}</p>
        {a.gives.length > 0 && (
          <p className="m-0 text-muted text-sm">
            {t.catalog.givesTo}
            {locale === "fr" ? " : " : ": "}
            <span className="break-words font-mono">{a.gives.join(", ")}</span>
          </p>
        )}
        {a.community && (
          <>
            <Made title={t.catalog.images} list={a.images ?? []} />
            {!!a.volumes?.length && <Made title={t.catalog.volumes} list={a.volumes} />}
            <p className="m-0">{t.catalog.noRight}</p>
          </>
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
          {a.license && <>, {t.catalog.license(a.license)}</>}
          {a.source && (
            <>
              ,{" "}
              <a
                href={a.source}
                target="_blank"
                rel="noreferrer"
                className="text-accent underline-offset-3 hover:underline"
              >
                {t.catalog.source}
              </a>
            </>
          )}
        </p>
      </div>
    </Card>
  );
}

function Made({ title, list }: { title: string; list: readonly string[] }) {
  return (
    <div>
      <div className="font-medium">{title}</div>
      <ul className="m-0 list-none p-0 text-sm">
        {list.map((name) => (
          <li key={name} className="break-all font-mono">
            {name}
          </li>
        ))}
      </ul>
    </div>
  );
}
