import { useQuery } from "@tanstack/react-query";
import { instancesQuery, projectsQuery } from "@/api/queries";
import { CreateApp } from "@/app/CreateApp";
import { InstallApp } from "@/app/InstallApp";
import { ProjectDialog } from "@/app/ProjectDialog";
import { besideApps, projectHref } from "@/app/projects";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { EmptyState, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { AppsTable } from "./AppsTable";
import { ForgesCard } from "./ForgesCard";
import { InstanceTable } from "./InstanceTable";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

/** The projects of the node, with their apps. */
export function ProjectsPage() {
  const { t } = useI18n();
  const { can } = useRights();
  const list = useQuery(projectsQuery);
  const { data: instances } = useQuery(instancesQuery);
  const items = list.data?.items ?? [];
  useTitle(t.projects.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.projects.title}>{items.length > 0 && <ProjectDialog known={items} />}</PageHeader>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {list.isPending ? (
        <Card>
          <Skeleton lines={6} />
        </Card>
      ) : (
        !items.length &&
        !list.isError && (
          <Card>
            <EmptyState
              title={t.projects.empty}
              action={
                <div className="flex flex-wrap justify-center gap-2">
                  <ProjectDialog />
                  <Link href="/catalog" className={buttonClass()}>
                    {t.catalog.see}
                  </Link>
                </div>
              }
            >
              {t.projects.emptyHint}
            </EmptyState>
          </Card>
        )
      )}
      {items.map((p) => {
        const beside = besideApps(p, instances?.items);
        const counts = [t.projects.count(p.apps.length), beside.length && t.projects.beside(beside.length)];
        return (
          <Card
            key={p.name}
            title={p.name}
            note={p.description || counts.filter(Boolean).join(", ")}
            actions={
              <>
                <Link href={projectHref(p.name)} className={buttonClass()}>
                  {t.projects.open}
                </Link>
                <InstallApp project={p} />
                <CreateApp project={p} variant="secondary" />
              </>
            }
            flush
          >
            {p.apps.length > 0 && <AppsTable label={p.name} apps={p.apps} />}
            {beside.length > 0 && <InstanceTable label={t.projects.besideOf(p.name)} rows={beside} />}
            {!p.apps.length && !beside.length && (
              <EmptyState title={t.projects.noApp}>{t.projects.noAppHint}</EmptyState>
            )}
          </Card>
        );
      })}
      {can("admin") && <ForgesCard />}
    </>
  );
}
