import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { api, ask, type Network } from "@/api/client";
import { entrypointsQuery, groupsQuery, instancesQuery, networksQuery } from "@/api/queries";
import { CreateNetwork } from "@/app/CreateNetwork";
import { instanceHref } from "@/app/instances";
import { isLoopback, type OpenPort, openPorts } from "@/app/networks";
import { projectHref } from "@/app/projects";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { SearchField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { type Messages, useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { BridgeCard } from "./BridgeCard";
import { LoadFailure } from "./LoadFailure";
import { NodeTabs, PageHeader } from "./PageHeader";

export type NetworksSearch = { q?: string };
export const readNetworksSearch = (search: Record<string, unknown>): NetworksSearch =>
  search.q ? { q: String(search.q) } : {};

const typeOf = (n: Network) => (n.engine === "libvirt" ? "vm" : "ctr");

/** What it is, in one line. */
function describe(n: Network, t: Messages) {
  const origin = {
    managed: "",
    orphan: t.networks.orphan,
    external: n.project ? t.networks.byCompose(n.project) : t.networks.external,
  }[n.ownership];
  return [
    t.networks.ofWhom[typeOf(n)],
    n.kind ? t.networks.shortKinds[n.kind] : n.driver,
    ...(n.subnets ?? []),
    n.interface && t.networks.onCard(n.interface),
    n.default && t.networks.isDefault,
    // Docker and libvirt come with their own default network.
    !n.default && origin,
  ]
    .filter(Boolean)
    .join(", ");
}

export function NetworksPage() {
  const { t } = useI18n();
  const { q = "" } = useSearch({ from: "/networks" });
  const navigate = useNavigate({ from: "/networks" });
  const list = useQuery(networksQuery);
  useTitle(t.networks.title);
  const search = (next: string) =>
    navigate({ to: "/networks", search: readNetworksSearch({ q: next }), replace: true });

  const items = list.data?.items ?? [];
  const wanted = q.trim().toLowerCase();
  const visible = items
    .filter((n) =>
      [n.name, n.project, n.interface, ...(n.subnets ?? []), ...n.members.flatMap((m) => [m.name, m.address])]
        .join(" ")
        .toLowerCase()
        .includes(wanted),
    )
    // Those that serve first.
    .sort((a, b) => Number(b.members.length > 0) - Number(a.members.length > 0));
  return (
    <>
      <NodeTabs />
      <PageHeader title={t.networks.title}>
        {list.data && (
          <CreateNetwork
            around={{
              networks: items,
              cards: list.data.cards,
              free: list.data.free_range ?? "",
              free6: list.data.free_range6 ?? "",
            }}
          />
        )}
      </PageHeader>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {!!list.data?.warnings?.length && (
        <Notice tone="warning" title={t.incomplete}>
          {list.data.warnings.join(" ")}
        </Notice>
      )}
      <BridgeCard first />
      <SearchField label={t.networks.search} value={q} onValueChange={search} className="max-w-120" />
      {list.isPending ? (
        <Card>
          <Skeleton lines={6} />
        </Card>
      ) : visible.length ? (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(24rem,100%),1fr))] items-start gap-4">
          {visible.map((n) => (
            <NetworkCard key={`${n.engine}/${n.name}`} network={n} />
          ))}
        </div>
      ) : (
        !list.isError && (
          <Card>
            <EmptyState
              title={items.length ? t.networks.noMatch : t.networks.empty}
              action={
                items.length ? <Button onClick={() => search("")}>{t.instances.clear}</Button> : undefined
              }
            />
          </Card>
        )
      )}
      <BridgeCard />
      <WithoutNetwork />
      <OpenPorts />
    </>
  );
}

/** The projects that are not in the list, and why: someone looks for their network there. */
function WithoutNetwork() {
  const { t } = useI18n();
  const { data: groups } = useQuery(groupsQuery);
  const rows = (groups?.items ?? []).filter((g) => (g.project || g.isolated) && !g.networks.length);
  if (!rows.length) return null;
  return (
    <Card title={t.networks.without}>
      <ul className="m-0 list-none p-0">
        {rows.map((g) => (
          <li
            key={g.name}
            className="flex min-h-8.5 flex-wrap items-center gap-x-3 border-line border-t first:border-t-0"
          >
            {g.project ? (
              <Link href={projectHref(g.name)} className="inline-flex min-h-6 items-center break-all">
                {g.name}
              </Link>
            ) : (
              <span className="break-all">{g.name}</span>
            )}
            <span className="text-muted text-sm">{g.isolated ? t.networks.later : t.networks.shared}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

const shown = 8;

function NetworkCard({ network: n }: { network: Network }) {
  const { t } = useI18n();
  const [all, setAll] = useState(false);
  const { data: instances } = useQuery(instancesQuery);
  const members = all ? n.members : n.members.slice(0, shown);
  const more = n.members.length - members.length;
  return (
    <Card
      title={n.name}
      note={t.networks.count(n.members.length)}
      actions={n.ownership === "managed" && <Removal network={n} />}
    >
      <p className="m-0 text-muted text-sm">{describe(n, t)}</p>
      {n.members.length ? (
        <ul className="m-0 mt-2.5 list-none p-0">
          {members.map((m) => {
            const known = instances?.items.find((i) => i.name === m.name && i.type === m.type);
            return (
              <li
                key={`${m.type}/${m.name}`}
                className="flex min-h-8.5 flex-wrap items-center justify-between gap-x-4 border-line border-t"
              >
                {known ? (
                  <Link href={instanceHref(known)} className="inline-flex min-h-6 items-center break-all">
                    {m.name}
                  </Link>
                ) : (
                  <span className="break-all">{m.name}</span>
                )}
                <span className={m.address ? "font-mono text-sm" : "text-muted text-sm"}>
                  {m.address || t.networks.noAddress}
                </span>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="m-0 mt-2.5">{t.networks.none}</p>
      )}
      {more > 0 && (
        <Button size="sm" variant="quiet" className="mt-1.5" onClick={() => setAll(true)}>
          {t.networks.more(more)}
        </Button>
      )}
    </Card>
  );
}

function Removal({ network: n }: { network: Network }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const removal = useRemoval<Network>({
    call: () =>
      ask(api.DELETE("/networks/{name}", { params: { path: { name: n.name }, query: { type: typeOf(n) } } })),
    done: () => t.networks.removed(n.name),
    failed: () => t.networks.removeFailed(n.name),
    refresh: [networksQuery.queryKey],
  });
  return (
    <>
      <Button
        size="sm"
        aria-label={t.networks.removeOf(n.name)}
        denied={denied("admin") ?? (n.members.length ? t.networks.stillUsed(n.members.length) : undefined)}
        onClick={() => removal.ask(n)}
      >
        {t.networks.remove}
      </Button>
      <ConfirmDialog {...removal.dialog} title={t.networks.removeTitle(n.name)} action={t.networks.remove}>
        {t.networks.removeBody}
      </ConfirmDialog>
    </>
  );
}

function OpenPorts() {
  const { t } = useI18n();
  const { data: instances } = useQuery(instancesQuery);
  const { data: entrypoints } = useQuery(entrypointsQuery);
  if (!instances || !entrypoints) return null;
  const rows = openPorts(instances.items, entrypoints.items);
  const by = (p: OpenPort) => {
    if (!p.from) return t.networks.byEntrypoints(p.entrypoints);
    return p.from.ownership === "managed"
      ? t.networks.published[p.from.type]
      : t.networks.publishedOutside(p.from.project ?? "");
  };
  const columns: Column<OpenPort>[] = [
    {
      id: "port",
      header: t.networks.port,
      width: "14%",
      sortBy: (p) => p.port,
      cell: (p) => (
        <span className="font-mono text-sm">
          {p.port}/{p.protocol}
        </span>
      ),
    },
    {
      id: "target",
      header: t.networks.leadsTo,
      width: "30%",
      sortBy: (p) => p.targets.join(),
      cell: (p) => <span className="break-all font-mono text-sm">{p.targets.join(", ")}</span>,
    },
    { id: "by", header: t.networks.by, width: "30%", sortBy: by, cell: by },
    {
      id: "address",
      header: t.networks.listensOn,
      sortBy: (p) => p.address,
      cell: (p) => {
        if (!p.address) return t.networks.everywhere;
        return isLoopback(p.address) ? t.networks.nodeOnly : p.address;
      },
    },
  ];
  return (
    <Card title={t.networks.ports} note={t.networks.portsNote} flush>
      {rows.length ? (
        <Table label={t.networks.ports} columns={columns} rows={rows} rowKey={(p) => p.key} />
      ) : (
        <EmptyState title={t.networks.noPorts} />
      )}
    </Card>
  );
}
