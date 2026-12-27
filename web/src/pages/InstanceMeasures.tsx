import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { Alert, History, InstanceDetail } from "@/api/client";
import { instanceHistoryQuery } from "@/api/queries";
import { lineOf, useInstanceLoads } from "@/app/load";
import { Card } from "@/components/Card";
import { Chart, type ChartLine } from "@/components/Chart";
import { Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { formatBits, formatMoment, formatNumber, formatPercent, formatSize } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";
import { PeriodChoice, usePeriod } from "./PeriodChoice";

const lines = (...all: (ChartLine | undefined)[]) => all.filter((l): l is ChartLine => !!l);

export function InstanceMeasures({ i }: { i: InstanceDetail }) {
  const { t, locale } = useI18n();
  const [period, setPeriod] = usePeriod();
  const history = useQuery(instanceHistoryQuery(i.name, i.type, period));
  const loads = useInstanceLoads();
  const load = loads.of(i);
  const cores = i.vcpu || loads.cores;
  const size = (n: number) => formatSize(n, locale);
  const speed = (n: number) => t.measures.perSecond(size(n));
  const bits = (n: number) => formatBits(n, locale);

  const chart = (
    title: string,
    now: string | undefined,
    draw: (past: History) => Omit<Parameters<typeof Chart>[0], "label" | "from" | "step">,
    empty?: string,
  ): ReactNode => {
    const props = history.data && draw(history.data);
    return (
      <Card title={title} note={now && t.measures.now(now)}>
        {!history.data || !props ? (
          <Skeleton lines={4} />
        ) : !props.lines.length && empty ? (
          <p className="m-0 text-muted">{empty}</p>
        ) : (
          <Chart
            {...props}
            from={history.data.from}
            step={history.data.step}
            stale={history.isPlaceholderData}
            label={t.measures.over(title, t.measures.periods[period])}
          />
        )}
      </Card>
    );
  };
  if (history.isError) return <LoadFailure error={history.error} retry={history.refetch} />;
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2.5">
        <PeriodChoice value={period} onChange={setPeriod} />
        <span className="text-muted text-sm">{t.measures.hint}</span>
      </div>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(26rem,100%),1fr))] items-start gap-5">
        {chart(
          t.measures.cpu,
          load?.cpu !== undefined && cores ? formatPercent((load.cpu / cores) * 100, locale) : undefined,
          (past) => ({
            lines: lines(lineOf(past, "cpu", t.measures.cpu)),
            format: (v) => t.create.cores(formatNumber(v, locale)),
            limit: i.vcpu
              ? { value: i.vcpu, label: t.measures.limit(t.create.cores(formatNumber(i.vcpu, locale))) }
              : undefined,
          }),
        )}
        {chart(t.measures.memory, load && size(load.memory), (past) => ({
          lines: lines(lineOf(past, "memory", t.measures.memory)),
          format: size,
          base: 1024,
          limit: i.memory ? { value: i.memory, label: t.measures.limit(size(i.memory)) } : undefined,
        }))}
        {chart(
          t.measures.network,
          load?.network && bits(load.network.received + load.network.sent),
          (past) => ({
            lines: lines(
              lineOf(past, "network_in", t.measures.received),
              lineOf(past, "network_out", t.measures.sent),
            ),
            format: bits,
          }),
          t.measures.noNetwork,
        )}
        {chart(
          t.measures.disk,
          load?.disk && speed(load.disk.read + load.disk.written),
          (past) => ({
            lines: lines(
              lineOf(past, "disk_read", t.measures.read),
              lineOf(past, "disk_write", t.measures.written),
            ),
            format: speed,
            base: 1024,
          }),
          t.measures.noDisk,
        )}
      </div>
    </>
  );
}

const after = 10 * 60_000;

/** The memory before a stop, when it is what lacked. */
export function MemoryBeforeStop({ i, alert }: { i: InstanceDetail; alert: Alert }) {
  const { t, locale } = useI18n();
  const at = alert.last_at ?? alert.since;
  const until = new Date(Date.parse(at) + after).toISOString();
  const { data } = useQuery(instanceHistoryQuery(i.name, i.type, "1h", until));
  const line = lineOf(data, "memory", t.measures.memory);
  if (!data || !line) return null;
  const size = (n: number) => formatSize(n, locale);
  const moment = formatMoment(at, locale);
  return (
    <Card title={t.measures.beforeStop} note={t.measures.lastHour}>
      <Chart
        label={t.measures.beforeStop}
        lines={[line]}
        from={data.from}
        step={data.step}
        format={size}
        base={1024}
        limit={i.memory ? { value: i.memory, label: t.measures.limit(size(i.memory)) } : undefined}
        mark={{ at, label: t.measures.stopAt(moment) }}
      />
    </Card>
  );
}
