import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Project } from "@/api/client";
import { catalogQuery, forgesQuery, instancesQuery, projectsQuery, volumesQuery } from "@/api/queries";
import { Button, type ButtonVariant } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { BuildFields, isAdvancedBuild, PortField, SourceFields } from "./AppFields";
import { useErrorText } from "./actions";
import { Reading, RightFields, useOutline } from "./ComposeFields";
import { isAdvanced, Level } from "./CreateDialog";
import { Fields } from "./CreateEntrypoint";
import { checkLinks, offeredTo } from "./catalog";
import { HostField } from "./HostField";
import { InstanceForm } from "./InstanceForm";
import { LinkFields } from "./LinksCard";
import { focusFirstError } from "./passwords";
import {
  type AppDraft,
  addAppCommand,
  appHref,
  appName,
  type BuildDraft,
  checkApp,
  filled,
  grantCommand,
  imageIn,
  kinds,
  missingRights,
  newApp,
  nothingGiven,
  offeredIn,
  rightsOf,
  settle,
  toAppCreate,
  type VariableRow,
  withContainer,
} from "./projects";
import { useRights } from "./rights";
import { SecretScope } from "./SecretChoice";
import { touched } from "./settings";

/** The button and its window. Closing keeps what was typed, until the page is left. */
export function CreateApp({ project, variant = "primary" }: { project: Project; variant?: ButtonVariant }) {
  const { t } = useI18n();
  const { can, denied } = useRights();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: instances } = useQuery(instancesQuery);
  const { data: projects } = useQuery(projectsQuery);
  const { data: volumes } = useQuery({ ...volumesQuery, enabled: can("admin") });
  const forges = useQuery({ ...forgesQuery, enabled: can("admin") }).data?.items ?? [];
  const [open, setOpen] = useState(false);
  const { data: catalog } = useQuery({ ...catalogQuery, enabled: open });
  const [kept, setDraft] = useState<AppDraft>(() => newApp(project.vm?.name));
  const [picked, setPicked] = useState(false); // the access
  // The only access is most likely the right one: its repositories show at once.
  const only = forges.length === 1 && !picked && !kept.build.repository ? forges[0] : undefined;
  const draft = only ? { ...kept, build: { ...kept.build, forge: only.name } } : kept;
  const [advanced, setAdvanced] = useState(false);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const id = useId();

  const seen = useOutline(draft.build, open);
  const { outline } = seen;
  const settled = settle(draft.build, outline);
  const composed = settled.kind === "compose";
  const scripted = settled.kind === "script";
  const others = outline && !draft.build.kind ? offeredIn(outline).filter((k) => k !== settled.kind) : [];
  // What nobody chose is not known yet.
  const waiting =
    seen.reading &&
    (!draft.build.kind ||
      (composed && !settled.compose) ||
      (scripted && !settled.script) ||
      (settled.kind === "dockerfile" && !outline));
  // Only the apps of the project are in a VM of its own.
  const taken = project.vm
    ? []
    : (volumes?.items.filter((v) => v.engine === "docker").map((v) => v.name) ?? []);
  const container = filled(draft, outline, taken);
  const has = rightsOf(project);
  const asked = composed ? missingRights(outline, has) : [];
  const grants = draft.grants.filter((right) => asked.includes(right));
  const name = appName(draft);
  const offered = scripted ? [] : offeredTo(project.apps, catalog?.items ?? []);
  const badLinks = checkLinks(scripted ? [] : draft.links, t);
  const all = checkApp(
    draft,
    project.name,
    projects?.items.flatMap((p) => p.apps) ?? [],
    instances?.items ?? [],
    t,
    outline,
    has,
    taken,
  );
  for (const [app, why] of Object.entries(badLinks)) all[`link.${app}`] = why;
  const wrong: Record<string, string> = tried ? all : name && all.name ? { name: all.name } : {};
  const request = toAppCreate(draft, project.name, outline, taken);
  const edit = (change: Partial<AppDraft>) => {
    setRefusal(undefined);
    setDraft((now) => ({ ...now, ...change }));
  };
  const build = {
    value: settled,
    edit: (change: Partial<BuildDraft>) => {
      if ("forge" in change) setPicked(true);
      const build = { ...draft.build, ...change };
      if (build.repository === draft.build.repository) return edit({ build });
      // What was given to the files of the other one means nothing here.
      const own = (rows: VariableRow[]) => rows.filter((r) => r.free);
      edit({ build: { ...build, args: own(build.args), secrets: own(build.secrets) }, given: nothingGiven });
    },
    wrong,
  };
  const change = (next: boolean) => {
    setTried(false);
    setRefusal(undefined);
    setOpen(next);
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const mistakes = Object.keys(all);
    if (mistakes.length) {
      const inBuild = [
        "name",
        "repository",
        "trigger",
        "port",
        "domain",
        "dockerfile",
        "context",
        "compose",
        "script",
      ];
      const isShown = (f: string) => inBuild.includes(f) || /^(var|right|link)\./.test(f);
      if (mistakes.some((f) => isAdvancedBuild(f) || (!isShown(f) && isAdvanced(f, "ctr"))))
        setAdvanced(true);
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    try {
      const path = { name: project.name };
      if (grants.length) {
        await ask(api.PATCH("/projects/{name}", { params: { path }, body: { rights: [...has, ...grants] } }));
        // The project is granted, whatever becomes of the app.
        client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      }
      await ask(api.POST("/projects/{name}/apps", { params: { path }, body: request }));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      change(false);
      setDraft(newApp(project.vm?.name));
      setPicked(false);
      toast.success(t.apps.asked(1));
      router.history.push(appHref(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const count = Object.keys(wrong).length;
  const image = settled.kind === "dockerfile" ? imageIn(outline, settled) : undefined;
  const note =
    !image || image.problem || image.variables.length
      ? undefined
      : image.example
        ? t.env.emptyExample(image.example)
        : t.env.noExample(image.file);
  return (
    <>
      <Button variant={variant} denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.apps.add}
      </Button>
      <Dialog
        open={open}
        onOpenChange={change}
        size="workspace"
        initialFocus={first}
        busy={busy}
        title={t.apps.addTo(project.name)}
        toolbar={<Level advanced={advanced} onChange={setAdvanced} />}
        footer={
          <>
            <Button onClick={() => change(false)}>{t.cancel}</Button>
            <Button type="submit" form={id} variant="primary" busy={busy || waiting}>
              {t.apps.submit}
            </Button>
          </>
        }
      >
        <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_22rem]">
          <SecretScope value={project.name}>
            <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-5">
              <div className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(22rem,100%),1fr))] items-start gap-5">
                <div className="flex min-w-0 flex-col gap-5">
                  <Card title={t.apps.source}>
                    <Fields>
                      <SourceFields {...build} first={first} />
                      <TextField
                        label={t.apps.name}
                        hint={composed ? t.compose.names : scripted ? t.script.names : t.apps.nameHint}
                        error={wrong.name}
                        mono
                        autoComplete="off"
                        autoCapitalize="off"
                        spellCheck={false}
                        value={name}
                        onValueChange={(next) => edit({ name: next.trim() })}
                      />
                    </Fields>
                  </Card>
                  <Card title={t.apps.online}>
                    <Fields>
                      <PortField {...build} outline={outline} />
                      <HostField
                        label={t.apps.domain}
                        hint={t.apps.domainHint}
                        madeHint={t.apps.domainMade}
                        optional
                        error={wrong.domain}
                        value={draft.domain}
                        onValueChange={(domain) => edit({ domain })}
                      />
                      {draft.domain && (
                        <CheckboxField
                          label={t.apps.https}
                          hint={t.apps.httpsHint}
                          checked={draft.https}
                          onCheckedChange={(https) => edit({ https })}
                        />
                      )}
                    </Fields>
                  </Card>
                  {offered.length > 0 && (
                    <Card title={t.catalog.links}>
                      <Fields>
                        <p className="m-0 text-muted text-sm">{t.catalog.linksHint}</p>
                        <LinkFields
                          offered={offered}
                          links={draft.links}
                          onChange={(links) => edit({ links })}
                          wrong={badLinks}
                        />
                      </Fields>
                    </Card>
                  )}
                </div>
                <Card title={t.apps.build}>
                  <Fields>
                    <SegmentedControl
                      label={t.compose.kind}
                      look="separate"
                      segments={kinds.map((value) => ({
                        value,
                        label: t.compose.kinds[value],
                      }))}
                      value={settled.kind}
                      onValueChange={(kind) => build.edit({ kind, port: undefined })}
                    />
                    {others.length > 0 && (
                      <p className="m-0 text-muted text-sm">
                        {t.script.also(others.map((kind) => t.compose.kinds[kind]))}
                      </p>
                    )}
                    <Reading {...seen} />
                    <BuildFields {...build} advanced={advanced} outline={outline} home={project.vm} />
                    {composed && (
                      <RightFields
                        project={project.name}
                        has={has}
                        outline={outline}
                        granted={grants}
                        onChange={(next) => edit({ grants: next })}
                        wrong={wrong}
                      />
                    )}
                  </Fields>
                </Card>
              </div>
              <h3 className="heading m-0 mt-2 text-xl">
                {composed ? t.compose.settings : scripted ? t.script.settings : t.apps.container}
              </h3>
              {composed || scripted ? (
                <p className="m-0 max-w-[70ch] text-muted">
                  {composed ? t.compose.settingsHint : t.script.settingsHint}
                </p>
              ) : (
                <InstanceForm
                  // The networks that it can have are those of its project.
                  draft={container.parent ? container : { ...container, group: project.name }}
                  edit={(next) => edit(withContainer(draft, next, outline, taken))}
                  wrong={wrong}
                  advanced={advanced}
                  edited={new Set(touched(draft.container))}
                  without={["identity", "image"]}
                  variablesNote={note}
                />
              )}
            </form>
          </SecretScope>
          <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.apps.addFailed}>
                {errorText(refusal)}
              </Notice>
            )}
            {tried && count > 0 && <Notice tone="danger" title={t.create.fix(count)} />}
            <CodeBlock
              label={t.create.command}
              code={[
                ...(grants.length ? [grantCommand(project.name, grants)] : []),
                addAppCommand(request, project.name),
              ].join("\n")}
            />
            <p className="m-0 text-muted text-sm">
              {composed ? t.compose.afterwards : scripted ? t.script.afterwards : t.apps.afterwards}
            </p>
          </aside>
        </div>
      </Dialog>
    </>
  );
}
