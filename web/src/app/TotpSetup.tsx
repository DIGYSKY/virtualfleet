import { type FormEvent, useEffect, useRef, useState } from "react";
import { api, ask, type Schemas } from "@/api/client";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { QrCode } from "@/components/QrCode";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { focusFirstError, isRefusal } from "./passwords";

export const oneTimeCode = {
  autoComplete: "one-time-code",
  inputMode: "numeric",
  spellCheck: false,
  mono: true,
} as const;

/** The key, the first code of the app, then the recovery codes, which show only once. */
export function TotpSetup({
  password,
  onDone,
  onLater,
  laterLabel,
}: {
  password: string;
  onDone: () => void;
  onLater: () => void;
  laterLabel?: string;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const [key, setKey] = useState<Schemas["TotpKey"]>();
  const [failure, setFailure] = useState<unknown>();
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [codes, setCodes] = useState<string[]>();
  const [attempt, setAttempt] = useState(0);
  const form = useRef<HTMLFormElement>(null);
  const saved = useRef<HTMLButtonElement>(null);

  // biome-ignore lint/correctness/useExhaustiveDependencies: an attempt asks for a key again
  useEffect(() => {
    let gone = false;
    setFailure(undefined);
    ask(api.POST("/session/totp", { body: { password } })).then(
      (next) => !gone && setKey(next),
      (why) => !gone && setFailure(why),
    );
    return () => {
      gone = true;
    };
  }, [password, attempt]);
  useEffect(() => {
    if (codes) saved.current?.focus();
  }, [codes]);

  const enable = async (e: FormEvent) => {
    e.preventDefault();
    const typed = code.replace(/\s/g, "");
    if (!typed) {
      setError(t.totp.empty);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setError("");
    try {
      const made = await ask(api.PUT("/session/totp", { body: { code: typed } }));
      setCodes(made.codes);
    } catch (why) {
      setError(isRefusal(why, "invalid_request", "unauthorized") ? t.totp.wrong : errorText(why));
      focusFirstError(form.current);
    } finally {
      setBusy(false);
    }
  };

  if (codes) {
    return (
      <div className="flex flex-col gap-4">
        <Notice announce title={t.account.enabled} />
        <CodeBlock label={t.totp.codes} code={codes.join("\n")} />
        <p className="m-0 text-muted text-sm">{t.totp.codesHint}</p>
        <Button ref={saved} variant="primary" onClick={onDone}>
          {t.totp.saved}
        </Button>
      </div>
    );
  }
  if (failure !== undefined) {
    return (
      <Notice
        tone="danger"
        announce
        title={t.totp.failed}
        actions={
          <>
            <Button onClick={() => setAttempt((n) => n + 1)}>{t.retry}</Button>
            <Button onClick={onLater}>{laterLabel ?? t.totp.later}</Button>
          </>
        }
      >
        {errorText(failure)}
      </Notice>
    );
  }
  if (!key) return <Skeleton lines={5} />;
  return (
    <form ref={form} noValidate onSubmit={enable} className="flex flex-col gap-4">
      <p className="m-0">
        {t.totp.scan} {t.totp.why}
      </p>
      <div className="self-center">
        <QrCode value={key.uri} label={t.totp.qr} />
      </div>
      <CodeBlock label={t.totp.key} code={key.key.replace(/(.{4})(?=.)/g, "$1 ")} />
      <TextField
        {...oneTimeCode}
        label={t.totp.code}
        maxLength={9}
        value={code}
        onValueChange={setCode}
        error={error}
      />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" variant="primary" busy={busy}>
          {t.totp.enable}
        </Button>
        <Button onClick={onLater}>{laterLabel ?? t.totp.later}</Button>
      </div>
    </form>
  );
}
