import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask, type Role, type Schemas, type Token } from "@/api/client";
import { tokensQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { checkName, focusFirstError, isRefusal } from "@/app/passwords";
import { roles } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { type Messages, useI18n } from "@/i18n/i18n";
import { formatAt, formatDay, formatMoment } from "@/lib/format";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

type Created = Schemas["TokenCreated"];

const soon = 14 * 24 * 3600_000;

export function TokensPage() {
  const { t } = useI18n();
  useTitle(t.tokens.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.tokens.title}>
        <Tokens />
      </Allowed>
    </>
  );
}

function Tokens() {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(tokensQuery);
  const [target, setTarget] = useState("");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [made, setMade] = useState<Created>();
  const refresh = () => client.invalidateQueries({ queryKey: tokensQuery.queryKey });

  const revoke = async () => {
    setBusy(true);
    try {
      await ask(api.DELETE("/tokens/{name}", { params: { path: { name: target } } }));
      toast.success(t.tokens.revoked(target));
      setOpen(false);
      refresh();
    } catch (error) {
      toast.failure(t.tokens.revokeFailed(target), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.tokens.title} note={t.tokens.note} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : list.data?.items.length ? (
          <TokenTable
            items={list.data.items}
            onRevoke={(name) => {
              setTarget(name);
              setOpen(true);
            }}
          />
        ) : (
          list.data && <EmptyState title={t.tokens.empty}>{t.tokens.emptyHint}</EmptyState>
        )}
      </Card>
      <Creation
        onCreated={(next) => {
          setMade(next);
          refresh();
        }}
      />
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={t.tokens.revokeTitle(target)}
        action={t.tokens.revoke}
        danger
        busy={busy}
        onConfirm={revoke}
      >
        {t.tokens.revokeBody}
      </ConfirmDialog>
      {/* The secret leaves the memory of the page along with the window. */}
      <Dialog
        open={!!made}
        onOpenChange={() => setMade(undefined)}
        title={t.tokens.made(made?.token.name ?? "")}
        footer={
          <Button variant="primary" onClick={() => setMade(undefined)}>
            {t.tokens.copied}
          </Button>
        }
      >
        {made && (
          <div className="flex flex-col gap-4">
            <CodeBlock label={t.tokens.copyNow} code={made.secret} />
            {made.token.agent ? (
              <>
                <CodeBlock
                  label={t.tokens.connect}
                  code={`claude mcp add --transport http virtualfleet ${location.origin}/mcp --header "Authorization: Bearer ${made.secret}"`}
                />
                <p className="m-0 text-muted text-sm">{t.tokens.connectHint}</p>
              </>
            ) : (
              <CodeBlock
                label={t.tokens.usage}
                code={`server = "${location.origin}"\ntoken = "${made.secret}"`}
              />
            )}
          </div>
        )}
      </Dialog>
    </>
  );
}

function TokenTable({ items, onRevoke }: { items: readonly Token[]; onRevoke: (name: string) => void }) {
  const { t, locale } = useI18n();
  const expiry = ({ expires_at }: Token) => {
    if (!expires_at) return <span className="text-warning">{t.tokens.eternal}</span>;
    const left = Date.parse(expires_at) - Date.now();
    if (left <= 0) return <span className="text-danger">{t.tokens.expired}</span>;
    if (left > soon) return formatDay(expires_at, locale);
    return <span className="text-warning">{t.tokens.soon(formatAt(expires_at, locale))}</span>;
  };
  const columns: Column<Token>[] = [
    {
      id: "name",
      header: t.tokens.name,
      sortBy: (x) => x.name,
      cell: (x) => (
        <>
          <span className="break-all font-medium font-mono text-sm">{x.name}</span>
          {x.agent && <span className="block text-muted text-sm">{agentTag(x, t)}</span>}
        </>
      ),
    },
    { id: "role", header: t.tokens.role, width: "9rem", cell: (x) => t.roles[x.role] },
    { id: "owner", header: t.tokens.owner, width: "11rem", cell: (x) => x.owner || t.actors.local("") },
    {
      id: "used",
      header: t.tokens.used,
      width: "11rem",
      sortBy: (x) => x.last_used_at ?? "",
      cell: (x) => (x.last_used_at ? formatMoment(x.last_used_at, locale) : t.tokens.never),
    },
    {
      id: "expires",
      header: t.tokens.expires,
      width: "14rem",
      sortBy: (x) => x.expires_at ?? "9",
      cell: expiry,
    },
    {
      id: "actions",
      header: t.accounts.actions,
      width: "8rem",
      align: "end",
      cell: (x) => (
        <Button
          size="sm"
          className="text-danger!"
          aria-label={t.tokens.revokeOf(x.name)}
          onClick={() => onRevoke(x.name)}
        >
          {t.tokens.revoke}
        </Button>
      ),
    },
  ];
  return (
    <Table
      label={t.tokens.title}
      fixed
      minWidth={900}
      columns={columns}
      rows={items}
      rowKey={(x) => x.name}
    />
  );
}

function agentTag({ ask_to_deploy: deploy, ask_to_operate: operate }: Token, t: Messages) {
  const { agentTag, agentAsks } = t.tokens;
  if (deploy && operate) return agentAsks.both;
  return deploy ? agentAsks.deploy : operate ? agentAsks.operate : agentTag;
}

type Days = "30" | "90" | "365" | "0";
const durations: readonly Days[] = ["30", "90", "365", "0"];

function Creation({ onCreated }: { onCreated: (made: Created) => void }) {
  const { t } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [role, setRole] = useState<Role>("viewer");
  const [days, setDays] = useState<Days>("90");
  const [agent, setAgent] = useState(false);
  const [askToDeploy, setAskToDeploy] = useState(false);
  const [askToOperate, setAskToOperate] = useState(false);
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
      onCreated(
        (await ask(
          api.POST("/tokens", {
            body: {
              name: name.trim(),
              role,
              days: +days,
              ...(agent && {
                agent,
                ask_to_deploy: askToDeploy && role !== "viewer",
                ask_to_operate: askToOperate && role !== "viewer",
              }),
            },
          }),
        )) as Created,
      );
      setName("");
      setRole("viewer");
      setDays("90");
      setAgent(false);
      setAskToDeploy(false);
      setAskToOperate(false);
    } catch (why) {
      if (isRefusal(why, "name_taken")) wrong(t.errors.name_taken);
      else toast.failure(t.tokens.createFailed, errorText(why));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t.tokens.add}>
      <form ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4 pt-1.5">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(14rem,100%),1fr))] gap-4">
          <TextField
            label={t.tokens.name}
            hint={t.tokens.nameHint}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={name}
            onValueChange={setName}
            error={error}
          />
          <SelectField
            label={t.tokens.role}
            hint={agent ? t.tokens.agentRole[role] : t.roles.help[role]}
            options={roles.map((value) => ({ value, label: t.roles[value] }))}
            value={role}
            onValueChange={setRole}
          />
          <SelectField
            label={t.tokens.duration}
            options={durations.map((value) => ({ value, label: t.tokens.durations[value] }))}
            value={days}
            onValueChange={setDays}
          />
        </div>
        <CheckboxField
          label={t.tokens.agent}
          hint={t.tokens.agentHint}
          checked={agent}
          onCheckedChange={setAgent}
        />
        {agent && role !== "viewer" && (
          <>
            <CheckboxField
              label={t.tokens.askToDeploy}
              checked={askToDeploy}
              onCheckedChange={setAskToDeploy}
            />
            <CheckboxField
              label={t.tokens.askToOperate}
              checked={askToOperate}
              onCheckedChange={setAskToOperate}
            />
          </>
        )}
        <div role="status" className="empty:hidden">
          {days === "0" && (
            <Notice tone="warning" title={t.tokens.warning}>
              {role === "admin" ? t.tokens.warningAdmin : t.tokens.warningOther}
            </Notice>
          )}
        </div>
        <Button type="submit" variant="primary" className="self-start" busy={busy}>
          {t.tokens.create}
        </Button>
      </form>
    </Card>
  );
}
