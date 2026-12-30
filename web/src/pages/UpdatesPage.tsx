import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type Updates } from "@/api/client";
import { isUpdating, settingsQuery, updatesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { InstallUpdate, UpdateResult } from "@/app/InstallUpdate";
import { External, News, repository } from "@/app/News";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { CheckboxField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

// The same commands as in internal/cli/version.go.
const update = "sudo apt update && sudo apt install --only-upgrade virtualfleet";
const install = "curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh";

export function UpdatesPage() {
  const { t } = useI18n();
  const updates = useQuery(updatesQuery);
  useTitle(t.updates.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      {updates.isError && <LoadFailure error={updates.error} retry={updates.refetch} />}
      {updates.data ? (
        <>
          {updates.data.attempt && <UpdateResult attempt={updates.data.attempt} />}
          <State u={updates.data} />
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(26rem,100%),1fr))] items-start gap-5">
            <Version u={updates.data} />
            <About />
          </div>
        </>
      ) : (
        updates.isPending && (
          <Card>
            <Skeleton lines={4} />
          </Card>
        )
      )}
    </>
  );
}

/** What to do, if anything. */
function State({ u }: { u: Updates }) {
  const { t } = useI18n();
  const { can } = useRights();
  const installable = u.installable && can("admin");
  if (isUpdating(u)) return null; // every page says how it goes
  return (
    <>
      {u.error && (
        <Notice tone="warning" title={t.updates.offline}>
          <p className="m-0">{t.updates.offlineHint}</p>
          <p className="m-0 mt-1 break-words text-muted text-sm">{u.error}</p>
        </Notice>
      )}
      {u.available && u.latest ? (
        <Notice title={t.updates.available(u.latest)}>
          <div className="flex flex-col gap-2.5">
            <News version={u.latest} />
            <p className="m-0">{t.updates.during}</p>
            {installable && (
              <div>
                <InstallUpdate u={{ ...u, latest: u.latest }} />
              </div>
            )}
            <CodeBlock
              label={installable ? t.updates.orByHand : t.updates.howTo}
              code={u.repository ? update : install}
            />
          </div>
        </Notice>
      ) : !u.published ? (
        <Notice tone="warning" title={t.updates.manual}>
          <div className="flex flex-col gap-2.5">
            {/* The risk comes before the command, and its button to copy it. */}
            <p className="m-0 font-medium">{t.updates.manualRisk}</p>
            <p className="m-0">{t.updates.manualHint}</p>
            <CodeBlock label={t.updates.howTo} code={install} />
          </div>
        </Notice>
      ) : (
        u.latest && !u.error && <Notice title={t.updates.current} />
      )}
    </>
  );
}

function Version({ u }: { u: Updates }) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { can, denied } = useRights();
  const [checking, setChecking] = useState(false);
  const [saving, setSaving] = useState(false);

  const check = async () => {
    setChecking(true);
    try {
      client.setQueryData(updatesQuery.queryKey, await ask(api.POST("/updates/check")));
    } catch (error) {
      toast.failure(t.updates.checkFailed, errorText(error));
    } finally {
      setChecking(false);
    }
  };
  const choose = async (automatic: boolean) => {
    setSaving(true);
    try {
      const next = await ask(api.PATCH("/settings", { body: { check_updates: automatic } }));
      client.setQueryData(settingsQuery.queryKey, next);
      client.setQueryData(updatesQuery.queryKey, (now) => now && { ...now, automatic: next.check_updates });
      toast.success(t.updates.saved);
    } catch (error) {
      toast.failure(t.settings.failed, errorText(error));
    } finally {
      setSaving(false);
    }
  };
  return (
    <Card title={t.updates.title}>
      <div className="flex flex-col gap-3.5">
        <Facts
          wide
          items={[
            {
              label: t.updates.installed,
              value: u.published ? u.version.replace(/^v/, "") : t.updates.byHand(u.version),
            },
            { label: t.updates.latest, value: u.latest || t.updates.unknown },
            {
              label: t.updates.checked,
              value: u.checked_at ? formatAt(u.checked_at, locale) : t.updates.never,
            },
          ]}
        />
        <div>
          <Button busy={checking} denied={denied("operator")} onClick={check}>
            {t.updates.check}
          </Button>
        </div>
        <CheckboxField
          label={t.updates.automatic}
          hint={t.updates.automaticHint}
          checked={u.automatic}
          disabled={saving || !can("admin")}
          onCheckedChange={choose}
        />
      </div>
    </Card>
  );
}

function About() {
  const { t, locale } = useI18n();
  const english = locale === "en" ? "/en" : "";
  const links = [
    { label: t.updates.site, href: `https://virtualfleet.fr${english}` },
    { label: t.updates.docs, href: `https://doc.virtualfleet.fr${english}` },
    { label: t.updates.notes, href: `${repository}/releases` },
    { label: t.updates.source, href: repository },
  ];
  return (
    <Card title={t.updates.about}>
      <Facts
        wide
        items={[
          {
            label: t.updates.license,
            value: <External href={`${repository}/blob/main/LICENSE`}>{t.updates.licenseName}</External>,
          },
          {
            label: t.updates.links,
            value: (
              <ul className="m-0 flex list-none flex-col gap-1 p-0">
                {links.map((l) => (
                  <li key={l.href}>
                    <External href={l.href}>{l.label}</External>
                  </li>
                ))}
                <li>
                  <Link href="/report" className="text-accent underline-offset-3 hover:underline">
                    {t.report.title}
                  </Link>
                </li>
              </ul>
            ),
          },
        ]}
      />
    </Card>
  );
}
