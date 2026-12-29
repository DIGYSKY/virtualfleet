import { ApiError } from "@/api/client";
import { useErrorText } from "@/app/actions";
import { ReportLink } from "@/app/sharing";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

export function LoadFailure({ error, retry }: { error: unknown; retry: () => void }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  return (
    <Notice tone="danger" announce title={t.loadFailed} actions={<Button onClick={retry}>{t.retry}</Button>}>
      {errorText(error)}
      {(!(error instanceof ApiError) || error.code === "internal") && (
        <div className="mt-1">
          <ReportLink />
        </div>
      )}
    </Notice>
  );
}
