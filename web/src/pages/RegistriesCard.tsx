import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Registry } from "@/api/client";
import { registriesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { registryOf } from "@/app/registries";
import { useRemoval } from "@/app/removal";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { PasswordField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDay } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

const path = (host: string) => ({ params: { path: { name: host } } });

/** The accounts that open private images. Only an administrator sees them. */
export function RegistriesCard() {
  const { t, locale } = useI18n();
  const list = useQuery(registriesQuery);
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<Registry>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (r?: Registry) => {
    setEdited(r);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<Registry>({
    call: (r) => ask(api.DELETE("/registries/{name}", path(r.host))),
    done: (r) => t.registries.removed(r.host),
    failed: (r) => t.registries.removeFailed(r.host),
    refresh: [registriesQuery.queryKey],
  });
  const columns: Column<Registry>[] = [
    {
      id: "host",
      header: t.registries.host,
      width: "34%",
      sortBy: (r) => r.host,
      cell: (r) => <span className="break-all font-mono text-sm">{r.host}</span>,
    },
    {
      id: "username",
      header: t.registries.username,
      sortBy: (r) => r.username,
      cell: (r) => <span className="break-all">{r.username}</span>,
    },
    {
      id: "changed",
      header: t.registries.changed,
      width: "18%",
      sortBy: (r) => r.changed_at,
      cell: (r) => formatDay(r.changed_at, locale),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (r) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button size="sm" aria-label={t.registries.editOf(r.host)} onClick={() => edit(r)}>
            {t.registries.edit}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            aria-label={t.registries.removeOf(r.host)}
            onClick={() => removal.ask(r)}
          >
            {t.registries.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.registries.title}
        note={t.registries.note}
        actions={<Button onClick={() => edit()}>{t.registries.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table label={t.registries.title} columns={columns} rows={items} rowKey={(r) => r.host} />
        ) : (
          !list.isError && <EmptyState title={t.registries.empty}>{t.registries.emptyHint}</EmptyState>
        )}
      </Card>
      <AccountDialog key={round} open={open} onOpenChange={setOpen} edited={edited} known={items} />
      <ConfirmDialog
        {...removal.dialog}
        title={t.registries.removeTitle(removal.target?.host ?? "")}
        action={t.registries.remove}
      >
        {t.registries.removeBody}
      </ConfirmDialog>
    </>
  );
}

function AccountDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Registry;
  known: readonly Registry[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [host, setHost] = useState(edited?.host ?? "");
  const [username, setUsername] = useState(edited?.username ?? "");
  const [password, setPassword] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  // People copy the address of a page as well.
  const name = registryOf(`${host.trim().replace(/^https?:\/\//i, "")}/`);
  const badHost = !/^(localhost|[^/]*[.:][^/]*)$/i.test(host.trim().replace(/^https?:\/\/|\/.*$/gi, ""))
    ? t.registries.badHost
    : !edited && known.some((r) => r.host === name)
      ? t.registries.known
      : "";
  const badUsername = username.trim() ? "" : t.registries.noUsername;
  const badPassword = password ? "" : t.registries.noPassword;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badHost || badUsername || badPassword) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      const body = { username: username.trim(), password };
      const kept = await ask(api.PUT("/registries/{name}", { ...path(name), body }));
      client.invalidateQueries({ queryKey: registriesQuery.queryKey });
      onOpenChange(false);
      toast.success(t.registries.kept(kept.host));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? t.registries.editTitle(edited.host) : t.registries.add}
      description={t.registries.checked}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.registries.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        {!edited && (
          <TextField
            label={t.registries.host}
            hint={t.registries.hostHint}
            error={tried ? badHost || undefined : undefined}
            mono
            {...plain}
            value={host}
            onValueChange={setHost}
          />
        )}
        <TextField
          label={t.registries.username}
          error={tried ? badUsername || undefined : undefined}
          {...plain}
          value={username}
          onValueChange={setUsername}
        />
        <PasswordField
          label={t.registries.password}
          hint={t.registries.passwordHint}
          error={tried ? badPassword || undefined : undefined}
          value={password}
          onValueChange={setPassword}
        />
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.registries.refused}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock
          label={t.create.command}
          code={`vfctl add registry ${host.trim() ? name : "…"} user=${username.trim() || "…"} password-file=…`}
        />
      </form>
    </Dialog>
  );
}
