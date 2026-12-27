import { useTitle } from "@/app/title";
import { useI18n } from "@/i18n/i18n";
import { DomainsView } from "./DomainsView";
import { NodeTabs, PageHeader } from "./PageHeader";

export function DomainsPage() {
  const { t } = useI18n();
  useTitle(t.domains.title);
  return (
    <>
      <NodeTabs />
      <PageHeader title={t.domains.title} />
      <DomainsView />
    </>
  );
}
