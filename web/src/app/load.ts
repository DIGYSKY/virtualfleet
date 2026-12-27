import { useQuery } from "@tanstack/react-query";
import type { History, InstanceType, StorageLoad } from "@/api/client";
import { loadQuery } from "@/api/queries";
import type { ChartLine } from "@/components/Chart";
import { instanceKey } from "./instances";

/** What an instance uses now. Nothing when it does not run. */
export function useInstanceLoads() {
  const { data } = useQuery(loadQuery);
  const loads = new Map(data?.instances.map((i) => [instanceKey(i), i]));
  return {
    cores: data?.node?.cores,
    of: (i: { name: string; type: InstanceType }) => loads.get(instanceKey(i)),
  };
}

type Metric = History["series"][number]["metric"];

/** A metric of a history, ready to be drawn. */
export function lineOf(history: History | undefined, metric: Metric, name: string): ChartLine | undefined {
  const series = history?.series.find((s) => s.metric === metric);
  return series && { name, mean: series.mean, peak: series.peak };
}

/** The sum of two lines, where at least one was measured. */
export function sum(name: string, a?: ChartLine, b?: ChartLine): ChartLine | undefined {
  if (!a || !b) return a ?? b;
  return {
    name,
    mean: a.mean.map((v, i) => {
      const other = b.mean[i];
      return v == null && other == null ? null : (v ?? 0) + (other ?? 0);
    }),
  };
}

export const storageShare = (s: StorageLoad) => (s.capacity > 0 ? (s.used / s.capacity) * 100 : 0);

/** Whole days before a storage is full. */
export const daysLeft = (s: StorageLoad, now = Date.now()) =>
  s.full_at ? Math.max(1, Math.round((Date.parse(s.full_at) - now) / 86_400_000)) : undefined;
