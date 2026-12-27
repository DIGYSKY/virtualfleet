import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask, type Session } from "@/api/client";
import { sessionQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { checkNewPassword, focusFirstError, isRefusal } from "@/app/passwords";
import { actorName, useRights } from "@/app/rights";
import { TotpSetup } from "@/app/TotpSetup";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { PasswordField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";
import { PageHeader } from "./PageHeader";

/** What a person can change about their own account, whatever their role. */
export function AccountPage() {
  const { t, locale } = useI18n();
  const { session, role } = useRights();
  useTitle(t.account.title);
  if (!session) return null;
  return (
    <>
      <PageHeader title={t.account.title} />
      {session.actor.kind !== "account" && (
        <Notice
          title={t.account.noAccount}
          actions={
            <Link href="/settings/accounts" className={buttonClass()}>
              {t.account.toAccounts}
            </Link>
          }
        >
          {t.account.noAccountHint}
        </Notice>
      )}
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(24rem,100%),1fr))] items-start gap-5">
        <Card title={t.account.identity}>
          <Facts
            items={[
              { label: t.account.name, value: actorName(session.actor, t) },
              {
                label: t.roles.label,
                value: (
                  <>
                    {t.roles[role]}
                    <span className="block text-muted text-sm">{t.roles.help[role]}</span>
                  </>
                ),
              },
              ...(session.expires_at
                ? [{ label: t.account.until, value: formatMoment(session.expires_at, locale) }]
                : []),
            ]}
          />
        </Card>
        {session.actor.kind === "account" && (
          <>
            <Password name={session.actor.name ?? ""} />
            <Totp session={session} />
          </>
        )}
      </div>
    </>
  );
}

function Password({ name }: { name: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [errors, setErrors] = useState<{ current?: string; next?: string }>({});
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const wrong = (found: typeof errors) => {
    setErrors(found);
    focusFirstError(form.current);
  };

  const change = async (e: FormEvent) => {
    e.preventDefault();
    const found = {
      current: current ? undefined : t.login.emptyPassword,
      next: checkNewPassword(next, name, t),
    };
    if (found.current || found.next) return wrong(found);
    setBusy(true);
    setErrors({});
    try {
      await ask(api.PUT("/session/password", { body: { current, new: next } }));
      setCurrent("");
      setNext("");
      toast.success(`${t.account.changed}. ${t.account.changedHint}`);
    } catch (why) {
      if (isRefusal(why, "forbidden")) wrong({ current: t.account.wrong });
      else if (isRefusal(why, "weak_password")) wrong({ next: t.newPassword.weak });
      else toast.failure(t.account.failed, errorText(why));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t.account.changePassword}>
      <form ref={form} noValidate onSubmit={change} className="flex flex-col gap-4 pt-1.5">
        <input type="text" name="username" autoComplete="username" value={name} readOnly hidden />
        <PasswordField
          label={t.account.current}
          autoComplete="current-password"
          value={current}
          onValueChange={setCurrent}
          error={errors.current}
        />
        <PasswordField
          label={t.account.next}
          value={next}
          onValueChange={setNext}
          error={errors.next}
          hint={t.account.others}
        />
        <Button type="submit" className="self-start" busy={busy}>
          {t.account.change}
        </Button>
      </form>
    </Card>
  );
}

/** Turned on or off with the password: an unlocked screen is not enough. */
function Totp({ session }: { session: Session }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const on = !!session.totp;
  const [asking, setAsking] = useState(false);
  const [password, setPassword] = useState("");
  const [proved, setProved] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const refused = (text: string) => {
    setError(text);
    focusFirstError(form.current);
  };
  const close = () => {
    setAsking(false);
    setProved(false);
    setPassword("");
    setError("");
    box.current?.focus();
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!password) return refused(t.login.emptyPassword);
    setBusy(true);
    setError("");
    try {
      if (on) {
        await ask(api.POST("/session/totp/off", { body: { password } }));
        await client.invalidateQueries({ queryKey: sessionQuery.queryKey });
        toast.success(t.account.disabled);
        close();
      } else {
        // The key made here is replaced by the one of the next step.
        await ask(api.POST("/session/totp", { body: { password } }));
        setProved(true);
      }
    } catch (why) {
      if (isRefusal(why, "forbidden")) refused(t.account.wrong);
      else toast.failure(t.account.failed, errorText(why));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t.account.totp}>
      <div ref={box} tabIndex={-1} className="flex flex-col gap-4 pt-1.5 outline-none">
        {proved && (
          <TotpSetup
            password={password}
            laterLabel={t.cancel}
            onLater={close}
            onDone={() => {
              client.invalidateQueries({ queryKey: sessionQuery.queryKey });
              close();
            }}
          />
        )}
        {!proved && (
          <>
            <div>
              <strong className="font-semibold">{on ? t.account.on : t.account.off}</strong>
              <p className="m-0 mt-1 text-muted text-sm">
                {on ? `${t.account.left(session.recovery_codes ?? 0)}. ${t.account.renewHint}` : t.totp.why}
              </p>
            </div>
            {asking ? (
              <form ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
                <PasswordField
                  label={t.account.current}
                  autoComplete="current-password"
                  autoFocus
                  value={password}
                  onValueChange={setPassword}
                  error={error}
                />
                <div className="flex flex-wrap gap-2">
                  <Button type="submit" variant={on ? "danger" : "primary"} busy={busy}>
                    {on ? t.account.disable : t.account.prepare}
                  </Button>
                  <Button onClick={close}>{t.cancel}</Button>
                </div>
              </form>
            ) : (
              <Button
                className="self-start"
                variant={on ? "secondary" : "primary"}
                onClick={() => setAsking(true)}
              >
                {on ? t.account.disable : t.totp.enable}
              </Button>
            )}
          </>
        )}
      </div>
    </Card>
  );
}
