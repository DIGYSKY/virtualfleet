import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { loadQuery } from "@/api/queries";
import { useTitle } from "@/app/title";
import { Card } from "@/components/Card";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { ImagesView } from "./ImagesView";
import { PageHeader, SectionTabs } from "./PageHeader";
import { PoolsView } from "./PoolsView";
import { StorageMeters } from "./StorageMeters";
import { VolumesView } from "./VolumesView";

const views = ["volumes", "images", "pools"] as const;
type View = (typeof views)[number];

export type StorageSearch = { view?: View; show?: "unused"; q?: string };

export function readStorageSearch(search: Record<string, unknown>): StorageSearch {
  const view = views.find((v) => v === search.view && v !== "volumes");
  if (view) return { view };
  return { ...(search.show === "unused" && { show: "unused" }), ...(!!search.q && { q: String(search.q) }) };
}

export function StoragePage() {
  const { t } = useI18n();
  const search = useSearch({ from: "/storage" });
  const navigate = useNavigate({ from: "/storage" });
  const load = useQuery(loadQuery);
  useTitle(t.storage.full);
  const { view = "volumes" } = search;
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.storage.full} />
      {!!load.data?.storage.length && (
        <Card title={t.storage.space}>
          <div className="pt-1.5">
            <StorageMeters items={load.data.storage} detailed />
          </div>
        </Card>
      )}
      <SegmentedControl
        label={t.storage.views}
        value={view}
        onValueChange={(next) => navigate({ to: "/storage", search: readStorageSearch({ view: next }) })}
        segments={views.map((value) => ({ value, label: t.storage.view[value] }))}
      />
      {view === "volumes" && (
        <VolumesView
          q={search.q ?? ""}
          unused={search.show === "unused"}
          onChange={(next) =>
            navigate({ to: "/storage", search: readStorageSearch({ ...search, ...next }), replace: true })
          }
        />
      )}
      {view === "images" && <ImagesView />}
      {view === "pools" && <PoolsView />}
    </>
  );
}
