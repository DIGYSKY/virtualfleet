import { useQuery } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask, type Schemas } from "@/api/client";
import { reportQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { lastCrash } from "@/app/sharing";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { TextAreaField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

const flaw = "https://github.com/DIGYSKY/virtualfleet/security/advisories/new";

export function ReportPage() {
  const { t } = useI18n();
  useTitle(t.report.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.report.title} />
      <Allowed need="admin" title={t.report.title}>
        <Report />
      </Allowed>
    </>
  );
}

function Report() {
  const draft = useQuery(reportQuery);
  const [sent, setSent] = useState(false);
  const { t } = useI18n();
  if (sent) {
    return (
      <Notice
        announce
        title={t.report.sent}
        actions={
          <Button
            onClick={() => {
              setSent(false);
              draft.refetch();
            }}
          >
            {t.report.another}
          </Button>
        }
      >
        {t.report.sentHint}
      </Notice>
    );
  }
  if (draft.isError) return <LoadFailure error={draft.error} retry={draft.refetch} />;
  return (
    <Card>
      {draft.data && !draft.isFetching ? (
        <ReportForm draft={draft.data} onSent={() => setSent(true)} />
      ) : (
        <Skeleton lines={6} />
      )}
    </Card>
  );
}

/** The person reads and changes everything: what they see is what leaves. */
function ReportForm({ draft, onSent }: { draft: Schemas["ReportDraft"]; onSent: () => void }) {
  const { t, locale } = useI18n();
  const errorText = useErrorText();
  const form = useRef<HTMLFormElement>(null);
  const [message, setMessage] = useState("");
  const [details, setDetails] = useState(() => {
    const crash = lastCrash();
    return (crash ? `${t.report.interface}\n${crash}\n\n` : "") + draft.details;
  });
  const [email, setEmail] = useState("");
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");

  // The server counts characters, not the units of JavaScript.
  const length = (text: string) => [...text].length;
  const errors = {
    message:
      length(message.trim()) < 10
        ? t.report.messageShort
        : length(message) > 5000
          ? t.report.messageLong
          : undefined,
    details: length(details) > 20_000 ? t.report.detailsLong : undefined,
    email: email.trim() && !/^[^\s@]+@[^\s@]+$/.test(email.trim()) ? t.report.emailWrong : undefined,
  };
  const wrong = errors.message || errors.details || errors.email;
  const shown = checked ? errors : { message: undefined, details: undefined, email: undefined };

  const send = async (event: FormEvent) => {
    event.preventDefault();
    setChecked(true);
    if (wrong) return focusFirstError(form.current);
    setBusy(true);
    setFailure("");
    try {
      await ask(
        api.POST("/report", {
          body: {
            message: message.trim(),
            details,
            language: locale,
            ...(email.trim() && { email: email.trim() }),
          },
        }),
      );
      onSent();
    } catch (error) {
      setFailure(errorText(error));
    } finally {
      setBusy(false);
    }
  };
  const save = () => {
    const origin = `VirtualFleet ${draft.version}, ${draft.system}, ${draft.architecture}`;
    const file = new Blob([`${message.trim()}\n\n${origin}\n\n${details}\n`], { type: "text/plain" });
    const address = URL.createObjectURL(file);
    const link = document.createElement("a");
    link.href = address;
    link.download = "virtualfleet-report.txt";
    link.click();
    setTimeout(() => URL.revokeObjectURL(address), 60_000);
  };
  return (
    <form ref={form} noValidate onSubmit={send} className="flex max-w-[60rem] flex-col gap-4.5">
      <p className="m-0 max-w-[75ch]">{t.report.intro}</p>
      <p className="m-0">
        <strong className="font-semibold">{t.report.security}</strong> {t.report.securityText}{" "}
        <a href={flaw} target="_blank" rel="noreferrer" className="text-accent underline underline-offset-3">
          {t.report.securityLink}
        </a>
        .
      </p>
      <TextAreaField
        label={t.report.message}
        hint={t.report.messageHint}
        error={shown.message}
        value={message}
        onValueChange={setMessage}
      />
      <TextAreaField
        label={t.report.details}
        hint={t.report.detailsHint}
        error={shown.details}
        optional
        mono
        rows={14}
        value={details}
        onValueChange={setDetails}
      />
      <Facts
        wide
        items={[
          {
            label: t.report.origin,
            value: `VirtualFleet ${draft.version}, ${draft.system}, ${draft.architecture}`,
          },
        ]}
      />
      <TextField
        label={t.report.email}
        hint={t.report.emailHint}
        error={shown.email}
        optional
        type="email"
        autoComplete="email"
        className="max-w-[26rem]"
        value={email}
        onValueChange={setEmail}
      />
      {failure && (
        <Notice tone="danger" announce title={t.report.failed}>
          <p className="m-0">{t.report.failedHint}</p>
          <p className="m-0 mt-1 break-words text-sm">{failure}</p>
        </Notice>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" variant="primary" busy={busy}>
          {t.report.send}
        </Button>
        <Button onClick={save}>{t.report.save}</Button>
      </div>
    </form>
  );
}
