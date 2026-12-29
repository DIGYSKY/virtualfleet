import { useQuery } from "@tanstack/react-query";
import { alertsQuery } from "@/api/queries";
import { AlertList, useAlerts } from "@/app/alerts";
import { useTitle } from "@/app/title";
import { buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export function AlertsPage() {
  const { t } = useI18n();
  const list = useQuery(alertsQuery);
  const { loaded, fresh, seen } = useAlerts();
  useTitle(t.alerts.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.alerts.title}>
        <Link href="/settings" className={buttonClass()}>
          {t.alerts.settings}
        </Link>
      </PageHeader>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.alerts.toHandle}>
        {loaded ? <AlertList items={fresh} empty={t.alerts.none} /> : <Skeleton lines={3} />}
      </Card>
      {seen.length > 0 && (
        <Card title={t.alerts.seen} note={t.alerts.seenHint}>
          <AlertList items={seen} empty="" />
        </Card>
      )}
    </>
  );
}
