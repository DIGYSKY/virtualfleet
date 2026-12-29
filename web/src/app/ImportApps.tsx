import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";
import { type App, api, ask, type Project, type Repository, type Trigger } from "@/api/client";
import {
  forgesQuery,
  instancesQuery,
  outlineQuery,
  projectsQuery,
  repositoriesQuery,
  repositoryQuery,
  volumesQuery,
} from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SearchField, SelectField, TextField } from "@/components/Field";
import type { MenuAction } from "@/components/Menu";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { TriggerField } from "./AppFields";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { focusFirstError } from "./passwords";
import {
  type AppDraft,
  appName,
  checkApp,
  imageIn,
  nameOf,
  newApp,
  offeredIn,
  rightsOf,
  settle,
  toAppCreate,
} from "./projects";
import { ChooseOnGithub } from "./RepositoryField";
import { useRights } from "./rights";

type Row = { address: string; full: string; name: string; branch: string; port?: string; failure?: unknown };

const shown = 100; // a longer list is searched, not scrolled

/** The button, once there is an access whose repositories can be chosen. */
export function useImportApps(project: Project): { action?: MenuAction; window?: ReactNode } {
  const { t } = useI18n();
  const { can } = useRights();
  const { data } = useQuery({ ...forgesQuery, enabled: can("admin") });
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  if (!data?.items.length) return {};
  return {
    action: {
      label: t.forges.import,
      onSelect: () => {
        setRound(round + 1);
        setOpen(true);
      },
    },
    window: (
      <Choice
        key={round}
        project={project}
        forges={data.items.map((f) => f.name)}
        installs={Object.fromEntries(data.items.map((f) => [f.name, f.install_url]))}
        open={open}
        onOpenChange={setOpen}
      />
    ),
  };
}

function Choice({
  project,
  forges,
  installs,
  open,
  onOpenChange,
}: {
  project: Project;
  forges: readonly string[];
  /** Where to choose the repositories of a GitHub App. */
  installs: Readonly<Record<string, string | undefined>>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const [forge, setForge] = useState(forges[0] ?? "");
  const [search, setSearch] = useState("");
  const [trigger, setTrigger] = useState<Trigger>("commit");
  const [rows, setRows] = useState<Row[]>([]);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const { data: projects } = useQuery(projectsQuery);
  const { data: instances } = useQuery(instancesQuery);
  const { data: volumes } = useQuery(volumesQuery);
  const taken = project.vm
    ? []
    : (volumes?.items.filter((v) => v.engine === "docker").map((v) => v.name) ?? []);
  const apps = projects?.items.flatMap((p) => p.apps) ?? [];

  // One at a time on the node: the last ones may wait.
  const seen = useQueries({
    queries: rows.map((r) =>
      outlineQuery({
        repository: r.address,
        forge,
        ...((trigger === "commit" || trigger === "manual") && r.branch && { branch: r.branch }),
      }),
    ),
  });
  const reading = seen.some((one) => one.isPending);

  const requests = rows.map((r, n) => {
    const outline = seen[n]?.data;
    const draft: AppDraft = { ...newApp(project.vm?.name), name: r.name };
    draft.build = { ...draft.build, repository: r.address, forge, branch: r.branch, trigger, port: r.port };
    const build = settle(draft.build, outline);
    // Nobody would see what the repository gives to its variables.
    const expected = (build.kind === "dockerfile" && imageIn(outline, build)?.variables) || [];
    draft.given = { env: Object.fromEntries(expected.map((v) => [v.name, null])), volumes: {} };
    const all = checkApp(draft, project.name, apps, instances?.items ?? [], t, outline, rightsOf(project));
    // There is no room here for what only this file asks for.
    const wrong: Record<string, string> = {
      ...(all.name && { name: all.name }),
      ...(all.port && { port: all.port }),
      ...(Object.keys(all).some((field) => /^(var|right)\./.test(field)) && { content: t.compose.apart }),
    };
    if (rows.some((o) => o !== r && o.name === r.name)) wrong.name = t.apps.taken(appName(draft));
    const content = seen[n]?.isPending
      ? t.compose.reading
      : seen[n]?.isError
        ? t.compose.unread
        : outline && !offeredIn(outline).length
          ? t.compose.nothing
          : build.kind === "compose"
            ? `${t.compose.kinds.compose} : ${build.compose}`
            : build.kind === "script"
              ? `${t.compose.kinds.script} : ${build.script}`
              : expected.length
                ? `${t.compose.kinds.dockerfile}. ${t.image.later(expected.map((v) => v.name))}`
                : t.compose.kinds.dockerfile;
    return {
      row: r,
      wrong,
      content,
      port: build.port,
      body: toAppCreate(draft, project.name, outline, taken),
    };
  });
  const change = (address: string, next: Partial<Row>) =>
    setRows((now) => now.map((r) => (r.address === address ? { ...r, ...next } : r)));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (!rows.length || requests.some((r) => Object.keys(r.wrong).length)) {
      return focusFirstError(form.current);
    }
    setBusy(true);
    const left: Row[] = [];
    for (const { row, body } of requests) {
      try {
        await ask(api.POST("/projects/{name}/apps", { params: { path: { name: project.name } }, body }));
      } catch (failure) {
        left.push({ ...row, failure });
      }
    }
    await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
    setBusy(false);
    setRows(left);
    if (rows.length > left.length) toast.success(t.forges.imported(rows.length - left.length));
    if (!left.length) onOpenChange(false);
  };

  const failures = rows.filter((r) => r.failure !== undefined).length;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="workspace"
      busy={busy}
      title={t.forges.importTo(project.name)}
      description={t.forges.importHint}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy || reading}>
            {t.forges.importSubmit(rows.length)}
          </Button>
        </>
      }
    >
      <form
        id={id}
        ref={form}
        noValidate
        onSubmit={submit}
        className="grid min-w-0 items-start gap-5 lg:grid-cols-2"
      >
        <Card title={t.forges.repositories}>
          <Fields>
            {forges.length > 1 && (
              <SelectField
                label={t.forges.access}
                options={forges.map((name) => ({ value: name, label: name }))}
                value={forge}
                onValueChange={(next) => {
                  setForge(next);
                  setRows([]);
                }}
              />
            )}
            <SearchField label={t.forges.search} value={search} onValueChange={setSearch} />
            <Offered
              key={forge}
              forge={forge}
              install={installs[forge]}
              search={search}
              apps={apps}
              chosen={rows.map((r) => r.address)}
              onChoose={(r, on) =>
                setRows((now) =>
                  on
                    ? [
                        ...now,
                        {
                          address: r.address,
                          full: r.name,
                          name: nameOf(r.address),
                          branch: r.branch,
                        },
                      ]
                    : now.filter((o) => o.address !== r.address),
                )
              }
            />
          </Fields>
        </Card>
        <div className="flex min-w-0 flex-col gap-4">
          <Card title={t.forges.chosen(rows.length)}>
            <Fields>
              {tried && !rows.length && !busy && <Notice tone="danger" title={t.forges.chooseOne} />}
              {failures > 0 && <Notice tone="danger" announce title={t.forges.importFailed(failures)} />}
              <TriggerField value={trigger} onChange={setTrigger} error={undefined} />
              {requests.map(({ row, wrong, content, port }) => (
                <Chosen
                  key={row.address}
                  row={row}
                  content={content}
                  port={port}
                  forge={forge}
                  trigger={trigger}
                  wrong={tried ? wrong : wrong.content ? { content: wrong.content } : {}}
                  onChange={(next) => change(row.address, next)}
                  onDrop={() => setRows((now) => now.filter((o) => o.address !== row.address))}
                />
              ))}
            </Fields>
          </Card>
          <p className="m-0 text-muted text-sm">{t.forges.importAfter}</p>
        </div>
      </form>
    </Dialog>
  );
}

function Offered({
  forge,
  install,
  search,
  apps,
  chosen,
  onChoose,
}: {
  forge: string;
  install?: string;
  search: string;
  apps: readonly App[];
  chosen: readonly string[];
  onChoose: (r: Repository, on: boolean) => void;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const all = useQuery(repositoriesQuery(forge));
  // A long list is not whole: the forge then searches.
  const wanted = useSettled(search.trim(), 400);
  const further = useQuery({ ...repositoriesQuery(forge, wanted), enabled: !!all.data?.more && !!wanted });
  const source = all.data?.more && wanted && further.data ? further.data : all.data;
  const text = search.trim().toLowerCase();
  const items = (source?.items ?? []).filter((r) => r.name.toLowerCase().includes(text));
  if (all.isPending) return <Skeleton lines={5} />;
  if (all.isError || further.isError) {
    return (
      <Notice
        tone="danger"
        title={t.apps.unreadable}
        actions={<Button onClick={() => (all.isError ? all : further).refetch()}>{t.retry}</Button>}
      >
        {errorText(all.error ?? further.error)}
      </Notice>
    );
  }
  if (!items.length && !further.isFetching) {
    return (
      <EmptyState
        title={install && !source?.items.length ? t.forges.notInstalled : t.forges.none}
        action={install && !source?.items.length && <ChooseOnGithub url={install} />}
      >
        {install && !source?.items.length ? t.forges.notInstalledHint : t.forges.noneHint}
      </EmptyState>
    );
  }
  return (
    <>
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {items.slice(0, shown).map((r) => {
          const same = (address: string) => address.replace(/\.git$/, "").toLowerCase();
          const users = apps.filter((a) => same(a.repository) === same(r.address)).map((a) => a.name);
          return (
            <li key={r.address} className="flex min-w-0 items-start justify-between gap-3">
              <CheckboxField
                label={r.name}
                hint={[users.length && t.forges.already(users), r.description].filter(Boolean).join(" · ")}
                checked={chosen.includes(r.address)}
                onCheckedChange={(on) => onChoose(r, on)}
                className="min-w-0 break-words"
              />
              {r.private && <Tag>{t.forges.private}</Tag>}
            </li>
          );
        })}
      </ul>
      {(source?.more || items.length > shown) && <p className="m-0 text-muted text-sm">{t.forges.more}</p>}
    </>
  );
}

function Chosen({
  row,
  content,
  port,
  forge,
  trigger,
  wrong,
  onChange,
  onDrop,
}: {
  row: Row;
  /** What the repository is deployed with. */
  content: string;
  port: string;
  forge: string;
  trigger: Trigger;
  wrong: Record<string, string>;
  onChange: (next: Partial<Row>) => void;
  onDrop: () => void;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const id = useId();
  const { data } = useQuery(repositoryQuery(row.address, forge));
  const names = [...new Set([row.branch, ...(data?.branches ?? [])].filter(Boolean))];
  return (
    <fieldset
      aria-labelledby={id}
      className="m-0 flex min-w-0 flex-col gap-3 border-0 border-line border-t p-0 pt-3"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 break-words">
          <span id={id} className="font-semibold">
            {row.full}
          </span>
          <span role="status" className="block text-muted text-sm">
            {content}
          </span>
        </div>
        <Button size="sm" aria-label={t.forges.drop(row.full)} onClick={onDrop}>
          {t.forges.remove}
        </Button>
      </div>
      {row.failure !== undefined && <p className="m-0 text-danger text-sm">{errorText(row.failure)}</p>}
      {wrong.content && <p className="m-0 text-danger text-sm">{wrong.content}</p>}
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(10rem,100%),1fr))] items-start gap-3">
        <TextField
          label={t.apps.name}
          error={wrong.name}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={row.name}
          onValueChange={(name) => onChange({ name: name.trim() })}
        />
        {(trigger === "commit" || trigger === "manual") && (
          <SelectField
            label={t.apps.branch}
            options={names.map((name) => ({ value: name, label: name }))}
            value={row.branch}
            onValueChange={(branch) => onChange({ branch })}
          />
        )}
        <TextField
          label={t.apps.port}
          optional
          error={wrong.port}
          inputMode="numeric"
          autoComplete="off"
          value={port}
          onValueChange={(port) => onChange({ port: port.trim() })}
        />
      </div>
    </fieldset>
  );
}
