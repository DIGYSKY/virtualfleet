import { useTitle } from "@/app/title";
import { useI18n } from "@/i18n/i18n";
import { DomainsView } from "./DomainsView";
import { PageHeader, SectionTabs } from "./PageHeader";

export function DomainsPage() {
  const { t } = useI18n();
  useTitle(t.domains.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.domains.title} />
      <DomainsView />
    </>
  );
}
