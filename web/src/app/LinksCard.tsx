import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { type App, api, ask } from "@/api/client";
import { catalogQuery, databaseUsersQuery, projectsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { checkLinks, linkCommand, linksOf, type Offered, offeredTo } from "./catalog";
import { focusFirstError } from "./passwords";
import { appHref, type LinkDraft, toLinks } from "./projects";
import { useRights } from "./rights";

/** The apps of the catalog that an app uses, and the window that chooses them. */
export function LinksCard({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const { data: projects } = useQuery(projectsQuery);
  const { data: catalog } = useQuery(catalogQuery);
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const links = app.links ?? [];
  const offered = offeredTo(
    projects?.items.find((p) => p.name === app.project)?.apps ?? [],
    catalog?.items ?? [],
  );
  return (
    <Card
      title={t.catalog.links}
      actions={
        offered.length > 0 && (
          <Button
            size="sm"
            denied={denied("admin")}
            onClick={() => {
              setRound(round + 1);
              setOpen(true);
            }}
          >
            {t.catalog.link}
          </Button>
        )
      }
    >
      {links.length ? (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {links.map((l) => (
            <li key={l.app}>
              <Link
                href={appHref(l.app)}
                className="font-semibold text-accent underline-offset-3 hover:underline"
              >
                {l.app}
              </Link>
              {l.user && <span className="text-muted"> {t.databases.asUser(l.user)}</span>}
              <span className="block break-words font-mono text-muted text-sm">{l.variables.join(", ")}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="m-0 text-muted text-sm">
          {offered.length || !projects || !catalog ? t.catalog.noLink : t.catalog.nothingToLink}
        </p>
      )}
      <Links key={round} app={app} offered={offered} open={open} onOpenChange={setOpen} />
    </Card>
  );
}

function Links({
  app,
  offered,
  open,
  onOpenChange,
}: {
  app: App;
  offered: readonly Offered[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [before] = useState(() => linksOf(app));
  const [links, setLinks] = useState<LinkDraft[]>(before);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const wrong = checkLinks(links, t);
  const changed = linkCommand("", links) !== linkCommand("", before);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (Object.keys(wrong).length) {
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.PATCH("/apps/{name}", {
          params: { path: { name: app.name } },
          body: { links: toLinks(links) },
        }),
      );
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.catalog.linked, t.catalog.nextVersion);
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
      title={t.catalog.linkTitle(app.name)}
      description={t.catalog.linksHint}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={!changed}>
            {t.apps.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.catalog.linkFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <LinkFields offered={offered} links={links} onChange={setLinks} wrong={wrong} />
          {changed && <CodeBlock label={t.create.command} code={linkCommand(app.name, links)} />}
        </Fields>
      </form>
    </Dialog>
  );
}

/** The apps that can be linked, each with the variables that it gives. */
export function LinkFields({
  offered,
  links,
  onChange,
  wrong,
}: {
  offered: readonly Offered[];
  links: readonly LinkDraft[];
  onChange: (links: LinkDraft[]) => void;
  wrong: Record<string, string>;
}) {
  const { t } = useI18n();
  return offered.map((o) => {
    const link = links.find((l) => l.app === o.name);
    return (
      <div key={o.name} className="flex flex-col gap-2.5">
        <CheckboxField
          label={o.name}
          hint={o.gives.map((name) => (link?.prefix ?? "") + name).join(", ")}
          checked={!!link}
          onCheckedChange={(on) =>
            onChange(
              on ? [...links, { app: o.name, prefix: "", gives: o.gives }] : links.filter((l) => l !== link),
            )
          }
        />
        {link && (o.users || link.user) && (
          <UserField
            database={o.name}
            several={links.length > 1}
            user={link.user}
            onChange={(user) => onChange(links.map((l) => (l === link ? { ...l, user } : l)))}
          />
        )}
        {link && (
          <TextField
            label={links.length > 1 ? t.catalog.prefixOf(o.name) : t.catalog.prefix}
            hint={t.catalog.prefixHint}
            error={wrong[o.name]}
            optional
            mono
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            value={link.prefix}
            onValueChange={(prefix) =>
              onChange(links.map((l) => (l === link ? { ...l, prefix: prefix.trim() } : l)))
            }
          />
        )}
      </div>
    );
  });
}

/** Who the app is in the database. Only those whose password VirtualFleet knows. */
function UserField({
  database,
  several,
  user,
  onChange,
}: {
  database: string;
  several: boolean;
  user?: string;
  onChange: (user?: string) => void;
}) {
  const { t } = useI18n();
  const { data } = useQuery(databaseUsersQuery(database));
  const known = data?.users.filter((u) => u.secret && (!u.disabled || u.name === user)) ?? [];
  const missing = user && !known.some((u) => u.name === user);
  if (!known.length && !missing) return null;
  return (
    <SelectField
      label={several ? t.databases.connectAsOf(database) : t.databases.connectAs}
      value={user ?? ""}
      options={[
        { value: "", label: t.databases.mainUser },
        ...known.map((u) => ({
          value: u.name,
          label: u.name,
          note: [
            (u.profile !== "none" || !u.roles.length) && t.databases.profiles[u.profile],
            u.roles.length > 0 && t.databases.hasRoles(u.roles.join(", ")),
          ]
            .filter(Boolean)
            .join(". "),
        })),
        ...(missing ? [{ value: user, label: user }] : []),
      ]}
      onValueChange={(next) => onChange(next || undefined)}
    />
  );
}
