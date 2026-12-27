import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask } from "@/api/client";
import { accessQuery, instancesQuery, sessionQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { checkName, checkNewPassword, focusFirstError, isRefusal } from "@/app/passwords";
import { TotpSetup } from "@/app/TotpSetup";
import { Button } from "@/components/Button";
import { PasswordField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { AuthFrame } from "./AuthFrame";

/** The first visit: the first account, its double authentication, then what the node already runs. */
export function SetupPage({
  onCreated,
  onToken,
  onDone,
}: {
  /** From here on there is a session, and this page must stay. */
  onCreated: () => void;
  onToken: () => void;
  onDone: () => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const [step, setStep] = useState<"account" | "totp" | "found">("account");
  const [secured, setSecured] = useState(false);
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<{ code?: string; name?: string; password?: string }>({});
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);

  const wrong = (next: typeof errors) => {
    setErrors(next);
    focusFirstError(form.current);
  };
  const create = async (e: FormEvent) => {
    e.preventDefault();
    const found = {
      code: code.trim() ? undefined : t.setup.emptyCode,
      name: checkName(name.trim(), t),
      password: checkNewPassword(password, name.trim(), t),
    };
    if (Object.values(found).some(Boolean)) return wrong(found);
    setBusy(true);
    setErrors({});
    setFailure("");
    try {
      const session = await ask(
        api.POST("/setup", { body: { code: code.trim(), name: name.trim(), password } }),
      );
      onCreated();
      client.setQueryData(sessionQuery.queryKey, session);
      setStep("totp");
    } catch (why) {
      if (isRefusal(why, "unauthorized")) wrong({ code: t.setup.wrongCode });
      else if (isRefusal(why, "weak_password")) wrong({ password: t.newPassword.weak });
      else {
        // Someone else was faster: the login takes over.
        if (isRefusal(why, "forbidden")) client.invalidateQueries({ queryKey: accessQuery.queryKey });
        setFailure(errorText(why));
      }
    } finally {
      setBusy(false);
    }
  };

  if (step === "totp") {
    return (
      <AuthFrame step={t.setup.step(2)} title={t.setup.totp}>
        <TotpSetup
          password={password}
          onLater={() => setStep("found")}
          onDone={() => {
            setSecured(true);
            client.invalidateQueries({ queryKey: sessionQuery.queryKey });
            setStep("found");
          }}
        />
      </AuthFrame>
    );
  }
  if (step === "found") return <Found secured={secured} onDone={onDone} />;
  return (
    <AuthFrame step={t.setup.step(1)} title={t.setup.account} hint={t.setup.accountHint}>
      <form ref={form} noValidate onSubmit={create} className="flex flex-col gap-4.5">
        {failure && <Notice tone="danger" announce title={failure} />}
        <TextField
          label={t.setup.code}
          hint={t.setup.codeHint}
          mono
          autoFocus
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          placeholder="XXXX-XXXX-XXXX"
          value={code}
          onValueChange={setCode}
          error={errors.code}
        />
        <TextField
          label={t.login.name}
          name="username"
          autoComplete="username"
          autoCapitalize="off"
          spellCheck={false}
          value={name}
          onValueChange={setName}
          error={errors.name}
        />
        <PasswordField
          label={t.newPassword.label}
          value={password}
          onValueChange={setPassword}
          error={errors.password}
        />
        <Button type="submit" variant="primary" busy={busy}>
          {t.setup.create}
        </Button>
        <Button variant="quiet" onClick={onToken}>
          {t.login.withToken}
        </Button>
      </form>
    </AuthFrame>
  );
}

function Found({ secured, onDone }: { secured: boolean; onDone: () => void }) {
  const { t } = useI18n();
  const { data, isPending } = useQuery(instancesQuery);
  const count = (type: "ctr" | "vm") =>
    data?.items.filter((i) => i.type === type && i.ownership === "external" && !i.parent).length ?? 0;
  const [containers, machines] = [count("ctr"), count("vm")];
  return (
    <AuthFrame
      step={t.setup.step(3)}
      title={t.setup.found(containers, machines)}
      hint={isPending ? undefined : containers + machines ? t.setup.foundHint : t.setup.emptyHint}
    >
      <div className="flex flex-col gap-4.5">
        {isPending && <Skeleton lines={2} />}
        {!secured && (
          <Notice tone="warning" title={t.setup.reminder}>
            {t.setup.reminderHint}
          </Notice>
        )}
        <Button variant="primary" autoFocus onClick={onDone}>
          {t.setup.explore}
        </Button>
      </div>
    </AuthFrame>
  );
}
