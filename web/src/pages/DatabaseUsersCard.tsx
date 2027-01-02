import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, ChevronDown, CircleCheck, Eye, KeyRound, Plus } from "lucide-react";
import { useState } from "react";
import { type App, api, ask, type DatabaseUser, type SharedSecret } from "@/api/client";
import { databaseUsersQuery, secretsQuery } from "@/api/queries";
import { actionIcons, useErrorText } from "@/app/actions";
import { DatabaseUserDialog, DeleteDatabaseUser } from "@/app/DatabaseUserDialogs";
import { isOurs, rightText } from "@/app/databaseUsers";
import { appHref } from "@/app/projects";
import { RelaunchDialog, RevealDialog } from "@/app/SecretDialog";
import { staleIn } from "@/app/secrets";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { Menu } from "@/components/Menu";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const few = 3;

type Window = "add-user" | "add-role" | "edit" | "delete" | "renew" | "disable" | "reveal" | "relaunch";

/** Who may connect to a database of the catalog, and what each one may do. Only for administrators. */
export function DatabaseUsersCard({ app }: { app: App }) {
  const { t } = useI18n();
  const say = t.databases;
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const online = app.state === "running";
  const list = useQuery({ ...databaseUsersQuery(app.name), enabled: online });
  // Each window keeps its content while it closes.
  const [open, setOpen] = useState<Window>();
  const [round, setRound] = useState(0);
  const [target, setTarget] = useState<DatabaseUser>();
  const [secret, setSecret] = useState<{ of: SharedSecret; value: string }>();
  const [busy, setBusy] = useState(false);
  const show = (what: Window, u?: DatabaseUser) => {
    setTarget(u);
    setRound((n) => n + 1);
    setOpen(what);
  };
  const window = (what: Window) => ({
    open: open === what,
    onOpenChange: (on: boolean) => setOpen(on ? what : undefined),
  });

  if (!online)
    return (
      <Card title={say.users}>
        <p className="m-0 text-muted">{say.offline}</p>
      </Card>
    );
  if (!list.data)
    return list.isError ? (
      <LoadFailure error={list.error} retry={list.refetch} />
    ) : (
      <Card title={say.users}>
        <Skeleton lines={3} />
      </Card>
    );
  const database = list.data;

  const secretOf = async (name?: string) =>
    (await client.fetchQuery({ ...secretsQuery, staleTime: 0 })).items.find(
      (s) => s.group === database.project && s.name === name,
    );
  const reveal = async (u: DatabaseUser) => {
    try {
      const of = await secretOf(u.secret);
      if (!of) return;
      const path = { name: of.group, secret: of.name };
      const { value } = await ask(api.GET("/groups/{name}/secrets/{secret}/value", { params: { path } }));
      setSecret({ of, value });
      show("reveal", u);
    } catch (error) {
      toast.failure(t.secrets.revealFailed, errorText(error));
    }
  };
  const refresh = () => client.invalidateQueries({ queryKey: databaseUsersQuery(app.name).queryKey });
  const renew = async () => {
    if (!target) return;
    setBusy(true);
    try {
      const path = { name: app.name, user: target.name };
      const u = await ask(api.POST("/apps/{name}/database/users/{user}/password", { params: { path } }));
      toast.success(say.renewed(u.name), u.secret && say.inSecret(u.secret));
      setOpen(undefined);
      refresh();
      const of = await secretOf(u.secret);
      if (of && staleIn(of).length) {
        setSecret({ of, value: "" });
        show("relaunch", u);
      }
    } catch (error) {
      toast.failure(say.renewFailed(target.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  const turn = async (u: DatabaseUser, disabled: boolean) => {
    setBusy(true);
    try {
      const path = { name: app.name, user: u.name };
      await ask(api.PATCH("/apps/{name}/database/users/{user}", { params: { path }, body: { disabled } }));
      toast.success(disabled ? say.disabledNow(u.name) : say.enabledNow(u.name));
      setOpen(undefined);
      refresh();
    } catch (error) {
      toast.failure(say.notSaved(u.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };

  const undeletable = (u: DatabaseUser) => {
    if (u.apps?.length) return say.usedBy(u.apps.join(", "));
    if (u.owns_elsewhere) return say.ownsElsewhere;
    if (u.owns && database.engine === "mariadb") return say.definer(u.owns);
  };
  const actions = (u: DatabaseUser) => (
    <Menu
      trigger={
        <Button size="sm" aria-label={say.menuOf(u.name)} icon={<ChevronDown aria-hidden size={14} />}>
          {say.menu}
        </Button>
      }
      actions={[
        ...(u.kind === "user"
          ? [
              {
                label: say.reveal,
                icon: <Eye aria-hidden size={16} />,
                denied: u.secret ? undefined : say.unknownPassword,
                onSelect: () => reveal(u),
              },
              {
                label: say.renew,
                icon: <KeyRound aria-hidden size={16} />,
                onSelect: () => show("renew", u),
              },
            ]
          : []),
        { label: say.edit, icon: actionIcons.change, onSelect: () => show("edit", u) },
        ...(u.kind === "user"
          ? [
              u.disabled
                ? {
                    label: say.enable,
                    icon: <CircleCheck aria-hidden size={16} />,
                    onSelect: () => turn(u, false),
                  }
                : {
                    label: say.disable,
                    icon: <Ban aria-hidden size={16} />,
                    onSelect: () => show("disable", u),
                  },
            ]
          : []),
        {
          label: t.actions.delete,
          icon: actionIcons.delete,
          danger: true,
          denied: undeletable(u),
          onSelect: () => show("delete", u),
        },
      ]}
    />
  );

  const name: Column<DatabaseUser> = {
    id: "name",
    header: say.name,
    width: "26%",
    sortBy: (u) => u.name,
    cell: (u) => (
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="break-all font-medium font-mono text-sm">{u.name}</span>
        {u.kind === "main" && <Tag>{say.main}</Tag>}
        {u.kind === "system" && <Tag>{say.system}</Tag>}
        {u.disabled && <Tag tone="warning">{say.disabled}</Tag>}
      </span>
    ),
  };
  const may: Column<DatabaseUser> = {
    id: "rights",
    header: say.rights,
    cell: (u) => <Rights user={u} />,
  };
  const last: Column<DatabaseUser> = {
    id: "actions",
    header: t.storage.actions,
    align: "end",
    cell: (u) => (isOurs(u) ? actions(u) : <span className="text-muted text-sm">{say.untouched}</span>),
  };
  const users: Column<DatabaseUser>[] = [
    name,
    may,
    {
      id: "apps",
      header: say.apps,
      cell: (u) =>
        u.apps?.length ? (
          <span className="flex flex-wrap gap-x-3">
            {u.apps.map((one) => (
              <Link
                key={one}
                href={appHref(one)}
                className="break-all text-accent underline-offset-3 hover:underline"
              >
                {one}
              </Link>
            ))}
          </span>
        ) : (
          <span className="text-muted">{say.noApp}</span>
        ),
    },
    last,
  ];
  const roles: Column<DatabaseUser>[] = [
    name,
    may,
    {
      id: "members",
      header: say.members,
      cell: (r) => (
        <span className="break-words">
          {database.users
            .filter((u) => u.roles.includes(r.name))
            .map((u) => u.name)
            .join(", ") || <span className="text-muted">{t.secrets.unused}</span>}
        </span>
      ),
    },
    last,
  ];
  const add = (kind: "user" | "role") => (
    <Button icon={<Plus aria-hidden size={16} />} onClick={() => show(`add-${kind}`)}>
      {say.add[kind]}
    </Button>
  );
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={say.users} note={say.usersNote(database.database)} actions={add("user")} flush>
        <Table label={say.users} columns={users} rows={database.users} rowKey={(u) => u.name} />
      </Card>
      <Card title={say.roles} note={say.rolesNote} actions={add("role")} flush>
        {database.roles.length ? (
          <Table label={say.roles} columns={roles} rows={database.roles} rowKey={(u) => u.name} />
        ) : (
          <EmptyState title={say.noRoles}>{say.noRolesHint}</EmptyState>
        )}
      </Card>
      <DatabaseUserDialog key={`user ${round}`} database={database} kind="user" {...window("add-user")} />
      <DatabaseUserDialog key={`role ${round}`} database={database} kind="role" {...window("add-role")} />
      {target && (
        <>
          <DatabaseUserDialog
            key={`edit ${round}`}
            database={database}
            kind={target.kind === "role" ? "role" : "user"}
            edited={target}
            {...window("edit")}
          />
          <DeleteDatabaseUser
            key={`delete ${round}`}
            database={database}
            user={target}
            {...window("delete")}
          />
          <ConfirmDialog
            {...window("renew")}
            busy={busy}
            title={say.renewTitle(target.name)}
            action={say.renew}
            onConfirm={renew}
          >
            <p className="m-0">{say.renewBody}</p>
            {!!target.apps?.length && <Notice tone="warning" title={say.renewApps(target.apps.join(", "))} />}
          </ConfirmDialog>
          <ConfirmDialog
            {...window("disable")}
            busy={busy}
            danger
            title={say.disableTitle(target.name)}
            action={say.disable}
            onConfirm={() => turn(target, true)}
          >
            <p className="m-0">{say.disableBody}</p>
            {!!target.apps?.length && (
              <Notice tone="warning" title={say.disableApps(target.apps.join(", "))} />
            )}
          </ConfirmDialog>
        </>
      )}
      {secret && (
        <>
          <RevealDialog
            secret={secret.of}
            value={secret.value}
            open={open === "reveal"}
            onOpenChange={(on) => {
              if (!on) {
                setSecret({ ...secret, value: "" });
                client.invalidateQueries({ queryKey: ["audit"] });
                setOpen(undefined);
              }
            }}
          />
          <RelaunchDialog key={`relaunch ${round}`} secret={secret.of} {...window("relaunch")} />
        </>
      )}
    </>
  );
}

/** The profile, the roles, and what was given by hand. */
function Rights({ user: u }: { user: DatabaseUser }) {
  const { t } = useI18n();
  const say = t.databases;
  const [all, setAll] = useState(false);
  const total = u.rights.length + (u.more_rights ?? 0);
  const shown = all ? u.rights : u.rights.slice(0, few);
  return (
    <div className="flex flex-col items-start gap-1 break-words">
      {(u.profile !== "none" || (!u.roles.length && !total)) && <span>{say.profiles[u.profile]}</span>}
      {u.roles.length > 0 && <span>{say.hasRoles(u.roles.join(", "))}</span>}
      {total > 0 && (
        <>
          <span className="text-muted text-sm">{say.byHand}</span>
          <ul className="m-0 list-none p-0 text-sm">
            {shown.map((r) => (
              <li key={`${r.kind} ${r.on}`} className="break-all">
                {rightText(r, t)}
              </li>
            ))}
            {all && !!u.more_rights && <li className="text-muted">{say.moreRights(u.more_rights)}</li>}
          </ul>
          {!all && total > shown.length && (
            <Button
              size="sm"
              variant="quiet"
              aria-label={say.allRightsOf(total, u.name)}
              onClick={() => setAll(true)}
            >
              {say.allRights(total)}
            </Button>
          )}
        </>
      )}
    </div>
  );
}
