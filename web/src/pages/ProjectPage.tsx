import { useQuery } from "@tanstack/react-query";
import { useParams, useRouter } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { api, ask, type Project } from "@/api/client";
import { instancesQuery, projectsQuery, secretsQuery } from "@/api/queries";
import { actionIcons } from "@/app/actions";
import { CreateApp } from "@/app/CreateApp";
import { instancesHref } from "@/app/groups";
import { useImportApps } from "@/app/ImportApps";
import { InstallApp } from "@/app/InstallApp";
import { useIsolation } from "@/app/IsolateProject";
import { instanceHref } from "@/app/instances";
import { useEditProject } from "@/app/ProjectDialog";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import type { MenuAction } from "@/components/Menu";
import { MoreMenu } from "@/components/MoreMenu";
import { Breadcrumbs } from "@/components/Navigation";
import { EmptyState, Skeleton } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { AppsTable } from "./AppsTable";
import { InstanceTable } from "./InstanceTable";
import { LoadFailure } from "./LoadFailure";
import { NotFoundPage } from "./NotFoundPage";
import { SecretsCard } from "./SecretsCard";

export function ProjectPage() {
  const { t } = useI18n();
  const { name } = useParams({ from: "/projects/$name" });
  const list = useQuery(projectsQuery);
  const project = list.data?.items.find((p) => p.name === name);
  useTitle(name);
  if (list.data && !project) return <NotFoundPage />;
  return (
    <>
      <Breadcrumbs items={[{ label: t.projects.title, href: "/projects" }, { label: name }]} />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {project ? <Details key={name} project={project} /> : list.isPending && <Skeleton lines={6} />}
    </>
  );
}

function Details({ project: p }: { project: Project }) {
  const { t } = useI18n();
  const { can } = useRights();
  const imports = useImportApps(p);
  const edition = useEditProject(p);
  const isolation = useIsolation(p);
  const deletion = useDeletion(p);
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <h1 className="heading m-0 break-words text-2xl">{p.name}</h1>
          <p className="m-0 mt-1 max-w-[70ch] break-words text-muted">
            {p.description || t.projects.count(p.apps.length)}
          </p>
          <p className="m-0 mt-2">
            <Tag>{p.isolated ? t.projects.isolated : t.projects.common}</Tag>
          </p>
          {p.vm && (
            <p className="m-0 mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
              <span>
                {t.projects.ownVm}{" "}
                <Link
                  href={instanceHref({ name: p.vm.name, type: "vm", ownership: "managed" })}
                  className="font-medium text-accent underline-offset-3 hover:underline"
                >
                  {p.vm.name}
                </Link>
              </span>
              <StateBadge state={p.vm.state} />
            </p>
          )}
          {!p.vm && !!p.rights?.length && (
            <p className="m-0 mt-2 flex flex-wrap items-center gap-1.5 text-sm">
              <span className="text-muted">{t.compose.granted}</span>
              {p.rights.map((right) => (
                <Tag key={right} tone={right === "node_ports" ? "neutral" : "warning"}>
                  {t.compose.right[right]}
                </Tag>
              ))}
            </p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {p.apps.length > 0 && <CreateApp project={p} />}
          <InstallApp project={p} />
          <MoreMenu
            actions={[
              ...(imports.action ? [imports.action] : []),
              edition.action,
              ...(p.isolated ? [] : [isolation.action]),
              deletion.action,
            ]}
          />
        </div>
      </header>
      {imports.window}
      {edition.window}
      {isolation.window}
      {deletion.window}
      <Card title={t.apps.title} flush>
        {p.apps.length ? (
          <AppsTable label={t.apps.title} apps={p.apps} />
        ) : (
          <EmptyState title={t.projects.noApp} action={<CreateApp project={p} />}>
            {t.projects.noAppHint}
          </EmptyState>
        )}
      </Card>
      <Instances project={p} />
      {can("admin") && <SecretsCard group={p.name} />}
    </>
  );
}

/** Everything in the group of the project, whoever made it: its apps, and the rest. */
function Instances({ project: p }: { project: Project }) {
  const { t } = useI18n();
  const list = useQuery(instancesQuery);
  const rows = (list.data?.items ?? []).filter((i) => i.ownership === "managed" && i.group === p.name);
  if (list.isError) return <LoadFailure error={list.error} retry={list.refetch} />;
  if (!rows.length) return null;
  return (
    <Card
      title={t.projects.machines}
      note={t.instances.count(rows.length)}
      actions={
        <Link href={instancesHref(p.name)} className={buttonClass()}>
          {t.projects.instances}
        </Link>
      }
      flush
    >
      <InstanceTable label={t.projects.machines} rows={rows} />
    </Card>
  );
}

function useDeletion(p: Project): { action: MenuAction; window: ReactNode } {
  const { t } = useI18n();
  const router = useRouter();
  const { can, denied } = useRights();
  const { data: secrets } = useQuery({ ...secretsQuery, enabled: can("admin") });
  const kept = secrets?.items.filter((s) => s.group === p.name).length ?? 0;
  const removal = useRemoval<string>({
    call: async (name) => {
      await ask(api.DELETE("/projects/{name}", { params: { path: { name } } }));
      router.history.push("/projects");
    },
    done: t.projects.removed,
    failed: t.projects.removeFailed,
    refresh: [projectsQuery.queryKey],
  });
  return {
    action: {
      label: t.projects.remove,
      icon: actionIcons.delete,
      danger: true,
      // The reason shows where the action is, as for a role.
      denied: denied("admin") ?? (p.apps.length ? t.projects.notEmpty : undefined),
      onSelect: () => removal.ask(p.name),
    },
    window: (
      <ConfirmDialog {...removal.dialog} title={t.projects.removeTitle(p.name)} action={t.projects.remove}>
        {p.vm ? t.projects.removeBodyVm(p.vm.name) : t.projects.removeBody}
        {kept > 0 && ` ${t.secrets.stayWithGroup(kept, p.name)}`}
      </ConfirmDialog>
    ),
  };
}
