import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { Alert, Instance, Load, Period, StorageLoad } from "@/api/client";
import {
  alertsQuery,
  instancesQuery,
  loadQuery,
  nodeHistoryQuery,
  nodeQuery,
  operationsQuery,
  storageHistoryQuery,
} from "@/api/queries";
import { AlertList, useAlerts } from "@/app/alerts";
import { instanceHref, instanceKey } from "@/app/instances";
import { lineOf, storageShare, sum } from "@/app/load";
import { toTask } from "@/app/tasks";
import { useTitle } from "@/app/title";
import { Card, Facts } from "@/components/Card";
import { Chart } from "@/components/Chart";
import { Figure } from "@/components/Figure";
import { Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { type Share, Shares } from "@/components/Shares";
import { StateBadge, TaskIcon } from "@/components/State";
import { type Messages, useI18n } from "@/i18n/i18n";
import { formatBits, formatNumber, formatPercent, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";
import { usePhone } from "@/lib/phone";
import { AdoptionNotice } from "./AdoptionNotice";
import { FirstSteps, isNew } from "./FirstSteps";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";
import { PeriodChoice, usePeriod } from "./PeriodChoice";
import { SharingInvitation } from "./SharingInvitation";
import { StorageMeters } from "./StorageMeters";

const engineNames = { docker: "Docker", libvirt: "libvirt (KVM)" };
const linked = "text-accent underline-offset-3 hover:underline";

/** One sentence: does the node cope, and what comes first among the rest? */
function headline(t: Messages, name: string, load: Load | undefined, alerts: readonly Alert[]) {
  if (!load?.node) return name;
  const { cpu = 0, cores } = load.node;
  const state = alerts.some((a) => a.kind === "memory")
    ? t.summary.lacksMemory(name)
    : cpu / cores > 0.9
      ? t.summary.busy(name)
      : t.summary.copes(name);
  // The same number as in the header.
  return state + (alerts.length ? t.summary.andMore(alerts.length) : "");
}

export function SummaryPage() {
  const { t } = useI18n();
  const node = useQuery(nodeQuery);
  const list = useQuery(instancesQuery);
  const load = useQuery(loadQuery);
  const alerts = useQuery(alertsQuery);
  const { fresh, loaded } = useAlerts();
  const [period, setPeriod] = usePeriod();
  const phone = usePhone();
  useTitle(t.summary.title);

  const queries = [node, list, load, alerts];
  const failed = queries.find((q) => q.isError);
  const warnings = [...new Set([...(list.data?.warnings ?? []), ...(load.data?.warnings ?? [])])];
  const items = list.data?.items ?? [];
  const beginning = !!list.data && isNew(items);
  const count = (test: (i: Instance) => boolean) => items.filter(test).length;
  const counts = [
    { label: t.instances.all, value: items.length, href: "/instances" },
    {
      label: t.instances.running,
      value: count((i) => i.state === "running"),
      href: "/instances?show=running",
    },
    {
      label: t.instances.stopped,
      value: count((i) => i.state === "stopped"),
      href: "/instances?show=stopped",
    },
    {
      label: t.instances.external,
      value: count((i) => i.ownership !== "managed"),
      href: "/instances?show=external",
    },
  ];
  return (
    <>
      <SectionTabs />
      <PageHeader
        title={
          beginning && node.data
            ? t.firstSteps.ready(node.data.name)
            : headline(t, node.data?.name ?? t.summary.title, load.data, fresh)
        }
      >
        {!phone && <PeriodChoice value={period} onChange={setPeriod} />}
      </PageHeader>
      <AdoptionNotice />
      {failed && (
        <LoadFailure
          error={failed.error}
          retry={() => {
            for (const q of queries) if (q.isError) q.refetch();
          }}
        />
      )}
      {warnings.length > 0 && (
        <Notice tone="warning" title={t.incomplete}>
          {warnings.join(" ")}
        </Notice>
      )}
      {beginning && <FirstSteps items={items} />}
      {(!beginning || fresh.length > 0) && (
        <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,4fr)_minmax(0,3fr)]">
          <Card
            title={t.alerts.toHandle}
            actions={
              <Link href="/alerts" className={`text-sm ${linked}`}>
                {t.alerts.all}
              </Link>
            }
          >
            {loaded ? <AlertList brief items={fresh} empty={t.alerts.none} /> : <Skeleton lines={2} />}
          </Card>
          {!phone && <LastTasks />}
        </div>
      )}
      {load.data ? (
        <>
          <Figures load={load.data} period={period} />
          {phone && !beginning && <LastTasks />}
          {items.length > 0 && <Occupation load={load.data} instances={items} />}
        </>
      ) : (
        load.isPending && (
          <Card>
            <Skeleton lines={5} />
          </Card>
        )
      )}
      <SharingInvitation />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(25rem,100%),1fr))] items-start gap-5">
        {!!load.data?.storage.length && (
          <Card title={t.storage.title}>
            <StorageMeters items={load.data.storage} />
          </Card>
        )}
        <Card title={t.summary.instances}>
          {list.data ? (
            <Facts
              items={counts.map((c) => ({
                label: c.label,
                value: (
                  <Link
                    href={c.href}
                    className={`font-semibold ${linked}`}
                    aria-label={`${c.label} : ${c.value}`}
                  >
                    {c.value}
                  </Link>
                ),
              }))}
            />
          ) : (
            <Skeleton lines={4} />
          )}
        </Card>
        <Card title={t.summary.engines} note={node.data && t.summary.version(node.data.version)}>
          {node.data ? (
            <Facts
              items={node.data.engines.map((e) => ({
                label: engineNames[e.engine],
                value: (
                  <div className="flex flex-wrap items-baseline gap-x-2">
                    <StateBadge state={e.available ? "running" : e.installed ? "failed" : "stopped"}>
                      {e.available
                        ? t.summary.available
                        : e.installed
                          ? t.summary.unavailable
                          : t.summary.notInstalled}
                    </StateBadge>
                    {e.version && <span className="text-muted">{e.version}</span>}
                    {e.error && e.installed && <div className="basis-full text-muted text-sm">{e.error}</div>}
                  </div>
                ),
              }))}
            />
          ) : (
            <Skeleton lines={2} />
          )}
        </Card>
      </div>
    </>
  );
}

/** The last things asked, and how they went. The rest is on the page of the activity. */
function LastTasks() {
  const { t, locale } = useI18n();
  const { data } = useQuery(operationsQuery);
  const last = data?.items.slice(0, 4).map((o) => toTask(o, t, locale));
  return (
    <Card
      title={t.summary.lastTasks}
      actions={
        <Link href="/activity" className={`text-sm ${linked}`}>
          {t.summary.allActivity}
        </Link>
      }
    >
      {!last ? (
        <Skeleton lines={3} />
      ) : last.length ? (
        <ul className="m-0 list-none p-0">
          {last.map((x) => (
            <li
              key={x.id}
              className="flex min-h-10 items-center gap-x-2.5 border-line border-t first:border-t-0"
            >
              <TaskIcon status={x.status} />
              <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2.5 py-1">
                <span className="break-all font-mono text-sm">{x.target}</span>
                <span className="text-muted text-sm">{x.action}</span>
                {x.detail && <span className="basis-full break-words text-danger text-sm">{x.detail}</span>}
              </span>
              <span className="flex-none text-muted text-sm">{x.start}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="m-0 text-muted">{t.tasks.empty}</p>
      )}
    </Card>
  );
}

function Figures({ load, period }: { load: Load; period: Period }) {
  const { t, locale } = useI18n();
  const phone = usePhone();
  const history = useQuery({ ...nodeHistoryQuery(period), enabled: !phone });
  // The one that will need care first.
  const storage = load.storage.toSorted((a, b) => storageShare(b) - storageShare(a))[0];
  const { node } = load;
  if (!node && !storage) return null;

  const size = (n: number) => formatSize(n, locale);
  const percent = (n: number) => formatPercent(n, locale);
  const past = history.data;
  const frame = past && { from: past.from, step: past.step, stale: history.isPlaceholderData };
  const over = (what: string) => t.measures.over(what, t.measures.periods[period]);
  const network = node?.network;
  const traffic = sum(
    t.measures.network,
    lineOf(past, "network_in", t.measures.received),
    lineOf(past, "network_out", t.measures.sent),
  );
  const [cpu, memory] = [lineOf(past, "cpu", t.measures.cpu), lineOf(past, "memory", t.measures.memory)];
  const blank = <div className="h-27.5" />;
  const draw = (line: typeof cpu, what: string, format: (v: number) => string, max?: number) =>
    phone ? null : frame ? (
      <Chart compact {...frame} label={over(what)} lines={line ? [line] : []} max={max} format={format} />
    ) : (
      blank
    );
  return (
    <section
      aria-label={t.summary.resources}
      className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(15.5rem,100%),1fr))] max-sm:grid-cols-2 overflow-hidden rounded-lg border border-line bg-surface"
    >
      {node && (
        <>
          <Figure
            label={t.measures.cpu}
            value={node.cpu === undefined ? "–" : percent((node.cpu / node.cores) * 100)}
            note={t.summary.cores(node.cores, node.cpu === undefined ? "–" : formatNumber(node.cpu, locale))}
          >
            {phone && <Bar part={(node.cpu ?? 0) / node.cores} />}
            {draw(cpu, t.measures.cpu, (v) => percent((v / node.cores) * 100), node.cores)}
          </Figure>
          <Figure
            label={t.measures.memory}
            value={percent((node.memory / node.memory_total) * 100)}
            note={t.detail.of(size(node.memory), size(node.memory_total))}
          >
            {phone && <Bar part={node.memory / node.memory_total} />}
            {draw(memory, t.measures.memory, size, node.memory_total)}
          </Figure>
        </>
      )}
      {storage && <StorageFigure storage={storage} alone={load.storage.length === 1} period={period} />}
      {node && (
        <Figure
          label={t.measures.network}
          value={network ? formatBits(network.received + network.sent, locale) : "–"}
          note={
            network
              ? t.summary.traffic(formatBits(network.received, locale), formatBits(network.sent, locale))
              : ""
          }
        >
          {draw(traffic, t.measures.network, (v) => formatBits(v, locale))}
        </Figure>
      )}
    </section>
  );
}

/** How full it is, without its past. The figure above says it in words. */
const Bar = ({ part }: { part: number }) => (
  <div aria-hidden className="mx-4 mb-4 h-1.5 overflow-hidden rounded-sm bg-track">
    <div className="h-full bg-gauge" style={{ width: `${Math.min(100, part * 100)}%` }} />
  </div>
);

function StorageFigure({ storage, alone, period }: { storage: StorageLoad; alone: boolean; period: Period }) {
  const { t, locale } = useI18n();
  const phone = usePhone();
  const history = useQuery({ ...storageHistoryQuery(storage.name, period), enabled: !phone });
  const size = (n: number) => formatSize(n, locale);
  const line = lineOf(history.data, "used", t.storage.title);
  const used = t.detail.of(size(storage.used), size(storage.capacity));
  return (
    <Figure
      label={t.storage.title}
      value={formatPercent(storageShare(storage), locale)}
      note={alone ? used : `${storage.name}, ${used}`}
    >
      {phone ? (
        <Bar part={storageShare(storage) / 100} />
      ) : history.data ? (
        <Chart
          compact
          from={history.data.from}
          step={history.data.step}
          stale={history.isPlaceholderData}
          label={t.measures.over(`${t.storage.title} ${storage.name}`, t.measures.periods[period])}
          lines={line ? [line] : []}
          max={storage.capacity}
          format={size}
        />
      ) : (
        <div className="h-27.5" />
      )}
    </Figure>
  );
}

/** Parts below this share of the whole are counted together. */
const smallest = 0.05;

function Occupation({ load, instances }: { load: Load; instances: readonly Instance[] }) {
  const { t, locale } = useI18n();
  const [by, setBy] = useState<"memory" | "cpu">("memory");
  const { node } = load;
  if (!node) return null;

  const memory = by === "memory";
  const total = memory ? node.memory_total : (node.cpu ?? 0);
  const show = (n: number) =>
    memory ? formatSize(n, locale) : formatPercent((n / node.cores) * 100, locale);
  const known = new Map(instances.map((i) => [instanceKey(i), i]));
  // What an instance uses already holds what runs inside it.
  const parts = load.instances
    .filter((i) => !i.name.includes("/"))
    .map((i) => ({ i, value: memory ? i.resident : (i.cpu ?? 0) }))
    .filter((p) => p.value > 0)
    .sort((a, b) => b.value - a.value);
  const small = parts.filter((p) => p.value < total * smallest);
  const large = small.length > 1 ? parts.filter((p) => p.value >= total * smallest) : parts;
  const others = small.length > 1 ? small.reduce((n, p) => n + p.value, 0) : 0;
  const all = parts.reduce((n, p) => n + p.value, 0);
  const system = Math.max(0, (memory ? node.memory : total) - all);
  const free = memory ? Math.max(0, node.memory_total - Math.max(node.memory, all)) : 0;

  const part = (id: string, name: string, value: number, rest: Partial<Share> = {}): Share => ({
    id,
    name,
    value,
    text: show(value),
    ...rest,
  });
  const items = [
    ...large.map(({ i, value }) => {
      const found = known.get(instanceKey(i));
      const external = found && found.ownership !== "managed";
      return part(instanceKey(i), external ? t.summary.externalPart(i.name) : i.name, value, {
        kind: external ? "external" : "own",
        href: found && instanceHref(found),
      });
    }),
    part("others", t.summary.others(small.length), others, { href: "/instances?show=running" }),
    part("system", t.summary.system, system, { kind: "system" }),
    part("free", t.summary.free, free, { kind: "free" }),
  ];
  return (
    <Card
      title={t.summary.occupation}
      note={
        memory
          ? t.summary.memoryOf(formatSize(total, locale))
          : t.summary.cpuOf(formatPercent((total / node.cores) * 100, locale))
      }
      actions={
        <SegmentedControl
          look="separate"
          label={t.summary.occupationBy}
          value={by}
          onValueChange={setBy}
          segments={[
            { value: "memory", label: t.measures.memory },
            { value: "cpu", label: t.measures.cpu },
          ]}
        />
      }
    >
      {items.some((i) => i.value > 0) ? (
        <Shares label={t.summary.occupation} items={items} />
      ) : (
        <p className="m-0 text-muted">{t.summary.measuring}</p>
      )}
    </Card>
  );
}
