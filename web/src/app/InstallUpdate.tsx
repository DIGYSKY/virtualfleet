import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useLocation } from "@tanstack/react-router";
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { ApiError, api, ask, type UpdateAttempt, type Updates } from "@/api/client";
import { isUpdating, sessionQuery, updatePlanQuery, updatesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { PasswordField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { page } from "@/lib/page";
import { useErrorText } from "./actions";
import { News } from "./News";
import { focusFirstError, isRefusal } from "./passwords";
import { useRights, useUpdates } from "./rights";
import { oneTimeCode } from "./TotpSetup";

const journal = "journalctl -u virtualfleet-update -u virtualfleet-update-recover -u virtualfleet -n 100";
const tooLong = 15 * 60_000;

const plain = (version: string) => version.replace(/^v/, "");

/** The button that installs the last version, and its window: for the administrators. */
export function InstallUpdate({ u }: { u: Updates & { latest: string } }) {
  const { t } = useI18n();
  const { session } = useRights();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        variant="primary"
        denied={session?.actor.kind === "account" ? undefined : t.updates.needsAccount}
        onClick={() => setOpen(true)}
      >
        {t.updates.install}
      </Button>
      {open && <InstallDialog u={u} onClose={() => setOpen(false)} />}
    </>
  );
}

function InstallDialog({ u, onClose }: { u: Updates & { latest: string }; onClose: () => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const { data: session } = useQuery(sessionQuery);
  const plan = useQuery(updatePlanQuery(u.latest));
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [errors, setErrors] = useState<{ password?: string; code?: string }>({});
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  // The account may have changed in another window.
  const [withCode, setWithCode] = useState(!!session?.totp);
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const id = useId();
  const wrong = (found: typeof errors) => {
    setErrors(found);
    focusFirstError(form.current);
  };

  const install = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const missing = {
      ...(!password && { password: t.login.emptyPassword }),
      ...(withCode && !code.trim() && { code: t.login.emptyCode }),
    };
    if (Object.keys(missing).length) return wrong(missing);
    setBusy(true);
    setErrors({});
    setFailure("");
    try {
      const body = { version: u.latest, password, ...(withCode && { code: code.trim() }) };
      // Without a dry run, the answer is the state of the updates.
      client.setQueryData(
        updatesQuery.queryKey,
        (await ask(api.POST("/updates/install", { body }))) as Updates,
      );
      onClose();
    } catch (why) {
      setBusy(false);
      if (isRefusal(why, "code_required")) {
        setWithCode(true);
        wrong({ code: t.login.emptyCode });
      } else if (isRefusal(why, "forbidden")) {
        const what = why instanceof ApiError && why.details.wrong === "code" ? "code" : "password";
        wrong(what === "code" ? { code: t.updates.codeRefused } : { password: t.account.wrong });
      } else {
        setFailure(errorText(why));
        client.invalidateQueries({ queryKey: updatesQuery.queryKey }); // it may have begun
      }
    }
  };
  return (
    <Dialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={t.updates.dialog(u.latest)}
      busy={busy}
      initialFocus={first}
      footer={
        <>
          <Button disabled={busy} onClick={onClose}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={plan.isError}>
            {t.updates.submit(u.latest)}
          </Button>
        </>
      }
    >
      <form ref={form} id={id} noValidate onSubmit={install} className="flex flex-col gap-4">
        {failure ? (
          <Notice tone="danger" announce title={t.updates.failedToStart}>
            <span className="break-words">{failure}</span>
          </Notice>
        ) : (
          plan.isError && (
            <Notice tone="warning" announce title={t.updates.notNow}>
              <span className="break-words">{errorText(plan.error)}</span>
            </Notice>
          )
        )}
        <div>
          <p className="m-0">{t.updates.fromTo(plain(u.version), u.latest)}</p>
          <News version={u.latest} />
        </div>
        <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
          {t.updates.steps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ul>
        <input
          type="text"
          name="username"
          autoComplete="username"
          value={session?.actor.name ?? ""}
          readOnly
          hidden
        />
        <PasswordField
          label={t.login.password}
          hint={t.updates.identity}
          autoComplete="current-password"
          input={first}
          value={password}
          onValueChange={setPassword}
          error={errors.password}
        />
        {withCode && (
          <TextField
            {...oneTimeCode}
            inputMode="text"
            autoCapitalize="off"
            label={t.updates.code}
            value={code}
            onValueChange={setCode}
            error={errors.code}
          />
        )}
      </form>
    </Dialog>
  );
}

const Journal = () => <CodeBlock label={useI18n().t.updates.journal} code={journal} />;

/** On every page: the update that goes on, and then the new interface. The page of the
 *  updates reads it by itself: nobody was writing there. */
export function UpdateProgress({ children }: { children?: ReactNode }) {
  const { t } = useI18n();
  const updates = useUpdates();
  const u = updates?.data;
  const [loaded, setLoaded] = useState("");
  const here = useLocation({ select: (l) => l.pathname === "/settings/updates" });
  const renewed = !!u && !isUpdating(u) && !!loaded && u.version !== loaded;
  useEffect(() => {
    if (u && !loaded) setLoaded(u.version);
  }, [u, loaded]);
  useEffect(() => {
    if (renewed && here) page.reload();
  }, [renewed, here]);

  if (!updates || !u) return children;
  const { attempt } = u;
  if (attempt && isUpdating(u)) {
    const phase = attempt.phase as "downloading" | "installing" | "returning";
    const away = updates.isError || updates.failureCount > 0;
    // Another way to tell: the server has not said anything for as long.
    const late = away && Date.now() - updates.dataUpdatedAt > tooLong;
    return (
      <Notice announce title={t.updates.going[phase](attempt.to, attempt.from)}>
        <div className="flex flex-col gap-2">
          <p className="m-0">{t.updates.goingHint[phase]}</p>
          {late ? (
            <>
              <p className="m-0">{t.updates.tooLong}</p>
              <Journal />
            </>
          ) : (
            away && <p className="m-0 text-muted text-sm">{t.updates.away}</p>
          )}
        </div>
      </Notice>
    );
  }
  if (renewed && !here) {
    return (
      <Notice
        announce
        title={t.updates.newPage(plain(u.version))}
        actions={<Button onClick={page.reload}>{t.updates.reload}</Button>}
      >
        {t.updates.newPageHint}
      </Notice>
    );
  }
  return children;
}

const tones = { done: "info", failed: "danger", returned: "warning", broken: "danger" } as const;

/** How the last update ended. */
export function UpdateResult({ attempt }: { attempt: UpdateAttempt }) {
  const { t } = useI18n();
  const { phase, from, to, cause, message } = attempt;
  if (phase === "downloading" || phase === "installing" || phase === "returning") return null;
  return (
    <Notice tone={tones[phase]} title={t.updates.ended[phase](to, from)}>
      <div className="flex flex-col gap-2">
        {cause && <p className="m-0">{t.updates.causes[cause]}</p>}
        <p className="m-0">{t.updates.endedHint[phase](from)}</p>
        {phase === "broken" && <Journal />}
        {message && (
          <p className="m-0 break-words text-muted text-sm">
            {t.updates.detail} {message}
          </p>
        )}
      </div>
    </Notice>
  );
}
