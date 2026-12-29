import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { type Account, api, ask, type Invitation, type Role } from "@/api/client";
import { accessQuery, accountsQuery, sessionQuery, tokensQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { checkName, focusFirstError, isRefusal } from "@/app/passwords";
import { roles, useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatMoment } from "@/lib/format";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export function AccountsPage() {
  const { t } = useI18n();
  useTitle(t.accounts.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.accounts.title}>
        <Accounts />
      </Allowed>
    </>
  );
}

/** What waits for a confirmation. It outlives its window, which still shows it while closing. */
type Asked = { what: "remove" | "link" | "role"; account: Account; role?: Role };

function Accounts() {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(accountsQuery);
  const { data: tokens } = useQuery(tokensQuery);
  const { session } = useRights();
  const [asked, setAsked] = useState<Asked>();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [invitation, setInvitation] = useState<Invitation>();
  const [showing, setShowing] = useState(false);

  const mine = (a: Account) => session?.actor.kind === "account" && session.actor.name === a.name;
  const refresh = () => client.invalidateQueries({ queryKey: accountsQuery.queryKey });
  const show = (made: Invitation) => {
    setInvitation(made);
    setShowing(true);
    refresh();
  };
  const request = (next: Asked) => {
    setAsked(next);
    setOpen(true);
  };

  const changeRole = async (a: Account, role: Role) => {
    try {
      await ask(api.PATCH("/accounts/{name}", { params: { path: { name: a.name } }, body: { role } }));
      toast.success(t.accounts.changed(a.name, t.roles[role]));
      if (mine(a)) client.invalidateQueries({ queryKey: sessionQuery.queryKey });
    } catch (error) {
      toast.failure(t.accounts.changeFailed(a.name), errorText(error));
    }
    await refresh();
  };
  const confirm = async ({ what, account, role }: Asked) => {
    const params = { path: { name: account.name } };
    setBusy(true);
    try {
      if (what === "role" && role) await changeRole(account, role);
      else if (what === "link")
        show((await ask(api.POST("/accounts/{name}/invitation", { params }))) as Invitation);
      else {
        await ask(api.DELETE("/accounts/{name}", { params }));
        toast.success(t.accounts.removed(account.name));
        if (mine(account)) client.setQueryData(sessionQuery.queryKey, null);
        else {
          refresh();
          client.invalidateQueries({ queryKey: tokensQuery.queryKey });
        }
      }
      setOpen(false);
    } catch (error) {
      const failed = what === "link" ? t.accounts.inviteFailed : t.accounts.removeFailed(account.name);
      toast.failure(failed, errorText(error));
    } finally {
      setBusy(false);
    }
  };

  const owned = tokens?.items.filter((x) => x.owner && x.owner === asked?.account.name) ?? [];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.accounts.title} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={4} />
          </div>
        ) : list.data?.items.length ? (
          <AccountTable
            items={list.data.items}
            mine={mine}
            onRole={(account, role) =>
              mine(account) ? request({ what: "role", account, role }) : changeRole(account, role)
            }
            onLink={(account) => request({ what: "link", account })}
            onRemove={(account) => request({ what: "remove", account })}
          />
        ) : (
          list.data && <EmptyState title={t.accounts.empty}>{t.accounts.emptyHint}</EmptyState>
        )}
      </Card>
      <Invite onInvited={show} />
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={
          asked?.what === "role"
            ? t.accounts.ownTitle
            : (asked?.what === "link" ? t.accounts.resetTitle : t.accounts.removeTitle)(
                asked?.account.name ?? "",
              )
        }
        action={
          asked?.what === "role"
            ? t.accounts.ownAction
            : asked?.what === "link"
              ? t.accounts.create
              : t.accounts.remove
        }
        danger={asked?.what === "remove"}
        busy={busy}
        onConfirm={() => asked && confirm(asked)}
      >
        {asked?.what === "role" ? (
          t.accounts.ownBody(t.roles[asked.role ?? "viewer"])
        ) : asked?.what === "link" ? (
          t.accounts.resetBody
        ) : (
          <div className="flex flex-col gap-2">
            <p className="m-0">{t.accounts.removeBody}</p>
            {asked && mine(asked.account) && <p className="m-0 font-medium">{t.accounts.removeSelf}</p>}
            {owned.length > 0 && (
              <p className="m-0 font-medium">
                {t.accounts.removeTokens(owned.map((x) => x.name).join(", "))}
              </p>
            )}
          </div>
        )}
      </ConfirmDialog>
      <InvitationDialog invitation={invitation} open={showing} onOpenChange={setShowing} />
    </>
  );
}

function AccountTable({
  items,
  mine,
  onRole,
  onLink,
  onRemove,
}: {
  items: readonly Account[];
  mine: (a: Account) => boolean;
  onRole: (a: Account, role: Role) => void;
  onLink: (a: Account) => void;
  onRemove: (a: Account) => void;
}) {
  const { t, locale } = useI18n();
  const admins = items.filter((a) => a.role === "admin" && a.last_login_at);
  const last = (a: Account) => admins.length === 1 && admins[0] === a;
  const columns: Column<Account>[] = [
    {
      id: "name",
      header: t.accounts.name,
      cell: (a) => (
        <span className="flex flex-wrap items-center gap-x-2">
          <span className="break-all font-medium">{a.name}</span>
          {mine(a) && <Tag tone="info">{t.accounts.yours}</Tag>}
        </span>
      ),
    },
    {
      id: "role",
      header: t.roles.label,
      width: "11rem",
      cell: (a) => (
        <SelectField
          quietLabel
          label={t.accounts.roleOf(a.name)}
          options={roles.map((value) => ({ value, label: t.roles[value] }))}
          value={a.role}
          disabled={last(a)}
          onValueChange={(role) => role !== a.role && onRole(a, role)}
        />
      ),
    },
    {
      id: "totp",
      header: t.accounts.totp,
      width: "8rem",
      cell: (a) =>
        a.state !== "active" ? (
          <span className="text-muted">{t.accounts.totpStates.waiting}</span>
        ) : a.totp ? (
          t.accounts.totpStates.on
        ) : (
          <span className="text-warning">{t.accounts.totpStates.off}</span>
        ),
    },
    {
      id: "login",
      header: t.accounts.lastLogin,
      width: "9rem",
      cell: (a) => (
        <>
          {a.last_login_at ? formatMoment(a.last_login_at, locale) : a.state === "active" && t.accounts.never}
          {a.invited_until && a.state !== "expired" && (
            <span className="block text-muted text-sm">
              {t.accounts.invited(formatAt(a.invited_until, locale))}
            </span>
          )}
          {a.state === "expired" && <span className="text-warning">{t.accounts.expired}</span>}
        </>
      ),
    },
    {
      id: "actions",
      header: t.accounts.actions,
      width: "14.5rem",
      align: "end",
      cell: (a) => (
        <span className="inline-flex gap-1.5">
          <Button size="sm" aria-label={t.accounts.linkOf(a.name)} onClick={() => onLink(a)}>
            {t.accounts.link}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            disabled={last(a)}
            aria-label={t.accounts.removeOf(a.name)}
            onClick={() => onRemove(a)}
          >
            {t.accounts.remove}
          </Button>
        </span>
      ),
    },
  ];
  return (
    <>
      <Table
        label={t.accounts.title}
        fixed
        minWidth={820}
        columns={columns}
        rows={items}
        rowKey={(a) => a.name}
      />
      {admins.length < 2 && <p className="m-0 px-5 py-3 text-muted text-sm">{t.accounts.lastAdmin}</p>}
    </>
  );
}

function Invite({ onInvited }: { onInvited: (made: Invitation) => void }) {
  const { t } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [role, setRole] = useState<Role>("viewer");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const wrong = (text: string) => {
    setError(text);
    focusFirstError(form.current);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const bad = checkName(name.trim(), t);
    if (bad) return wrong(bad);
    setBusy(true);
    setError("");
    try {
      onInvited((await ask(api.POST("/accounts", { body: { name: name.trim(), role } }))) as Invitation);
      setName("");
      setRole("viewer");
    } catch (why) {
      if (isRefusal(why, "name_taken")) wrong(t.errors.name_taken);
      else toast.failure(t.accounts.inviteFailed, errorText(why));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t.accounts.invite}>
      <form ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4 pt-1.5">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(16rem,100%),1fr))] gap-4">
          <TextField
            label={t.accounts.accountName}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={name}
            onValueChange={setName}
            error={error}
          />
          <SelectField
            label={t.roles.label}
            hint={t.roles.help[role]}
            options={roles.map((value) => ({ value, label: t.roles[value] }))}
            value={role}
            onValueChange={setRole}
          />
        </div>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <Button type="submit" variant="primary" busy={busy}>
            {t.accounts.create}
          </Button>
          <span className="text-muted text-sm">{t.accounts.once}</span>
        </div>
      </form>
    </Card>
  );
}

function InvitationDialog({
  invitation,
  open,
  onOpenChange,
}: {
  invitation?: Invitation;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const { data: access } = useQuery(accessQuery);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.accounts.linkTitle(invitation?.account.name ?? "")}
      footer={
        <Button variant="primary" onClick={() => onOpenChange(false)}>
          {t.accounts.copied}
        </Button>
      }
    >
      {invitation && (
        <div className="flex flex-col gap-4">
          <p className="m-0">{t.accounts.linkBody(formatAt(invitation.expires_at, locale))}</p>
          {access?.outside && <Notice tone="warning" title={t.accounts.linkOutside} />}
          <CodeBlock label={t.accounts.linkLabel} code={`${location.origin}${invitation.path}`} />
        </div>
      )}
    </Dialog>
  );
}
