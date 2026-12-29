import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { api, ask, type Entrypoint, type EntrypointChange } from "@/api/client";
import { entrypointsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { useErrorText } from "./actions";
import { Fields, Verifications } from "./CreateEntrypoint";
import {
  BalancingFields,
  CertificateFields,
  type Choice,
  HealthFields,
  ListenFields,
  ProtectionFields,
  TargetFields,
  VisitorFields,
} from "./EntrypointFields";
import {
  addressesOf,
  asksPassword,
  type Balancing,
  balancingOf,
  checkBalancing,
  checkListen,
  checkProtection,
  entrypointHref,
  type Listen,
  listenCommand,
  listening,
  listenOf,
  opens,
  sameBalancing,
  sameGroups,
  setCommand,
  suit,
  toBalancingChange,
  toListenChange,
} from "./entrypoints";

type Shown = { e: Entrypoint; open: boolean; onOpenChange: (open: boolean) => void };

/**
 * Where an entrypoint listens and leads. With `among`, the only instances to offer, the
 * window has its other settings too: its page is not there to give them.
 */
export function ChangeEntrypoint({ e, open, onOpenChange, among }: Shown & { among?: readonly Choice[] }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const [listenDraft, setListen] = useState<Listen>();
  const [balancingDraft, setBalancing] = useState<Balancing>();
  const [tried, setTried] = useState(0);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();

  const whole = !!among;
  const saved = { listen: listenOf(e), balancing: balancingOf(e) };
  const listen = listenDraft ?? saved.listen;
  const balancing = balancingDraft ?? saved.balancing;
  const own = e.certificate?.auto === false;
  const all = {
    listen: { ...checkListen(listen, t, own), ...checkProtection(listen, t, saved.listen.locked) },
    balancing: whole ? checkBalancing(balancing, t) : {},
  };
  const wrong = tried ? all : { listen: {}, balancing: {} };
  const count = Object.keys(all.listen).length + Object.keys(all.balancing).length;
  const moved = {
    listen: JSON.stringify(listen) !== JSON.stringify(saved.listen),
    balancing: !sameBalancing(balancing, saved.balancing),
  };

  const editListen = (next: Partial<Listen>) => {
    setRefusal(undefined);
    setListen({ ...listen, ...next });
    if (whole && next.protocol) setBalancing(suit(balancing, listen.protocol, next.protocol));
  };
  const editBalancing = (next: Partial<Balancing>) => {
    setRefusal(undefined);
    setBalancing({ ...balancing, ...next });
  };
  const close = (next: boolean) => {
    setListen(undefined);
    setBalancing(undefined);
    setTried(0);
    setRefusal(undefined);
    onOpenChange(next);
  };
  // To the first mistake, each time the change is asked for.
  useEffect(() => {
    if (tried) form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [tried]);

  const listenChange = (): EntrypointChange => {
    const change = toListenChange(listen);
    // To ask for HTTPS again would replace a certificate of the person by an automatic one.
    if (listen.protocol === saved.listen.protocol) {
      delete change.protocol;
      if (listen.certificate === "auto" && !own) delete change.certificate;
    }
    if (sameGroups(listen, saved.listen)) delete change.from;
    else change.from = [...listen.from];
    if (saved.listen.locked && !asksPassword(listen)) change.password = "";
    if (!listen.limited && saved.listen.limited) change.allow = [];
    if (listen.limited && addressesOf(listen).join() === e.allow?.join()) delete change.allow;
    return change;
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (count) {
      setTried((n) => n + 1);
      return;
    }
    setBusy(true);
    try {
      await ask(
        api.PATCH("/entrypoints/{name}", {
          params: { path: { name: e.name } },
          body: {
            ...(moved.listen && listenChange()),
            ...(moved.balancing && toBalancingChange(balancing)),
          },
        }),
      );
      await client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      client.invalidateQueries({ queryKey: ["scaling"] });
      close(false);
      toast.success(t.traffic.applied(e.name));
    } catch (error) {
      setRefusal(error);
    } finally {
      setBusy(false);
    }
  };

  const { host, port, target, targetPort } = all.listen;
  const part = (title: string, fields: ReactNode) =>
    whole ? (
      <Card title={title}>
        <Fields>{fields}</Fields>
      </Card>
    ) : (
      fields
    );
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      busy={busy}
      size={whole ? "workspace" : "form"}
      title={whole ? t.traffic.changeAll(e.name) : t.traffic.changeTitle(e.name)}
      footer={
        <>
          <Button disabled={busy} onClick={() => close(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            busy={busy}
            disabled={!moved.listen && !moved.balancing}
            focusableWhenDisabled
          >
            {opens(listen, saved.listen) ? t.traffic.access.open : t.traffic.apply}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        ref={form}
        noValidate
        onSubmit={submit}
        className={
          whole
            ? "grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(26rem,100%),1fr))] items-start gap-5"
            : "flex min-w-0 flex-col gap-4"
        }
      >
        {refusal !== undefined && (
          <div className="col-span-full">
            <Notice tone="danger" announce title={t.traffic.applyFailed(e.name)}>
              {errorText(refusal)}
            </Notice>
          </div>
        )}
        {part(
          t.traffic.listen,
          <>
            <ListenFields value={listen} edit={editListen} wrong={wrong.listen} saved={e} />
            <ProtectionFields value={listen} edit={editListen} wrong={wrong.listen} saved={e} />
          </>,
        )}
        {part(
          t.traffic.target,
          <>
            <TargetFields value={listen} edit={editListen} wrong={wrong.listen} among={among} />
            <VisitorFields value={listen} edit={editListen} />
          </>,
        )}
        {listen.protocol === "https" &&
          part(
            t.traffic.certificate,
            <CertificateFields value={listen} edit={editListen} wrong={wrong.listen} own={own} />,
          )}
        {whole && (
          <>
            {part(
              t.traffic.check,
              <HealthFields
                protocol={listen.protocol}
                value={balancing}
                edit={editBalancing}
                wrong={wrong.balancing}
              />,
            )}
            {part(
              t.traffic.balancing,
              <BalancingFields
                protocol={listen.protocol}
                value={balancing}
                edit={editBalancing}
                wrong={wrong.balancing}
              />,
            )}
          </>
        )}
        <div className="flex min-w-0 flex-col gap-4">
          {(moved.listen || moved.balancing) && (
            <Verifications
              entrypoint={e.name}
              listen={listen}
              balancing={balancing}
              ready={open && !host && !port && !target && !targetPort}
            />
          )}
          <CodeBlock
            label={t.create.command}
            code={[
              listenCommand(e.name, listen, saved.listen),
              ...(whole ? [setCommand(e.name, balancing)] : []),
            ].join("\n")}
          />
          {whole && (
            <p className="m-0 text-muted text-sm">
              {t.apps.entrypoints.more}{" "}
              <Link
                href={entrypointHref(e.name)}
                className="text-accent underline underline-offset-3 hover:no-underline"
              >
                {t.apps.entrypoints.page}
              </Link>
              .
            </p>
          )}
        </div>
      </form>
    </Dialog>
  );
}

export function DeleteEntrypoint({ e, open, onOpenChange, onDone }: Shown & { onDone?: () => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const confirm = async () => {
    setBusy(true);
    try {
      await ask(api.DELETE("/entrypoints/{name}", { params: { path: { name: e.name } } }));
      onOpenChange(false);
      onDone?.();
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey, exact: true });
      toast.success(t.traffic.deleted(e.name));
    } catch (error) {
      toast.failure(t.traffic.deleteFailed(e.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.traffic.deleteTitle(e.name)}
      action={t.traffic.delete}
      danger
      busy={busy}
      onConfirm={confirm}
    >
      {t.traffic.deleteBody(listening(e), e.target)}{" "}
      {e.subdomain &&
        !e.subdomain.asked &&
        e.subdomain.state !== "foreign" &&
        t.subdomains.goesToo(e.subdomain.host)}
    </ConfirmDialog>
  );
}
