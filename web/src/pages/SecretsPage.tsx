import { useTitle } from "@/app/title";
import { useI18n } from "@/i18n/i18n";
import { Allowed } from "./Forbidden";
import { SettingsHeader } from "./PageHeader";
import { SecretsCard } from "./SecretsCard";

export function SecretsPage() {
  const { t } = useI18n();
  useTitle(t.secrets.title, t.settings.title);
  return (
    <>
      <SettingsHeader />
      <Allowed need="admin" title={t.secrets.title}>
        <SecretsCard />
      </Allowed>
    </>
  );
}
