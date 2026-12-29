import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import type { Group } from "@/api/client";
import { groupsQuery } from "@/api/queries";
import { CreateGroup } from "@/app/GroupDialog";
import { GroupMenu } from "@/app/GroupMenu";
import { instancesHref } from "@/app/groups";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { SearchField } from "@/components/Field";
import { Meter } from "@/components/Meter";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { formatNumber, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export type GroupsSearch = { q?: string };
export const readGroupsSearch = (search: Record<string, unknown>): GroupsSearch =>
  search.q ? { q: String(search.q) } : {};

export function GroupsPage() {
  const { t } = useI18n();
  const { q = "" } = useSearch({ from: "/groups" });
  const navigate = useNavigate({ from: "/groups" });
  const list = useQuery(groupsQuery);
  useTitle(t.groups.title);
  const search = (next: string) =>
    navigate({ to: "/groups", search: readGroupsSearch({ q: next }), replace: true });
  const wanted = q.trim().toLowerCase();
  const visible = (list.data?.items ?? []).filter((g) =>
    `${g.name} ${g.description ?? ""}`.toLowerCase().includes(wanted),
  );
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.groups.title}>
        <CreateGroup />
      </PageHeader>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <SearchField label={t.groups.search} value={q} onValueChange={search} className="max-w-120" />
      {list.isPending ? (
        <Card>
          <Skeleton lines={6} />
        </Card>
      ) : visible.length ? (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(24rem,100%),1fr))] items-start gap-4">
          {visible.map((g) => (
            <GroupCard key={g.name} group={g} />
          ))}
        </div>
      ) : (
        !list.isError && (
          <Card>
            <EmptyState
              title={t.groups.noMatch}
              action={<Button onClick={() => search("")}>{t.instances.clear}</Button>}
            />
          </Card>
        )
      )}
    </>
  );
}

function GroupCard({ group: g }: { group: Group }) {
  const { t, locale } = useI18n();
  const size = (n: number) => formatSize(n, locale);
  const number = (n: number) => formatNumber(n, locale);
  const measures = [
    {
      label: t.groups.cpu,
      used: g.usage.vcpu,
      most: g.max_vcpu,
      write: (n: number) => t.groups.cpuOf(number(n)),
    },
    { label: t.groups.memory, used: g.usage.memory, most: g.max_memory, write: size },
    { label: t.groups.disk, used: g.usage.disk, most: g.max_disk, write: size },
    { label: t.groups.instances, used: g.usage.instances, most: g.max_instances, write: number },
  ];
  const bounded = measures.filter((m) => m.most);
  // The number of instances is next to the name already.
  const free = measures.filter((m) => !m.most && m.used && m.label !== t.groups.instances);
  const rules = [
    { label: t.groups.network, value: g.isolated && t.groups.own },
    { label: t.groups.networkOf.ctr, value: g.container_network },
    { label: t.groups.networkOf.vm, value: g.vm_network },
    { label: t.groups.pool, value: g.pool },
  ].filter((r) => r.value);
  const counts = !!(g.max_vcpu || g.max_memory);
  return (
    <Card
      title={g.name}
      note={t.groups.count(g.usage.instances, g.running)}
      actions={<GroupMenu group={g} />}
    >
      <div className="flex flex-col gap-3.5">
        {(g.description || g.project || g.isolated) && (
          <div className="flex flex-wrap items-center gap-2">
            {g.project && <Tag tone="info">{t.groups.ofProject}</Tag>}
            {g.previews && <Tag>{t.previews.group}</Tag>}
            {g.isolated && <Tag>{t.groups.isolated}</Tag>}
            {g.isolated && !g.internet && <Tag>{t.groups.offline}</Tag>}
            {g.description && <span className="min-w-0 break-words text-muted">{g.description}</span>}
          </div>
        )}
        {bounded.length > 0 && (
          <section aria-label={t.groups.quotas} className="flex flex-col gap-3">
            {bounded.map((m) => {
              const share = (m.used / (m.most ?? 1)) * 100;
              return (
                <Meter
                  key={m.label}
                  label={m.label}
                  value={share}
                  tone={share > 100 ? "warning" : "normal"}
                  text={t.groups.of(m.write(m.used), m.write(m.most ?? 0))}
                />
              );
            })}
          </section>
        )}
        {free.length > 0 && <Facts items={free.map((m) => ({ label: m.label, value: m.write(m.used) }))} />}
        {bounded.length + free.length > 0 && <p className="m-0 text-muted text-sm">{t.groups.asked}</p>}
        {rules.length > 0 && <Facts items={rules.map(({ label, value }) => ({ label, value }))} />}
        {counts && !!g.unlimited?.length && <Notice tone="warning" title={t.groups.unlimited(g.unlimited)} />}
        {!!g.outside?.length && <Notice tone="warning" title={t.groups.outside(g.outside)} />}
        {g.usage.instances > 0 && (
          <Link
            href={instancesHref(g.name)}
            className="self-start text-accent underline-offset-3 hover:underline"
          >
            {t.groups.see}
          </Link>
        )}
      </div>
    </Card>
  );
}
