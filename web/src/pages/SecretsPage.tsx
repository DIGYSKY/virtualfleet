import { useTitle } from "@/app/title";
import { useI18n } from "@/i18n/i18n";
import { Allowed } from "./Forbidden";
import { PageHeader, SectionTabs } from "./PageHeader";
import { SecretsCard } from "./SecretsCard";

export function SecretsPage() {
  const { t } = useI18n();
  useTitle(t.secrets.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.secrets.title}>
        <SecretsCard />
      </Allowed>
    </>
  );
}
