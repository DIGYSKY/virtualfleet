import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { CatalogApp } from "@/api/client";
import { catalogQuery } from "@/api/queries";
import { Choice, InstallWindow } from "@/app/InstallApp";
import { useRights } from "@/app/rights";
import { useAskedSpot } from "@/app/spot";
import { useTitle } from "@/app/title";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

/** The apps that come with VirtualFleet, for whoever has no project yet. */
export function CatalogPage() {
  const { t } = useI18n();
  const { denied } = useRights();
  const list = useQuery(catalogQuery);
  const [chosen, setChosen] = useState<{ app: CatalogApp; round: number }>();
  const [open, setOpen] = useState(false);
  const why = denied("admin");
  const asked = useAskedSpot();
  useTitle(t.catalog.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.catalog.title} />
      <p className="m-0 text-muted">{t.catalog.hint}</p>
      {why && <Notice tone="info" title={why} />}
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {list.isPending ? (
        <Skeleton lines={8} />
      ) : (
        <Choice
          key={asked}
          asked={asked}
          apps={list.data?.items ?? []}
          disabled={!!why}
          onPick={(app) => {
            setChosen({ app, round: (chosen?.round ?? 0) + 1 });
            setOpen(true);
          }}
        />
      )}
      {chosen && <InstallWindow key={chosen.round} start={chosen.app} open={open} onOpenChange={setOpen} />}
    </>
  );
}
