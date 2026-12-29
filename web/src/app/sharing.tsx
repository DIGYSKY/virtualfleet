import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type Schemas } from "@/api/client";
import { sharingQuery } from "@/api/queries";
import { Facts } from "@/components/Card";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { useErrorText } from "./actions";
import { useRights } from "./rights";

type Change = Schemas["SharingChange"];

/** Saves an answer. `done` says what it means. */
export function useShare() {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [saving, setSaving] = useState<Change>();
  const save = async (change: Change, done: string = t.sharing.saved, hint?: string) => {
    setSaving(change);
    try {
      client.setQueryData(sharingQuery.queryKey, await ask(api.PATCH("/sharing", { body: change })));
      toast.success(done, hint);
    } catch (error) {
      toast.failure(t.sharing.failed, errorText(error));
    } finally {
      setSaving(undefined);
    }
  };
  return { save, saving };
}

/** All that a report holds: in words, then as it leaves. */
export function Sent({
  label,
  report,
}: {
  label: string;
  report: Schemas["StatisticsReport"] | Schemas["ProblemReport"];
}) {
  const { t } = useI18n();
  const s = t.sharing;
  const facts = [
    { label: s.version, value: report.version },
    { label: s.system, value: `${report.system}, ${report.architecture}` },
    ...("kind" in report
      ? [
          { label: s.kind, value: report.kind },
          { label: s.where, value: report.where.join(", ") },
        ]
      : [
          { label: s.vms, value: report.vms },
          { label: s.containers, value: report.containers },
          { label: s.apps, value: report.apps },
          {
            label: s.features,
            value: report.features.map((f) => s.featureNames[f] ?? f).join(", ") || s.noFeature,
          },
          { label: s.first, value: report.first ? s.yes : s.no },
        ]),
  ];
  return (
    <details>
      <summary className="w-fit cursor-pointer font-medium text-accent">{label}</summary>
      <div className="mt-2 max-w-[44rem] rounded-md border border-line bg-surface px-3.5 py-1.5">
        <Facts wide items={facts} />
        <div className="border-line border-t py-2.25">
          <div className="text-muted">{s.raw}</div>
          <code className="mt-1 block break-words font-mono text-xs leading-relaxed">
            {JSON.stringify(report)}
          </code>
        </div>
      </div>
    </details>
  );
}

let crash = "";

/** Keeps an error of the interface for the report that may follow, without the address of the node. */
export function noteCrash(error: unknown) {
  const text = error instanceof Error ? (error.stack ?? `${error.name}: ${error.message}`) : String(error);
  crash = text
    .replaceAll(window.location.origin, "")
    .replaceAll(window.location.hostname, "<host>")
    .slice(0, 3000);
}
export const lastCrash = () => crash;

/** Leads to the report, for those who may send one. */
export function ReportLink() {
  const { t } = useI18n();
  const { can } = useRights();
  if (!can("admin")) return null;
  return (
    <Link href="/report" className="text-accent underline-offset-3 hover:underline">
      {t.report.link}
    </Link>
  );
}
