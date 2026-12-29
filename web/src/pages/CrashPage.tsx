import type { ErrorComponentProps } from "@tanstack/react-router";
import { useEffect } from "react";
import { noteCrash, ReportLink } from "@/app/sharing";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

/** A mistake in the interface itself. The rest of the application stays usable. */
export function CrashPage({ error }: Pick<ErrorComponentProps, "error">) {
  const { t } = useI18n();
  useTitle(t.crash.title);
  useEffect(() => noteCrash(error), [error]);
  return (
    <Notice
      tone="danger"
      announce
      title={t.crash.title}
      actions={<Button onClick={() => window.location.reload()}>{t.crash.action}</Button>}
    >
      {t.crash.text}
      <code className="mt-1.5 block break-words font-mono text-sm">
        {error instanceof Error ? error.message : String(error)}
      </code>
      <div className="mt-1.5">
        <ReportLink />
      </div>
    </Notice>
  );
}
