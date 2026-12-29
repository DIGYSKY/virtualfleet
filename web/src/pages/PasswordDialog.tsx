import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { ApiError, api, ask, type InstanceDetail } from "@/api/client";
import { instancesQuery } from "@/api/queries";
import { useAct, useErrorText, useFollow } from "@/app/actions";
import { badPassword } from "@/app/draft";
import { Button } from "@/components/Button";
import { Dialog } from "@/components/Dialog";
import { PasswordField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

type Props = { i: InstanceDetail; onClose: () => void };

/** Gives a password to the account of a VM that runs, so that its console lets people in. */
export function PasswordDialog({ i, onClose }: Props) {
  const { t } = useI18n();
  const client = useQueryClient();
  const follow = useFollow();
  const errorText = useErrorText();
  const act = useAct();
  const [password, setPassword] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const formId = useId();
  const ready = i.guest_agent === "ready";
  const wrong = !password || badPassword(password);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (wrong) return form.current?.querySelector("input")?.focus();
    setBusy(true);
    setRefusal(undefined);
    try {
      const operation = await ask(
        api.PATCH("/instances/{name}", { params: { path: { name: i.name } }, body: { password } }),
      );
      if (!("id" in operation)) throw new ApiError("internal");
      onClose();
      await follow(operation);
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open
      onOpenChange={(open) => !open && onClose()}
      busy={busy}
      title={t.console.passwordOf(i.name)}
      footer={
        <>
          <Button disabled={busy} onClick={onClose}>
            {t.cancel}
          </Button>
          {ready && (
            <Button type="submit" form={formId} variant="primary" busy={busy}>
              {t.console.setPassword}
            </Button>
          )}
        </>
      }
    >
      {ready ? (
        <form id={formId} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
          <PasswordField
            autoFocus
            label={t.config.newPassword(i.user)}
            hint={t.console.setPasswordHint}
            error={tried && wrong ? t.create.badPassword : undefined}
            value={password}
            onValueChange={setPassword}
          />
          <Notice title={t.console.sshKeepsKey}>
            <p className="m-0">{t.console.sshKeepsKeyHint}</p>
            <Button
              size="sm"
              className="mt-2"
              disabled={busy}
              onClick={() => {
                onClose();
                act(i, "change");
              }}
            >
              {t.console.addKey}
            </Button>
          </Notice>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.change.refused}>
              {errorText(refusal)}
            </Notice>
          )}
        </form>
      ) : (
        <Notice title={t.config.noAccess}>{t.config.whyNoAccess[i.guest_agent || "off"]}</Notice>
      )}
    </Dialog>
  );
}
