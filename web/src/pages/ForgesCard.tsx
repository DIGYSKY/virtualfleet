import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearch } from "@tanstack/react-router";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { api, ask, type Forge, type Schemas } from "@/api/client";
import { forgesQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { Fields } from "@/app/CreateEntrypoint";
import { focusFirstError } from "@/app/passwords";
import { appHref } from "@/app/projects";
import { useRemoval } from "@/app/removal";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { PasswordField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatDay } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const path = (name: string) => ({ params: { path: { name } } });

/** What GitHub adds to the address when it sends the browser back. */
export type ProjectsSearch = { code?: string; state?: string; setup_action?: string };

export const readProjectsSearch = (search: Record<string, unknown>): ProjectsSearch => {
  const { code, state, setup_action } = search;
  if (code && state) return { code: String(code), state: String(state) };
  return setup_action ? { setup_action: String(setup_action) } : {};
};

/** The accesses that open private repositories. Only an administrator sees them. */
export function ForgesCard() {
  const { t, locale } = useI18n();
  const list = useQuery(forgesQuery);
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<Forge>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (f?: Forge) => {
    setEdited(f);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<Forge>({
    call: (f) => ask(api.DELETE("/forges/{name}", path(f.name))),
    done: (f) => t.forges.removed(f.name),
    failed: (f) => t.forges.removeFailed(f.name),
    refresh: [forgesQuery.queryKey],
  });
  const columns: Column<Forge>[] = [
    {
      id: "name",
      header: t.forges.name,
      width: "18%",
      sortBy: (f) => f.name,
      cell: (f) => <span className="break-words font-semibold">{f.name}</span>,
    },
    {
      id: "forge",
      header: t.forges.forge,
      cell: (f) => {
        const end = f.expires_at && formatDay(f.expires_at, locale);
        const over = !!f.expires_at && Date.parse(f.expires_at) < Date.now();
        return (
          <span className="break-words">
            <span className="block break-all font-mono text-sm">{f.url}</span>
            <span className="block text-muted text-sm">
              {[f.app ? t.forges.app : t.forges.kinds[f.type], f.account].filter(Boolean).join(", ")}
            </span>
            {end && (
              <span className={`block text-sm ${over ? "text-danger" : "text-muted"}`}>
                {over ? t.forges.expired(end) : t.forges.expires(end)}
              </span>
            )}
          </span>
        );
      },
    },
    {
      id: "apps",
      header: t.forges.apps,
      width: "20%",
      cell: (f) => (
        <span className="flex flex-wrap gap-x-2">
          {f.apps?.map((name) => (
            <Link key={name} href={appHref(name)} className="text-accent underline-offset-3 hover:underline">
              {name}
            </Link>
          )) ?? "–"}
        </span>
      ),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (f) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          {f.install_url ? (
            <a
              href={f.install_url}
              aria-label={t.forges.chooseOf(f.name)}
              className={buttonClass("secondary", "sm")}
            >
              {t.forges.choose}
            </a>
          ) : (
            <Button size="sm" aria-label={t.forges.editOf(f.name)} onClick={() => edit(f)}>
              {t.forges.edit}
            </Button>
          )}
          <Button
            size="sm"
            className="text-danger!"
            aria-label={t.forges.removeOf(f.name)}
            onClick={() => removal.ask(f)}
          >
            {t.forges.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      <NewGithubApp />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.forges.title}
        note={t.forges.note}
        actions={<Button onClick={() => edit()}>{t.forges.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table
            label={t.forges.title}
            columns={columns}
            rows={items}
            rowKey={(f) => f.name}
            minWidth={680}
          />
        ) : (
          !list.isError && <EmptyState title={t.forges.empty}>{t.forges.emptyHint}</EmptyState>
        )}
      </Card>
      <ForgeDialog key={round} open={open} onOpenChange={setOpen} edited={edited} known={items} />
      <ConfirmDialog
        {...removal.dialog}
        title={t.forges.removeTitle(removal.target?.name ?? "")}
        action={t.forges.remove}
      >
        {t.forges.removeBody}
      </ConfirmDialog>
    </>
  );
}

/** Ends the creation of a GitHub App, when GitHub sends the browser back. */
function NewGithubApp() {
  const { t } = useI18n();
  const { code, state, setup_action } = useSearch({ from: "/projects" });
  const router = useRouter();
  const client = useQueryClient();
  const errorText = useErrorText();
  const [made, setMade] = useState<Forge>();
  const [failure, setFailure] = useState<unknown>();
  const sent = useRef("");
  useEffect(() => {
    // The code only works once.
    if (!code || !state || sent.current === code) return;
    sent.current = code;
    ask(api.POST("/github-apps/finish", { body: { code, state } }))
      .then((forge) => {
        setMade(forge);
        // An App reads nothing until it is installed, even for its owner.
        if (forge.install_url) window.open(forge.install_url, "_self");
        client.invalidateQueries({ queryKey: forgesQuery.queryKey });
      }, setFailure)
      .finally(() => router.history.replace("/projects"));
  }, [code, state, client, router]);
  const toast = useToast();
  useEffect(() => {
    if (!setup_action || sent.current === setup_action) return;
    sent.current = setup_action;
    // The App of an organization may wait for one of its owners.
    if (setup_action === "request") toast.success(t.forges.requested);
    else toast.success(t.forges.installed);
    router.history.replace("/projects");
  }, [setup_action, router, toast, t]);
  if (failure !== undefined) {
    return (
      <Notice tone="danger" announce title={t.forges.createFailed}>
        {errorText(failure)}
      </Notice>
    );
  }
  if (made) {
    return (
      <Notice
        tone="info"
        announce
        title={t.forges.created(made.name)}
        actions={
          <a href={made.install_url} className={buttonClass("primary")}>
            {t.forges.choose}
          </a>
        }
      >
        {t.forges.createdHint}
      </Notice>
    );
  }
  return code ? <Notice title={t.forges.creating} /> : null;
}

/** GitHub only takes the manifest from a form that the browser sends. */
function sendToGithub(m: Schemas["GithubAppManifest"]) {
  const form = document.createElement("form");
  form.method = "post";
  form.action = m.url;
  const field = document.createElement("input");
  field.type = "hidden";
  field.name = "manifest";
  field.value = m.manifest;
  form.append(field);
  document.body.append(form);
  form.submit();
}

type Kind = Forge["type"];
const kinds: readonly Kind[] = ["github", "gitea", "gitlab"];

function ForgeDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Forge;
  known: readonly Forge[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [kind, setKind] = useState<Kind>(edited?.type ?? "github");
  const [method, setMethod] = useState<"app" | "token">(edited ? "token" : "app");
  const [name, setName] = useState(edited?.name ?? "");
  const [url, setUrl] = useState(edited?.url ?? "");
  const [organization, setOrganization] = useState("");
  const [token, setToken] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const byApp = kind === "github" && method === "app";
  const address = url.trim();
  const wrong = {
    name: !/^[a-z][a-z0-9-]*$/.test(name)
      ? t.forges.badName
      : !edited && known.some((f) => f.name === name)
        ? t.forges.known
        : undefined,
    url:
      !byApp && (address ? !/^https?:\/\/[^\s/@]+(\/\S*)?$/i.test(address) : kind === "gitea")
        ? t.forges.badUrl
        : undefined,
    token: byApp || token.trim() ? undefined : t.forges.noToken,
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (wrong.name || wrong.url || wrong.token) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      if (byApp) {
        const body = {
          name,
          page: `${location.origin}/projects`,
          ...(organization.trim() && { organization: organization.trim() }),
        };
        sendToGithub(await ask(api.POST("/github-apps", { body })));
        return; // the page is about to go
      }
      const body = { type: kind, token: token.trim(), ...(address && { url: address }) };
      const kept = await ask(api.PUT("/forges/{name}", { ...path(name), body }));
      client.invalidateQueries({ queryKey: forgesQuery.queryKey });
      onOpenChange(false);
      toast.success(t.forges.kept(kept.name));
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
      title={edited ? t.forges.editOf(edited.name) : t.forges.add}
      description={byApp ? t.forges.appHint : t.forges.checked}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {byApp ? t.forges.toGithub : t.forges.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {!edited && (
            <>
              <SelectField
                label={t.forges.forge}
                options={kinds.map((one) => ({ value: one, label: t.forges.kinds[one] }))}
                value={kind}
                onValueChange={setKind}
              />
              {kind === "github" && (
                <SelectField
                  label={t.forges.method}
                  options={[
                    { value: "app", label: t.forges.withApp },
                    { value: "token", label: t.forges.withToken },
                  ]}
                  value={method}
                  onValueChange={setMethod}
                />
              )}
              <TextField
                label={t.forges.name}
                hint={t.forges.nameHint}
                error={tried ? wrong.name : undefined}
                mono
                {...plain}
                value={name}
                onValueChange={(next) => setName(next.trim())}
              />
            </>
          )}
          {byApp ? (
            <TextField
              label={t.forges.organization}
              hint={t.forges.organizationHint}
              optional
              {...plain}
              value={organization}
              onValueChange={setOrganization}
            />
          ) : (
            <>
              {!edited && (
                <TextField
                  label={t.forges.url}
                  hint={t.forges.urlHint[kind]}
                  optional={kind !== "gitea"}
                  error={tried ? wrong.url : undefined}
                  type="url"
                  inputMode="url"
                  mono
                  {...plain}
                  value={url}
                  onValueChange={setUrl}
                />
              )}
              {/^http:/i.test(address) && <Notice tone="warning" title={t.forges.unsafe} />}
              <PasswordField
                label={t.forges.token}
                hint={t.forges.tokenHint[kind]}
                error={tried ? wrong.token : undefined}
                value={token}
                onValueChange={setToken}
              />
            </>
          )}
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.forges.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          {!byApp && (
            <CodeBlock
              label={t.create.command}
              code={`vfctl add forge ${name || "…"} type=${kind}${address ? ` url=${quote(address)}` : ""} token-file=…`}
            />
          )}
        </Fields>
      </form>
    </Dialog>
  );
}
