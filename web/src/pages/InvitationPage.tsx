import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useLocation, useRouter } from "@tanstack/react-router";
import { type FormEvent, useRef, useState } from "react";
import { api, ask } from "@/api/client";
import { sessionQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { checkNewPassword, focusFirstError, isRefusal } from "@/app/passwords";
import { TotpSetup } from "@/app/TotpSetup";
import { Button } from "@/components/Button";
import { PasswordField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { AuthFrame } from "./AuthFrame";
import { LoadFailure } from "./LoadFailure";

/** Where the link of an invitation leads. Its secret follows the #: no server log ever has it. */
export function InvitationPage() {
  const { t, locale } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const errorText = useErrorText();
  const hash = useLocation({ select: (l) => l.hash });
  // Kept while the address loses it.
  const [token] = useState(hash);
  const invited = useQuery({
    queryKey: ["invitation"],
    queryFn: () => ask(api.POST("/invitation", { body: { token } })),
    gcTime: 0,
    refetchOnMount: false,
  });
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const leave = () => router.history.replace("/");

  if (open) {
    return (
      <AuthFrame title={t.setup.totp}>
        <TotpSetup
          password={password}
          onLater={leave}
          onDone={() => {
            client.invalidateQueries({ queryKey: sessionQuery.queryKey });
            leave();
          }}
        />
      </AuthFrame>
    );
  }
  if (isRefusal(invited.error, "unauthorized", "invalid_request")) {
    return (
      <AuthFrame title={t.invitation.bad} hint={t.invitation.badHint}>
        <Button variant="primary" onClick={leave}>
          {t.invitation.login}
        </Button>
      </AuthFrame>
    );
  }
  if (!invited.data) {
    return (
      <AuthFrame title={t.login.title}>
        {invited.isError ? <LoadFailure error={invited.error} retry={invited.refetch} /> : <Skeleton />}
      </AuthFrame>
    );
  }

  const { name, role, expires_at } = invited.data;
  const accept = async (e: FormEvent) => {
    e.preventDefault();
    const wrong = checkNewPassword(password, name, t);
    if (wrong) {
      setError(wrong);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setError("");
    setFailure("");
    try {
      const session = await ask(api.PUT("/invitation", { body: { token, password } }));
      // What another account saw in this browser is not for this one.
      client.removeQueries({ predicate: (q) => !["session", "invitation"].includes(String(q.queryKey[0])) });
      client.setQueryData(sessionQuery.queryKey, session);
      setOpen(true);
      router.history.replace("/invitation");
    } catch (why) {
      if (isRefusal(why, "weak_password")) {
        setError(t.newPassword.weak);
        focusFirstError(form.current);
      } else setFailure(isRefusal(why, "unauthorized") ? t.invitation.bad : errorText(why));
    } finally {
      setBusy(false);
    }
  };
  return (
    <AuthFrame
      title={t.invitation.title(name)}
      hint={t.invitation.hint(t.roles[role], formatAt(expires_at, locale))}
    >
      <form ref={form} noValidate onSubmit={accept} className="flex flex-col gap-4.5">
        {failure && <Notice tone="danger" announce title={failure} />}
        {/* Password managers save the name along with the password. */}
        <input type="text" name="username" autoComplete="username" value={name} readOnly hidden />
        <PasswordField
          label={t.newPassword.label}
          autoFocus
          value={password}
          onValueChange={setPassword}
          error={error}
        />
        <Button type="submit" variant="primary" busy={busy}>
          {t.invitation.submit}
        </Button>
      </form>
    </AuthFrame>
  );
}
