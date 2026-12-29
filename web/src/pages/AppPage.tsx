import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter, useSearch } from "@tanstack/react-router";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { type App, api, ask, type Operation, type Release, type Schemas } from "@/api/client";
import { appDeletionQuery, appQuery, nodeQuery, projectsQuery, releasesQuery } from "@/api/queries";
import { actionIcons, useErrorText, useFollow } from "@/app/actions";
import { ChangeApp } from "@/app/ChangeApp";
import { ReleaseBadge, useDeployments } from "@/app/deployments";
import { useManaged } from "@/app/HostField";
import { AccessCard, CatalogUpdates, ChangeInstalled, useTemplate } from "@/app/InstalledApp";
import { LinksCard } from "@/app/LinksCard";
import { type LogsStatus, useReleaseLog } from "@/app/logs";
import { PreviewOf, PreviewsCard, PreviewsOffer } from "@/app/PreviewsCard";
import { appHref, asksOf, isOver, projectHref, type Right, shortCommit } from "@/app/projects";
import { AppReach } from "@/app/Reach";
import { actorName, useRights } from "@/app/rights";
import { Suggestions } from "@/app/Suggestions";
import { useTitle } from "@/app/title";
import { UpdateActions, UpdateNotices, useFollows } from "@/app/updates";
import { Button, buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { CheckboxField } from "@/components/Field";
import { LogView } from "@/components/LogView";
import { Breadcrumbs } from "@/components/Navigation";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDuration, formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";
import { Addresses, useAddresses } from "./AppsTable";
import { EntrypointsCard } from "./EntrypointsCard";
import { LoadFailure } from "./LoadFailure";
import { NotFoundPage } from "./NotFoundPage";

export const readAppSearch = (search: Record<string, unknown>): { version?: number } => {
  const version = Number(search.version);
  return Number.isInteger(version) && version > 0 ? { version } : {};
};

const inText = "text-accent underline-offset-3 hover:underline";

export function AppPage() {
  const { t } = useI18n();
  const { name } = useParams({ from: "/apps/$name" });
  const { version } = useSearch({ from: "/apps/$name" });
  const node = useQuery(nodeQuery);
  const list = useQuery(projectsQuery);
  const own = list.data?.items.flatMap((p) => p.apps).find((a) => a.name === name);
  // The previews are not among the apps of their project.
  const other = useQuery({ ...appQuery(name), enabled: !!list.data && !own, retry: false });
  const app = own ?? other.data;
  useTitle(name);
  if (!app && other.isError) return <NotFoundPage />;
  return (
    <>
      <Breadcrumbs
        items={[
          { label: node.data?.name ?? t.nav.node, href: "/" },
          { label: t.projects.title, href: "/projects" },
          ...(app ? [{ label: app.project, href: projectHref(app.project) }] : []),
          ...(app?.preview ? [{ label: app.preview.app, href: appHref(app.preview.app) }] : []),
          { label: name },
        ]}
      />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {app ? <Details key={name} app={app} version={version} /> : !list.isError && <Skeleton lines={6} />}
    </>
  );
}

function Details({ app, version }: { app: App; version?: number }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const deployments = useDeployments(app);
  const shown = version ?? app.latest?.number;
  const template = useTemplate(app);
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <h1 className="heading m-0 break-words text-2xl">{app.name}</h1>
          <div className="mt-1 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-muted">
            {app.state ? <StateBadge state={app.state} /> : <span>{t.apps.noVersion}</span>}
            {app.live && <span>{t.apps.version(app.live.number)}</span>}
            {app.template ? (
              <span>{[template?.title ?? app.template, app.live?.tag].filter(Boolean).join(" ")}</span>
            ) : (
              <span className="break-all font-mono text-sm">{app.repository}</span>
            )}
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="primary"
            busy={deployments.busy === "deploy"}
            denied={denied("operator")}
            onClick={() => deployments.deploy()}
          >
            {t.apps.deploy}
          </Button>
          {app.template ? (
            <ChangeInstalled app={app} template={template} />
          ) : (
            !app.preview && <ChangeApp app={app} />
          )}
          <Deletion app={app} />
        </div>
      </header>
      {app.preview && <PreviewOf of={app.preview} />}
      <Progress app={app} deployments={deployments} />
      <UpdateNotices app={app} deployments={deployments} />
      <Suggestions app={app} />
      <CatalogUpdates app={app} />
      <AppReach app={app} />
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="flex min-w-0 flex-col gap-5">
          {app.previews && <PreviewsCard app={app} />}
          {app.compose && <Services app={app} />}
          <EntrypointsCard app={app} />
          <Versions app={app} shown={shown} deployments={deployments} />
          {!!shown && <VersionLog key={shown} app={app} number={shown} asked={!!version} />}
        </div>
        <div className="flex min-w-0 flex-col gap-5">
          {app.template && <AccessCard app={app} />}
          {app.template ? <Installed app={app} /> : <Choices app={app} />}
          {!app.template && !app.script && !app.preview && (
            <>
              <LinksCard app={app} />
              {!app.previews && <PreviewsOffer app={app} />}
            </>
          )}
        </div>
      </div>
    </>
  );
}

type Service = Schemas["AppService"];
type Deployments = ReturnType<typeof useDeployments>;

/** Where the last version stands, unless it is simply online. */
function Progress({ app, deployments }: { app: App; deployments: Deployments }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const { latest: last, live } = app;
  if (!last) return null;
  const { number, status } = last;
  if (status === "waiting" || status === "building" || status === "deploying") {
    return (
      <Notice
        title={t.apps.progress[status](number)}
        actions={
          // The script of a VM runs then: it is still time.
          (status !== "deploying" || !!app.script) && (
            <Button
              busy={deployments.busy === `cancel ${number}`}
              denied={denied("operator")}
              onClick={() => deployments.cancel(number)}
            >
              {t.apps.cancel}
            </Button>
          )
        }
      >
        {live && (app.script ? t.script.progress(live.number) : t.apps.progressHint(live.number))}
      </Notice>
    );
  }
  if (!last.error) return null;
  if (status === "failed" && last.asks_more) return <Accept app={app} deployments={deployments} />;
  if (status === "failed" && last.missing?.length) {
    return <Grant app={app} number={number} rights={last.missing} deployments={deployments} />;
  }
  return (
    <Notice
      tone={status === "failed" ? "danger" : "warning"}
      title={status === "failed" ? t.apps.failed(number) : t.apps.partly}
      actions={
        <Link href={appHref(app.name, number)} className={buttonClass()}>
          {t.apps.seeLog}
        </Link>
      }
    >
      <p className="m-0 break-words">{last.error}</p>
      {status === "failed" && live && <p className="m-0 mt-1">{t.apps.stillLive(live.number)}</p>}
    </Notice>
  );
}

/** A script asks for a larger VM than before: an administrator decides. */
function Accept({ app, deployments }: { app: App; deployments: Deployments }) {
  const { t } = useI18n();
  const { denied, can } = useRights();
  const [asking, setAsking] = useState(false);
  const number = app.latest?.number ?? 0;
  return (
    <>
      <Notice
        tone="warning"
        title={t.script.more(number)}
        actions={
          <>
            <Button denied={denied("admin")} onClick={() => setAsking(true)}>
              {t.script.accept}
            </Button>
            <Link href={appHref(app.name, number)} className={buttonClass()}>
              {t.apps.seeLog}
            </Link>
          </>
        }
      >
        <p className="m-0 break-words">{app.latest?.error}</p>
        {!can("admin") && <p className="m-0 mt-1">{t.script.adminOnly}</p>}
        {app.live && <p className="m-0 mt-1">{t.apps.stillLive(app.live.number)}</p>}
      </Notice>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={t.script.acceptTitle}
        action={t.script.accept}
        busy={deployments.busy === "deploy"}
        onConfirm={async () => {
          if (await deployments.deploy(undefined, true)) setAsking(false);
        }}
      >
        <p className="m-0 break-words">{app.latest?.error}</p>
        <p className="m-0 mt-3">{t.script.acceptBody}</p>
      </ConfirmDialog>
    </>
  );
}

/** A file of Compose asks for more than its project may do: an administrator decides. */
function Grant({
  app,
  number,
  rights,
  deployments,
}: {
  app: App;
  number: number;
  rights: readonly Right[];
  deployments: Deployments;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { denied, can } = useRights();
  const { data } = useQuery(projectsQuery);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const has = data?.items.find((p) => p.name === app.project)?.rights ?? [];
  const confirm = async () => {
    setBusy(true);
    try {
      await ask(
        api.PATCH("/projects/{name}", {
          params: { path: { name: app.project } },
          body: { rights: [...new Set([...has, ...rights])] },
        }),
      );
      await deployments.deploy();
      setAsking(false);
    } catch (failure) {
      toast.failure(t.compose.grantFailed, errorText(failure));
    } finally {
      setBusy(false);
    }
    client.invalidateQueries({ queryKey: projectsQuery.queryKey });
  };
  const list = (
    <ul className="m-0 mt-1 list-disc pl-5">
      {rights.map((right) => (
        <li key={right}>
          <span className="font-semibold">{t.compose.right[right]}.</span> {t.compose.rightHint[right]}
        </li>
      ))}
    </ul>
  );
  return (
    <>
      <Notice
        tone="warning"
        title={t.compose.missing(number)}
        actions={
          <>
            <Button denied={denied("admin")} onClick={() => setAsking(true)}>
              {t.compose.grantAndDeploy}
            </Button>
            <Link href={appHref(app.name, number)} className={buttonClass()}>
              {t.apps.seeLog}
            </Link>
          </>
        }
      >
        <p className="m-0 break-words">{app.latest?.error}</p>
        {!can("admin") && <p className="m-0 mt-1">{t.compose.adminOnly}</p>}
        {app.live && <p className="m-0 mt-1">{t.apps.stillLive(app.live.number)}</p>}
      </Notice>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={t.compose.grantTitle(app.project)}
        action={t.compose.grantAndDeploy}
        busy={busy}
        onConfirm={confirm}
      >
        {list}
        <p className="m-0 mt-3">{t.compose.grantBody(app.project)}</p>
      </ConfirmDialog>
    </>
  );
}

/** The services of the file, with their containers. */
function Services({ app }: { app: App }) {
  const { t } = useI18n();
  const services = app.services ?? [];
  const columns: Column<Service>[] = [
    {
      id: "service",
      header: t.compose.service,
      cell: (s) => (
        <span className="flex flex-wrap items-baseline gap-x-2">
          <span className="break-words font-semibold">{s.name}</span>
          {!!s.instance && s.instance === app.instance && <Tag>{t.compose.main}</Tag>}
        </span>
      ),
    },
    {
      id: "container",
      header: t.compose.container,
      cell: (s) =>
        s.instance ? (
          <Link href={`/instances/${encodeURIComponent(s.instance)}`} className={`break-all ${inText}`}>
            {s.instance}
          </Link>
        ) : (
          <span className="text-muted">{t.compose.noContainer}</span>
        ),
    },
    {
      id: "state",
      header: t.compose.state,
      width: "12rem",
      cell: (s) => (
        <span className="flex flex-col items-start">
          {s.state && <StateBadge state={s.state} />}
          {s.state === "running" && s.health && (
            <span className={s.health === "unhealthy" ? "text-danger text-sm" : "text-muted text-sm"}>
              {t.compose.health[s.health]}
            </span>
          )}
        </span>
      ),
    },
  ];
  if (!services.length) return null;
  return (
    <Card title={t.compose.services} flush>
      <Table
        label={t.compose.services}
        columns={columns}
        rows={services}
        rowKey={(s) => s.name}
        minWidth={420}
      />
    </Card>
  );
}

/** The settings of an app of the catalog, in the words of its card. */
function Installed({ app }: { app: App }) {
  const { t, locale } = useI18n();
  const template = useTemplate(app);
  const facts: ({ label: string; value: ReactNode } | false)[] = [
    template?.domain !== "none" && { label: t.apps.address, value: <Addresses app={app} /> },
    {
      label: t.catalog.fromCatalog,
      value: template ? (
        <a href={template.website} target="_blank" rel="noreferrer" className={inText}>
          {template.title}
        </a>
      ) : (
        app.template
      ),
    },
    { label: t.catalog.line, value: app.line },
    ...(template?.questions ?? []).map((q) => {
      const value = app.args?.[q.name] ?? "";
      return {
        label: q.label[locale],
        value: q.option ? (value === "true" ? t.catalog.yes : t.catalog.no) : value,
      };
    }),
    !!app.used_by?.length && {
      label: t.catalog.usedBy,
      value: (
        <span className="flex flex-wrap gap-x-3">
          {app.used_by.map((name) => (
            <Link key={name} href={appHref(name)} className={inText}>
              {name}
            </Link>
          ))}
        </span>
      ),
    },
    { label: t.apps.keep, value: app.keep },
  ];
  return (
    <Card title={t.apps.details}>
      <Facts items={facts.filter((f) => !!f)} />
      {app.domain && <p className="m-0 mt-2 text-muted text-sm">{t.apps.domainHint}</p>}
    </Card>
  );
}

function Choices({ app }: { app: App }) {
  const { t, locale } = useI18n();
  const follows = useFollows();
  const managed = useManaged(app.domain ?? "");
  const published = useAddresses()(app).length > 0;
  const mono = (text: string) => <span className="break-all font-mono text-sm">{text}</span>;
  const chosen =
    app.vm && [asksOf({ file: "", ...app.vm }, t, locale), app.vm.network].filter(Boolean).join(", ");
  const facts: ({ label: string; value: ReactNode } | false)[] = [
    { label: t.apps.address, value: <Addresses app={app} /> },
    !app.compose && {
      label: app.script ? t.script.instance : t.apps.instance,
      value: app.instance ? (
        <Link href={`/instances/${encodeURIComponent(app.instance)}`} className={inText}>
          {app.instance}
        </Link>
      ) : (
        t.apps.noInstance
      ),
    },
    { label: t.apps.updates, value: app.preview ? t.previews.follows : follows(app) },
    !!app.forge && { label: t.forges.access, value: app.forge },
    app.compose
      ? { label: t.compose.file, value: mono(app.compose) }
      : app.script
        ? { label: t.script.file, value: mono(app.script) }
        : { label: t.apps.dockerfile, value: mono(app.dockerfile || "Dockerfile") },
    !!chosen && { label: t.script.machine, value: chosen },
    !!app.service && { label: t.compose.published, value: mono(app.service) },
    !!app.context && { label: t.apps.context, value: mono(app.context) },
    !!app.target && { label: t.apps.stage, value: mono(app.target) },
    !!app.port && { label: t.apps.port, value: app.port },
    !!Object.keys(app.args ?? {}).length && {
      label: app.script ? t.script.variables : app.compose ? t.compose.variables : t.apps.args,
      value: mono(
        Object.entries(app.args ?? {})
          .map(([name, value]) => `${name}=${value}`)
          .join(", "),
      ),
    },
    !!app.secret_names?.length && {
      label: app.script ? t.script.secrets : app.compose ? t.compose.modes.secret : t.apps.secrets,
      value: mono(app.secret_names.join(", ")),
    },
    !!Object.keys(app.shared_secrets ?? {}).length && {
      label: t.secrets.shared,
      value: mono(
        Object.entries(app.shared_secrets ?? {})
          .map(([name, secret]) => `${name} (${secret})`)
          .join(", "),
      ),
    },
    { label: t.apps.keep, value: app.keep },
  ];
  return (
    <Card title={t.apps.details}>
      <Facts items={facts.filter((f) => !!f)} />
      {!app.preview && <UpdateActions app={app} />}
      {app.domain && !app.preview && !published && (
        <p className="m-0 mt-2 text-muted text-sm">{managed ? t.apps.domainMade : t.apps.domainHint}</p>
      )}
    </Card>
  );
}

function Versions({ app, shown, deployments }: { app: App; shown?: number; deployments: Deployments }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const list = useQuery(releasesQuery(app.name));
  const [back, setBack] = useState<Release>();
  const [asking, setAsking] = useState(false);
  const columns: Column<Release>[] = [
    {
      id: "number",
      header: t.apps.number,
      width: "11rem",
      cell: (r) => (
        <span className="flex flex-col items-start">
          <Link
            href={appHref(app.name, r.number)}
            aria-label={t.apps.logOf(r.number)}
            aria-current={r.number === shown || undefined}
            className={`${inText} aria-[current]:font-semibold`}
          >
            {t.apps.version(r.number)}
          </Link>
          <ReleaseBadge status={r.status} />
        </span>
      ),
    },
    {
      id: "commit",
      header: app.template ? t.apps.app : t.apps.commit,
      cell: (r) => (
        <span className="break-words">
          {r.message && <span className="block">{r.message}</span>}
          {!!r.restores && <span className="block">{t.apps.restores(r.restores)}</span>}
          <span className="block text-muted text-sm">
            {r.tag && <span className="font-mono">{r.tag} </span>}
            {r.commit && <span className="font-mono">{shortCommit(r)}</span>}{" "}
            {[
              actorName(r.actor, t),
              formatMoment(r.created_at, locale),
              r.started_at && r.finished_at && formatDuration(r.started_at, r.finished_at),
            ]
              .filter(Boolean)
              .join(", ")}
          </span>
        </span>
      ),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      width: "10rem",
      cell: (r) =>
        r.status === "previous" ? (
          <Button
            size="sm"
            aria-label={t.apps.restoreOf(r.number)}
            denied={
              denied("operator") ??
              (app.template && r.branch !== app.line ? t.catalog.otherLine(app.line ?? "") : undefined)
            }
            onClick={() => {
              setBack(r);
              setAsking(true);
            }}
          >
            {t.apps.restore}
          </Button>
        ) : (
          !isOver(r.status) &&
          (r.status !== "deploying" || !!app.script) && (
            <Button
              size="sm"
              aria-label={t.apps.cancelOf(r.number)}
              busy={deployments.busy === `cancel ${r.number}`}
              denied={denied("operator")}
              onClick={() => deployments.cancel(r.number)}
            >
              {t.apps.cancel}
            </Button>
          )
        ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.apps.versions} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton />
          </div>
        ) : list.data?.items.length ? (
          <Table
            label={t.apps.versions}
            columns={columns}
            rows={list.data.items}
            rowKey={(r) => String(r.number)}
            minWidth={520}
          />
        ) : (
          !list.isError && (
            <EmptyState title={t.apps.noVersions}>
              {(app.trigger === "tag" || app.trigger === "release") && t.apps.firstOne[app.trigger]}
            </EmptyState>
          )
        )}
      </Card>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={t.apps.restoreTitle(back?.number ?? 0)}
        action={t.apps.restore}
        busy={deployments.busy === `restore ${back?.number}`}
        onConfirm={async () => {
          if (back && (await deployments.restore(back.number))) setAsking(false);
        }}
      >
        {app.script ? t.script.restore : t.apps.restoreBody}{" "}
        {app.template && back?.tag !== app.live?.tag && t.catalog.updateHint}
        {back && !back.image && (app.script ? t.script.rebuilt : t.apps.rebuilt)}
      </ConfirmDialog>
    </>
  );
}

/** The clone, the build and the start of a version, as they go. */
function VersionLog({ app, number, asked }: { app: App; number: number; asked: boolean }) {
  const { t } = useI18n();
  const box = useRef<HTMLDivElement>(null);
  // It stands below the versions: who chose one wants to see it.
  useEffect(() => {
    if (asked) box.current?.scrollIntoView({ block: "nearest" });
  }, [asked]);
  const errorText = useErrorText();
  const { lines, status, error, retry } = useReleaseLog(app.name, number);
  if (status === "refused") {
    return (
      <Notice tone="danger" title={t.apps.logRefused} actions={<Button onClick={retry}>{t.retry}</Button>}>
        {error && errorText(error)}
      </Notice>
    );
  }
  const notes: Record<Exclude<LogsStatus, "refused">, string> = {
    connecting: t.logs.connecting,
    lost: t.apps.logLost,
    open: t.logs.live,
    ended: "",
  };
  return (
    <div ref={box}>
      <Card title={t.apps.logOf(number)} note={<span role="status">{notes[status]}</span>}>
        <LogView label={t.apps.logOf(number)} lines={lines} times empty={t.apps.logEmpty} />
      </Card>
    </div>
  );
}

function Deletion({ app }: { app: App }) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [keep, setKeep] = useState(false);
  const [busy, setBusy] = useState(false);
  const { data: plan, error, isPending } = useQuery({ ...appDeletionQuery(app.name), enabled: open });
  const volumes = plan?.volumes ?? [];
  const confirm = async () => {
    setBusy(true);
    try {
      const asked = await ask<unknown>(
        api.DELETE("/apps/{name}", {
          params: { path: { name: app.name }, query: { ...(keep && { keep_volumes: true }) } },
        }),
      );
      setOpen(false);
      router.history.push(projectHref(app.project));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      // Its container goes on its own: that task says how it ends.
      if (asked) follow(asked as Operation);
      else toast.success(t.apps.removed(app.name));
    } catch (failure) {
      toast.failure(t.apps.removeFailed(app.name), errorText(failure));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        className="text-danger!"
        icon={actionIcons.delete}
        denied={denied("admin")}
        onClick={() => {
          setKeep(false);
          setOpen(true);
        }}
      >
        {t.apps.remove}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        danger
        title={t.apps.removeTitle(app.name)}
        action={t.apps.remove}
        // Nothing is deleted before the window says what goes with it.
        busy={busy || isPending}
        typeName={volumes.length && !keep ? app.name : undefined}
        onConfirm={confirm}
      >
        <div className="flex flex-col gap-3">
          <p className="m-0">
            {app.script ? t.script.removeBody : app.compose ? t.compose.removeBody : t.apps.removeBody}
          </p>
          {error && <p className="m-0 text-danger">{errorText(error)}</p>}
          {volumes.length > 0 && (
            <>
              {!keep && <p className="m-0 break-words font-semibold">{t.apps.volumes(volumes)}</p>}
              <CheckboxField label={t.apps.keepVolumes} checked={keep} onCheckedChange={setKeep} />
            </>
          )}
        </div>
      </ConfirmDialog>
    </>
  );
}
