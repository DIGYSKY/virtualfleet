import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask, type Schemas } from "@/api/client";
import { accessQuery, sessionQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError, isRefusal } from "@/app/passwords";
import { oneTimeCode } from "@/app/TotpSetup";
import { Button } from "@/components/Button";
import { PasswordField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { AuthFrame } from "./AuthFrame";

type Step = "account" | "code" | "token";

const form = "flex flex-col gap-4.5";

/** With an account, and its code if the double authentication is on, or with the administration token. */
export function LoginPage({ first = "account", onBack }: { first?: Step; onBack?: () => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const { data: access } = useQuery(accessQuery);
  const [step, setStep] = useState<Step>(first);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [token, setToken] = useState("");
  const [errors, setErrors] = useState<{ name?: string; password?: string; code?: string; token?: string }>(
    {},
  );
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLFormElement>(null);

  const go = (next: Step) => {
    setErrors({});
    setFailure("");
    setCode("");
    setRecovery(false);
    setStep(next);
  };
  const wrong = (next: typeof errors) => {
    setErrors(next);
    focusFirstError(box.current);
  };
  const enter = async (body: Schemas["SessionOpen"], refused: () => void) => {
    setBusy(true);
    setErrors({});
    setFailure("");
    try {
      client.setQueryData(sessionQuery.queryKey, await ask(api.POST("/session", { body })));
    } catch (why) {
      setBusy(false);
      if (isRefusal(why, "code_required")) go("code");
      else if (isRefusal(why, "unauthorized")) refused();
      else setFailure(errorText(why));
    }
  };

  const withPassword = (e: FormEvent) => {
    e.preventDefault();
    const missing = {
      ...(!name.trim() && { name: t.login.emptyName }),
      ...(!password && { password: t.login.emptyPassword }),
    };
    if (Object.keys(missing).length) return wrong(missing);
    enter({ account: name.trim(), password }, () => wrong({ password: t.login.refused }));
  };
  const withCode = (e: FormEvent) => {
    e.preventDefault();
    if (!code.trim()) return wrong({ code: t.login.emptyCode });
    enter({ account: name.trim(), password, code: code.trim() }, () => wrong({ code: t.login.codeRefused }));
  };
  const withToken = (e: FormEvent) => {
    e.preventDefault();
    if (!token.trim()) return wrong({ token: t.login.empty });
    enter({ token: token.trim() }, () => wrong({ token: t.login.wrong }));
  };

  const problem = failure && <Notice tone="danger" announce title={failure} />;
  if (step === "code") {
    return (
      <AuthFrame title={t.login.codeTitle} hint={recovery ? t.login.recoveryHint : t.login.codeHint}>
        <form key={String(recovery)} ref={box} noValidate onSubmit={withCode} className={form}>
          {problem}
          <TextField
            {...oneTimeCode}
            {...(recovery && { inputMode: "text", autoComplete: "off", autoCapitalize: "off" })}
            label={recovery ? t.login.recovery : t.login.code}
            autoFocus
            value={code}
            onValueChange={setCode}
            error={errors.code}
          />
          <Button type="submit" variant="primary" busy={busy}>
            {t.login.submit}
          </Button>
          <div className="flex flex-wrap justify-between gap-2">
            <Button
              variant="quiet"
              onClick={() => {
                setCode("");
                setErrors({});
                setRecovery(!recovery);
              }}
            >
              {recovery ? t.login.useApp : t.login.useRecovery}
            </Button>
            <Button variant="quiet" onClick={() => go("account")}>
              {t.login.back}
            </Button>
          </div>
        </form>
      </AuthFrame>
    );
  }
  const title = access?.node ? t.login.titleOf(access.node) : t.login.title;
  if (step === "token") {
    return (
      <AuthFrame title={title}>
        <form key="token" ref={box} noValidate onSubmit={withToken} className={form}>
          {problem}
          <TextField
            label={t.login.token}
            hint={t.login.hint}
            error={errors.token}
            type="password"
            name="token"
            autoComplete="off"
            autoFocus
            mono
            value={token}
            onValueChange={setToken}
          />
          <Button type="submit" variant="primary" busy={busy}>
            {t.login.submit}
          </Button>
          <Button variant="quiet" onClick={onBack ?? (() => go("account"))}>
            {onBack ? t.login.back : t.login.withAccount}
          </Button>
        </form>
      </AuthFrame>
    );
  }
  return (
    <AuthFrame title={title}>
      <form key="account" ref={box} noValidate onSubmit={withPassword} className={form}>
        {problem}
        <TextField
          label={t.login.name}
          name="username"
          autoComplete="username"
          autoCapitalize="off"
          spellCheck={false}
          autoFocus
          value={name}
          onValueChange={setName}
          error={errors.name}
        />
        <PasswordField
          label={t.login.password}
          autoComplete="current-password"
          value={password}
          onValueChange={setPassword}
          error={errors.password}
          hint={t.login.forgotten}
        />
        <Button type="submit" variant="primary" busy={busy}>
          {t.login.next}
        </Button>
        {access?.outside ? (
          <p className="m-0 text-muted text-sm">{t.login.outside}</p>
        ) : (
          <Button variant="quiet" onClick={() => go("token")}>
            {t.login.withToken}
          </Button>
        )}
      </form>
    </AuthFrame>
  );
}
