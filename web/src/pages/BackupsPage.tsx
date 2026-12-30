import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { destinationsQuery } from "@/api/queries";
import { ExportOffer } from "@/app/ExportOffer";
import { useTitle } from "@/app/title";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { BackupsView } from "./BackupsView";
import { DestinationsView, TakeKey } from "./DestinationsView";
import { PageHeader, SectionTabs } from "./PageHeader";
import { SchedulesView } from "./SchedulesView";

const views = ["list", "schedules", "destinations"] as const;
type View = (typeof views)[number];

export type BackupsSearch = { view?: View; q?: string };

export function readBackupsSearch(search: Record<string, unknown>): BackupsSearch {
  const view = views.find((v) => v === search.view && v !== "list");
  if (view) return { view };
  return search.q ? { q: String(search.q) } : {};
}

export function BackupsPage() {
  const { t } = useI18n();
  const { view = "list", q = "" } = useSearch({ from: "/backups" });
  const navigate = useNavigate({ from: "/backups" });
  const { data: destinations } = useQuery(destinationsQuery);
  useTitle(t.backups.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.backups.title} />
      {!!destinations?.items.length && !destinations.key_saved && (
        <Notice tone="warning" title={t.backupKey.unsaved} actions={<TakeKey />}>
          {t.backupKey.unsavedHint}
        </Notice>
      )}
      <SegmentedControl
        label={t.backups.views}
        value={view}
        onValueChange={(next) => navigate({ search: next === "list" ? {} : { view: next } })}
        segments={views.map((value) => ({ value, label: t.backups.view[value] }))}
      />
      {view === "list" && <ExportOffer />}
      {view === "list" && (
        <BackupsView
          q={q}
          onSearch={(next) => navigate({ search: next ? { q: next } : {}, replace: true })}
        />
      )}
      {view === "schedules" && <SchedulesView />}
      {view === "destinations" && <DestinationsView />}
    </>
  );
}
