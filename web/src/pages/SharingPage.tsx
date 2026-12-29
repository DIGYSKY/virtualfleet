import { useQuery } from "@tanstack/react-query";
import type { Schemas } from "@/api/client";
import { sharingQuery } from "@/api/queries";
import { Sent, useShare } from "@/app/sharing";
import { useTitle } from "@/app/title";
import { buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { CheckboxField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatNumber } from "@/lib/format";
import { Link } from "@/lib/link";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export function SharingPage() {
  const { t } = useI18n();
  useTitle(t.sharing.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.sharing.title}>
        <Choices />
      </Allowed>
    </>
  );
}

function Choices() {
  const { t } = useI18n();
  const sharing = useQuery(sharingQuery);
  return (
    <>
      {sharing.isError && <LoadFailure error={sharing.error} retry={sharing.refetch} />}
      {sharing.data ? (
        <>
          {!sharing.data.published && (
            <Notice title={t.sharing.byHand}>
              <p className="m-0">{t.sharing.byHandHint}</p>
            </Notice>
          )}
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(26rem,100%),1fr))] items-start gap-5">
            <Statistics s={sharing.data} />
            <Errors s={sharing.data} />
          </div>
        </>
      ) : (
        sharing.isPending && (
          <Card>
            <Skeleton lines={4} />
          </Card>
        )
      )}
      <Card title={t.report.title}>
        <p className="m-0 mb-3.5 max-w-[75ch]">{t.report.intro}</p>
        <Link href="/report" className={buttonClass()}>
          {t.report.title}
        </Link>
      </Card>
    </>
  );
}

function Statistics({ s }: { s: Schemas["Sharing"] }) {
  const { t, locale } = useI18n();
  const { save, saving } = useShare();
  const on = s.statistics === "on";
  return (
    <Card title={t.sharing.statistics}>
      <div className="flex flex-col gap-3.5">
        <CheckboxField
          label={t.sharing.statisticsLabel}
          hint={t.sharing.statisticsHint}
          checked={on}
          disabled={!!saving}
          onCheckedChange={(statistics) => save({ statistics })}
        />
        {on && s.published && (
          <>
            <p className="m-0 font-medium">
              {s.installations
                ? t.sharing.thanksWith(formatNumber(s.installations, locale))
                : t.sharing.thanks}
            </p>
            <Facts
              wide
              items={[
                { label: t.sharing.sent, value: s.sent_at ? formatAt(s.sent_at, locale) : t.sharing.notSent },
              ]}
            />
          </>
        )}
        {on && s.error && (
          <Notice tone="warning" title={t.sharing.sendFailed}>
            <p className="m-0">{t.sharing.sendFailedHint}</p>
            <p className="m-0 mt-1 break-words text-muted text-sm">{s.error}</p>
          </Notice>
        )}
        <Sent label={t.sharing.see} report={s.report} />
        <a
          href={t.sharing.totalsHref}
          target="_blank"
          rel="noreferrer"
          className="w-fit text-accent underline-offset-3 hover:underline"
        >
          {t.sharing.totals}
        </a>
      </div>
    </Card>
  );
}

function Errors({ s }: { s: Schemas["Sharing"] }) {
  const { t } = useI18n();
  const { save, saving } = useShare();
  return (
    <Card title={t.sharing.errors}>
      <div className="flex flex-col gap-3.5">
        <CheckboxField
          label={t.sharing.errorsLabel}
          hint={t.sharing.errorsHint}
          checked={s.errors}
          disabled={!!saving}
          onCheckedChange={(errors) => save({ errors })}
        />
        <Sent label={t.sharing.errorsSee} report={s.problem} />
      </div>
    </Card>
  );
}
