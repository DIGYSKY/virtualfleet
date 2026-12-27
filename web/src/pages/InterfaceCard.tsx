import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { api, ask, type Settings } from "@/api/client";
import { settingsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { CertificateFiles } from "@/app/EntrypointFields";
import { checkFiles, isDomain, type Wrong } from "@/app/entrypoints";
import { HostField, useManaged } from "@/app/HostField";
import { isRefusal } from "@/app/passwords";
import { ReachNotice } from "@/app/Reach";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { type Locale, type Messages, useI18n } from "@/i18n/i18n";
import { formatAt, formatDay } from "@/lib/format";

type Access = Settings["interface"];
type Draft = { host: string; source: Access["source"]; chain: string; key: string; open: boolean };

/** What the interface shows on its domain, and what is wrong with it. */
function stateOf(access: Access, t: Messages, locale: Locale) {
  const c = access.certificate;
  const day = c?.expires_at ? formatDay(c.expires_at, locale) : "";
  if (access.problem) return { problem: t.access.closed, why: access.problem };
  if (!c) return { text: t.access.virtualfleet };
  if (c.state === "pending") return { text: t.access.pending };
  if (c.state === "valid") return { text: c.auto ? t.access.autoUntil(day) : t.traffic.ownState(day) };
  return {
    problem: c.state === "expired" ? t.traffic.expired : day ? t.traffic.notRenewed : t.traffic.noCertificate,
    why: c.auto ? t.traffic.reasons[c.reason ?? "other"] : t.traffic.replaceIt,
    next: c.next_try && t.traffic.nextTry(formatAt(c.next_try, locale)),
    detail: c.failure,
    retry: c.auto,
  };
}

export function InterfaceCard({ access }: { access: Access }) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const state = stateOf(access, t, locale);

  const retry = async () => {
    setBusy(true);
    try {
      const next = await ask(
        api.PATCH("/settings", { body: { interface: { certificate: { auto: true } } } }),
      );
      client.setQueryData(settingsQuery.queryKey, next);
      toast.success(t.traffic.renewed(access.host));
    } catch (error) {
      toast.failure(t.traffic.renewFailed(access.host), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t.access.title}>
      <div className="flex flex-col gap-3.5 pt-1.5">
        {state.problem && (
          <Notice
            tone="warning"
            title={state.problem}
            actions={
              state.retry && (
                <Button busy={busy} denied={denied("admin")} onClick={retry}>
                  {t.traffic.renew}
                </Button>
              )
            }
          >
            <p className="m-0 break-words">
              {state.why} {state.next}
            </p>
            {state.detail && <p className="m-0 mt-1 break-words text-muted text-sm">{state.detail}</p>}
          </Notice>
        )}
        {access.open && !access.problem && <ReachNotice e={access} />}
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <span className="min-w-0 flex-1 basis-52">
            {access.host ? (
              <a className="break-all font-semibold" href={`https://${access.host}`}>
                {access.host}
              </a>
            ) : (
              <strong className="font-semibold">{t.access.none}</strong>
            )}
            {(state.text || !access.host) && (
              <span className="block text-muted text-sm">{access.host ? state.text : t.access.noneHint}</span>
            )}
            {access.host && (
              <span className="block text-muted text-sm">
                {access.open ? t.access.isOpen : t.access.isLocal}
              </span>
            )}
          </span>
          <Button denied={denied("admin")} onClick={() => setOpen(true)}>
            {access.host ? t.traffic.change : t.access.choose}
          </Button>
        </div>
      </div>
      <AccessDialog access={access} open={open} onOpenChange={setOpen} />
    </Card>
  );
}

function check(d: Draft, own: boolean, t: Messages): Wrong {
  if (!d.host) return {}; // to have none
  return {
    ...(!isDomain(d.host, d.source === "auto") && { host: t.traffic.badHost }),
    ...(d.source === "own" && !(own && !d.chain && !d.key) && checkFiles(d, t)),
  };
}

function AccessDialog({
  access,
  open,
  onOpenChange,
}: {
  access: Access;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<Draft>();
  const [tried, setTried] = useState(0);
  const [refusal, setRefusal] = useState<unknown>();
  const [busy, setBusy] = useState(false);

  const saved: Draft = {
    host: access.host,
    source: access.host ? access.source : "auto",
    chain: "",
    key: "",
    open: access.open,
  };
  const asked = draft ?? saved;
  const opens = asked.open && !!asked.host && asked.source !== "virtualfleet";
  const own = !!access.host && access.source === "own";
  const all = check(asked, own, t);
  const wrong = tried ? all : {};
  const same =
    asked.host === saved.host &&
    asked.source === saved.source &&
    opens === saved.open &&
    !asked.chain &&
    !asked.key;
  const edit = (next: Partial<Draft>) => {
    setRefusal(undefined);
    setDraft({ ...asked, ...next });
  };
  const close = (next: boolean) => {
    setDraft(undefined);
    setTried(0);
    setRefusal(undefined);
    onOpenChange(next);
  };
  useEffect(() => {
    if (tried) form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [tried]);

  const managed = useManaged(asked.host);
  const keeps = asked.source === saved.source && !asked.chain && !!access.host;
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (Object.keys(all).length) {
      setTried((n) => n + 1);
      return;
    }
    if (same) return;
    setBusy(true);
    try {
      const certificate = {
        auto: { auto: true },
        own: { chain: asked.chain, key: asked.key },
        virtualfleet: {},
      }[asked.source];
      const next = await ask(
        api.PATCH("/settings", {
          body: {
            interface: {
              host: asked.host,
              ...(asked.host && !keeps && { certificate }),
              ...(asked.host && opens !== saved.open && { open: opens }),
            },
          },
        }),
      );
      client.setQueryData(settingsQuery.queryKey, next);
      close(false);
      toast.success(asked.host ? t.access.saved(asked.host) : t.access.removed);
    } catch (error) {
      setRefusal(error);
    } finally {
      setBusy(false);
    }
  };
  const words = [
    `domain=${asked.host}`,
    ...(!asked.host || keeps
      ? []
      : asked.source === "own"
        ? ["cert=CERT.pem key=KEY.pem"]
        : [`tls=${asked.source}`]),
    ...(asked.host && opens !== saved.open ? [`internet=${opens ? "on" : "off"}`] : []),
  ];
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={t.access.title}
      initialFocus={first}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            busy={busy}
            disabled={same}
            focusableWhenDisabled
          >
            {t.traffic.apply}
          </Button>
        </>
      }
    >
      <form id={formId} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.settings.failed}>
            {isRefusal(refusal, "totp_required") ? t.access.needsTotp : errorText(refusal)}
          </Notice>
        )}
        <HostField
          ref={first}
          label={t.traffic.host}
          hint={t.access.hostHint}
          error={wrong.host}
          value={asked.host}
          onValueChange={(host) => edit({ host })}
        />
        {asked.host && (
          <>
            <SegmentedControl
              look="separate"
              label={t.traffic.source}
              value={asked.source}
              onValueChange={(source) => edit({ source })}
              segments={[
                { value: "auto", label: t.traffic.sourceAuto },
                { value: "own", label: t.traffic.sourceOwn },
                { value: "virtualfleet", label: t.access.sourceVirtualFleet },
              ]}
            />
            {asked.source === "own" ? (
              <CertificateFiles edit={edit} wrong={wrong} own={own} />
            ) : (
              <p className="m-0 text-muted text-sm">
                {asked.source === "auto"
                  ? managed
                    ? t.subdomains.certificate(access.authority || "Let's Encrypt")
                    : t.traffic.autoHint(access.authority || "Let's Encrypt")
                  : t.access.virtualFleetHint}
              </p>
            )}
            <CheckboxField
              label={t.access.open}
              hint={asked.source === "virtualfleet" ? t.access.openNeedsCertificate : t.access.openHint}
              disabled={asked.source === "virtualfleet"}
              checked={opens}
              onCheckedChange={(open) => edit({ open })}
            />
            {opens && (
              <Notice tone="warning" title={t.access.exposed}>
                {t.access.exposedWhy}
              </Notice>
            )}
          </>
        )}
        {managed && (
          <p className="m-0 text-muted text-sm">
            {t.subdomains.createdFor} {!opens && t.access.leadsLocal}
          </p>
        )}
        <p className="m-0 text-muted text-sm">{t.access.always}</p>
        <CodeBlock label={t.create.command} code={`vfctl settings ${words.join(" ")}`} />
      </form>
    </Dialog>
  );
}
