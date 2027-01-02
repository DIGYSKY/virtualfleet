import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type DatabaseUser, type DatabaseUsers } from "@/api/client";
import { databaseUsersQuery, secretsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { profiles, sameRights, type UserDraft, userCommand, userMistake } from "./databaseUsers";
import { focusFirstError } from "./passwords";

type Window = { database: DatabaseUsers; open: boolean; onOpenChange: (open: boolean) => void };

/** Adds a user or a role, or changes what it may do. */
export function DatabaseUserDialog({
  database,
  kind,
  edited,
  open,
  onOpenChange,
}: Window & { kind: "user" | "role"; edited?: DatabaseUser }) {
  const { t } = useI18n();
  const say = t.databases;
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState(edited?.name ?? "");
  const [before] = useState<UserDraft>({ profile: edited?.profile ?? "none", roles: edited?.roles ?? [] });
  const [draft, setDraft] = useState<UserDraft>(
    edited ? before : { profile: kind === "role" || !database.roles.length ? "read" : "none", roles: [] },
  );
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const badName = edited ? undefined : userMistake(name, database, t);
  const unchanged = !!edited && sameRights(before, draft);
  const app = { name: database.app };

  const save = () => {
    const { profile } = draft;
    const roles = [...draft.roles];
    if (edited) {
      const params = { path: { ...app, user: edited.name } };
      return kind === "role"
        ? ask(api.PATCH("/apps/{name}/database/roles/{user}", { params, body: { profile } }))
        : ask(api.PATCH("/apps/{name}/database/users/{user}", { params, body: { profile, roles } }));
    }
    const params = { path: app };
    return kind === "role"
      ? ask(api.POST("/apps/{name}/database/roles", { params, body: { name, profile } }))
      : ask(api.POST("/apps/{name}/database/users", { params, body: { name, profile, roles } }));
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (unchanged) return;
    if (badName) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      const saved = await save();
      for (const { queryKey } of [databaseUsersQuery(database.app), secretsQuery])
        client.invalidateQueries({ queryKey });
      onOpenChange(false);
      if (edited) toast.success(say.saved(saved.name));
      else toast.success(say.added(saved.name), saved.secret && say.inSecret(saved.secret));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? say.editTitle(edited.name) : say.addTitle[kind]}
      description={edited ? undefined : say.addHint[kind]}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={unchanged}>
            {edited ? say.save : say.add[kind]}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={say.saveFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          {!edited && (
            <TextField
              label={say.name}
              hint={say.nameHint}
              error={tried ? badName : undefined}
              mono
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              value={name}
              onValueChange={(next) => setName(next.trim())}
            />
          )}
          <SelectField
            label={say.profile}
            hint={say.profileHint}
            value={draft.profile}
            options={profiles
              .filter((p) => kind === "user" || p !== "none" || before.profile === "none")
              .map((value) => ({ value, label: say.profiles[value], note: say.profileNotes[value] }))}
            onValueChange={(profile) => setDraft({ ...draft, profile })}
          />
          {kind === "user" && database.roles.length > 0 && (
            <Roles
              database={database}
              chosen={draft.roles}
              onChange={(roles) => setDraft({ ...draft, roles })}
            />
          )}
          {!unchanged && (
            <CodeBlock
              label={t.create.command}
              code={userCommand(
                edited ? "set" : "add",
                kind,
                database.app,
                edited?.name ?? name,
                draft,
                edited && before,
              )}
            />
          )}
        </Fields>
      </form>
    </Dialog>
  );
}

/** Several in PostgreSQL. In MariaDB, only one of them would count. */
function Roles({
  database,
  chosen,
  onChange,
}: {
  database: DatabaseUsers;
  chosen: readonly string[];
  onChange: (roles: string[]) => void;
}) {
  const { t } = useI18n();
  const say = t.databases;
  const title = useId();
  if (database.engine === "mariadb")
    return (
      <SelectField
        label={say.role}
        value={chosen[0] ?? ""}
        options={[
          { value: "", label: say.noRole },
          ...database.roles.map((r) => ({ value: r.name, label: r.name, note: say.profiles[r.profile] })),
        ]}
        onValueChange={(role) => onChange(role ? [role] : [])}
      />
    );
  return (
    <fieldset aria-labelledby={title} className="m-0 flex flex-col gap-2 border-0 p-0">
      <span id={title} className="font-semibold">
        {say.roles}
      </span>
      {database.roles.map((r) => (
        <CheckboxField
          key={r.name}
          label={r.name}
          hint={say.profiles[r.profile]}
          checked={chosen.includes(r.name)}
          onCheckedChange={(on) =>
            onChange(on ? [...chosen, r.name] : chosen.filter((name) => name !== r.name))
          }
        />
      ))}
    </fieldset>
  );
}

/** Deletes a user or a role. What it owns needs someone else. */
export function DeleteDatabaseUser({
  database,
  user: u,
  open,
  onOpenChange,
}: Window & { user: DatabaseUser }) {
  const { t } = useI18n();
  const say = t.databases;
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const others = [...database.users, ...database.roles].filter(
    (o) => o.name !== u.name && o.kind !== "system",
  );
  const [heir, setHeir] = useState(others.find((o) => o.kind === "main")?.name ?? "");
  const gives = !!u.owns && database.engine === "postgresql";
  const confirm = async () => {
    setBusy(true);
    const params = {
      path: { name: database.app, user: u.name },
      query: gives ? { give_to: heir } : {},
    };
    try {
      await (u.kind === "role"
        ? ask(api.DELETE("/apps/{name}/database/roles/{user}", { params }))
        : ask(api.DELETE("/apps/{name}/database/users/{user}", { params })));
      for (const { queryKey } of [databaseUsersQuery(database.app), secretsQuery])
        client.invalidateQueries({ queryKey });
      toast.success(say.removed(u.name));
      onOpenChange(false);
    } catch (error) {
      toast.failure(say.removeFailed(u.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      danger
      title={u.kind === "role" ? say.removeRoleTitle(u.name) : say.removeTitle(u.name)}
      action={t.actions.delete}
      onConfirm={confirm}
    >
      <div className="flex flex-col gap-4">
        <p className="m-0">{u.kind === "role" ? say.removeRoleBody : say.removeBody}</p>
        {gives && (
          <SelectField
            label={say.giveTo}
            hint={say.owns(u.owns ?? 0)}
            value={heir}
            options={others.map((o) => ({ value: o.name, label: o.name }))}
            onValueChange={setHeir}
          />
        )}
      </div>
    </ConfirmDialog>
  );
}
