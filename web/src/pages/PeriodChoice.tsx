import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { Period } from "@/api/client";
import { settingsQuery } from "@/api/queries";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";

const stored = "virtualfleet.period";
const periods: Period[] = ["1h", "24h", "30d", "1y", "all"];

/** The same period from one page to the next. */
export function usePeriod() {
  const [period, setPeriod] = useState(
    () => periods.find((p) => p === localStorage.getItem(stored)) ?? "24h",
  );
  return [
    period,
    (next: Period) => {
      localStorage.setItem(stored, next);
      setPeriod(next);
    },
  ] as const;
}

export function PeriodChoice({ value, onChange }: { value: Period; onChange: (p: Period) => void }) {
  const { t } = useI18n();
  const { data } = useQuery(settingsQuery);
  // Beyond a year only when the history goes that far.
  const longer = (data?.history_days ?? 0) > 365 || value === "all";
  return (
    <SegmentedControl
      look="separate"
      label={t.measures.period}
      value={value}
      onValueChange={onChange}
      segments={periods
        .filter((p) => p !== "all" || longer)
        .map((p) => ({ value: p, label: t.measures.periods[p] }))}
    />
  );
}
