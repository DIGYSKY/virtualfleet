import { useTitle } from "@/app/title";
import { buttonClass } from "@/components/Button";
import { EmptyState } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

export function NotFoundPage() {
  const { t } = useI18n();
  useTitle(t.notFound.title);
  return (
    <EmptyState
      title={t.notFound.title}
      action={
        <Link href="/instances" className={buttonClass()}>
          {t.notFound.action}
        </Link>
      }
    />
  );
}
