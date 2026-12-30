import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Channel, type Schemas } from "@/api/client";
import { channelsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { Fields } from "@/app/CreateEntrypoint";
import { nameMistake } from "@/app/draft";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, PasswordField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatAt } from "@/lib/format";
import { Allowed } from "./Forbidden";
import { HeartbeatCard } from "./HeartbeatCard";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

const path = (name: string) => ({ params: { path: { name } } });

type Kind = Schemas["AlertKind"];
type Security = Schemas["MailServer"]["security"];
const types: readonly Channel["type"][] = ["discord", "email", "ntfy", "slack", "telegram", "webhook"];
const botToken = /^\d+:[\w-]{10,}$/;
const botChat = /^(-?\d+|@\w{4,32})$/;
const securities: readonly Security[] = ["tls", "starttls", "none"];
const usualPort: Record<Security, string> = { tls: "465", starttls: "587", none: "25" };

export function NotificationsPage() {
  const { t } = useI18n();
  useTitle(t.channels.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.channels.title}>
        <div className="grid gap-4">
          <Channels />
          <HeartbeatCard />
        </div>
      </Allowed>
    </>
  );
}

function Channels() {
  const { t, locale } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(channelsQuery);
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<Channel>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const [testing, setTesting] = useState("");
  const edit = (c?: Channel) => {
    setEdited(c);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<Channel>({
    call: (c) => ask(api.DELETE("/channels/{name}", path(c.name))),
    done: (c) => t.channels.removed(c.name),
    failed: (c) => t.channels.removeFailed(c.name),
    refresh: [channelsQuery.queryKey],
  });
  const test = async (name: string) => {
    setTesting(name);
    try {
      await ask(api.POST("/channels/{name}/test", path(name)));
      toast.success(t.channels.tested(name));
    } catch (error) {
      toast.failure(t.channels.testFailed, errorText(error));
    } finally {
      setTesting("");
    }
  };
  const columns: Column<Channel>[] = [
    {
      id: "name",
      header: t.channels.name,
      width: "18%",
      sortBy: (c) => c.name,
      cell: (c) => <span className="break-words font-semibold">{c.name}</span>,
    },
    {
      id: "to",
      header: t.channels.to,
      cell: (c) => (
        <span className="break-words">
          {t.channels.types[c.type]}
          <span className="block break-words text-muted text-sm">{c.target}</span>
        </span>
      ),
    },
    {
      id: "told",
      header: t.channels.told,
      width: "17%",
      cell: (c) => (
        <>
          <span title={c.kinds.map((k) => t.channels.kinds[k]).join(", ") || undefined}>
            {c.kinds.length ? t.channels.some(c.kinds.length) : t.channels.allTold}
          </span>
          {c.only_new && <span className="block text-muted text-sm">{t.channels.onlyNew}</span>}
        </>
      ),
    },
    {
      id: "state",
      header: t.channels.state,
      width: "24%",
      cell: (c) =>
        c.paused ? (
          <span className="text-muted">{t.channels.paused}</span>
        ) : c.error ? (
          <>
            <span className="font-medium text-danger">{t.channels.failing}</span>
            <span className="block break-words text-muted text-sm">{c.error}</span>
          </>
        ) : (
          c.sent_at && t.channels.sent(formatAt(c.sent_at, locale))
        ),
    },
    {
      id: "actions",
      header: t.storage.actions,
      width: "19.5rem",
      align: "end",
      cell: (c) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button
            size="sm"
            busy={testing === c.name}
            aria-label={t.channels.testOf(c.name)}
            onClick={() => test(c.name)}
          >
            {t.channels.test}
          </Button>
          <Button size="sm" aria-label={t.channels.editOf(c.name)} onClick={() => edit(c)}>
            {t.channels.edit}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            aria-label={t.channels.removeOf(c.name)}
            onClick={() => removal.ask(c)}
          >
            {t.channels.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.channels.title}
        note={t.channels.note}
        actions={<Button onClick={() => edit()}>{t.channels.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table
            label={t.channels.title}
            columns={columns}
            rows={items}
            rowKey={(c) => c.name}
            minWidth={900}
          />
        ) : (
          !list.isError && <EmptyState title={t.channels.empty}>{t.channels.emptyHint}</EmptyState>
        )}
      </Card>
      <ChannelDialog key={round} open={open} onOpenChange={setOpen} edited={edited} known={items} />
      <ConfirmDialog
        {...removal.dialog}
        title={t.channels.removeTitle(removal.target?.name ?? "")}
        action={t.channels.remove}
      >
        {t.channels.removeBody}
      </ConfirmDialog>
    </>
  );
}

const isMail = (text: string) => /^([^<>@]*<)?[^\s@<>]+@[^\s@<>]+>?$/.test(text.trim());

function ChannelDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Channel;
  known: readonly Channel[];
}) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [type, setType] = useState(edited?.type ?? "discord");
  const [name, setName] = useState(edited?.name ?? "");
  const [url, setUrl] = useState("");
  const [secret, setSecret] = useState("");
  const [chat, setChat] = useState(edited?.chat ?? "");
  const before = edited?.mail;
  const [mail, setMail] = useState({
    host: before?.host ?? "",
    port: String(before?.port ?? 465),
    security: before?.security ?? ("tls" as Security),
    username: before?.username ?? "",
    password: "",
    from: before?.from ?? "",
    to: before?.to.join(", ") ?? "",
  });
  const [language, setLanguage] = useState(edited?.language ?? locale);
  const [some, setSome] = useState(!!edited?.kinds.length);
  const [kinds, setKinds] = useState<readonly Kind[]>(edited?.kinds ?? []);
  const [ended, setEnded] = useState(!edited?.only_new);
  const [paused, setPaused] = useState(!!edited?.paused);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const bot = type === "telegram";
  const hook = type !== "email" && !bot;
  const address = url.trim();
  const to = mail.to
    .split(",")
    .map((one) => one.trim())
    .filter(Boolean);
  const sameServer =
    !!before?.username &&
    before.host === mail.host.trim() &&
    String(before.port) === mail.port.trim() &&
    before.security === mail.security &&
    before.username === mail.username.trim();
  const valid = {
    discord: /^https:\/\/((ptb|canary)\.)?discord(app)?\.com\/api\/webhooks\/\S+$/,
    slack: /^https:\/\/hooks\.slack\.com\/services\/\S+$/,
    ntfy: /^https?:\/\/[^\s?#]+\/[\w-]{1,64}\/?$/i,
    webhook: /^https?:\/\/[^\s/]+(\/\S*)?$/i,
  };
  const wrong = {
    name: edited
      ? undefined
      : known.some((c) => c.name === name)
        ? t.channels.known
        : nameMistake(name, [], t) || undefined,
    url: hook && !(edited && !address) && !valid[type].test(address) ? t.channels.badUrl[type] : undefined,
    token: bot && !(edited && !secret) && !botToken.test(secret.trim()) ? t.channels.badToken : undefined,
    chat: bot && !botChat.test(chat.trim()) ? t.channels.badChat : undefined,
    host: type !== "email" || /^[^\s/@:]+$/.test(mail.host.trim()) ? undefined : t.channels.badHost,
    port:
      type !== "email" || (/^\d{1,5}$/.test(mail.port.trim()) && +mail.port > 0 && +mail.port < 65536)
        ? undefined
        : t.channels.badPort,
    password:
      type !== "email" || !mail.username.trim() || mail.password || sameServer
        ? undefined
        : t.channels.noPassword,
    from: type !== "email" || isMail(mail.from) ? undefined : t.channels.badMail,
    to: type !== "email" || (to.length && to.every(isMail)) ? undefined : t.channels.badMail,
    kinds: some && !kinds.length ? t.channels.noKind : undefined,
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.values(wrong).some(Boolean)) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      const username = mail.username.trim();
      const kept = await ask(
        api.PUT("/channels/{name}", {
          ...path(name),
          body: {
            type,
            language,
            kinds: some ? [...kinds] : [],
            only_new: !ended,
            paused,
            ...(type !== "email"
              ? {
                  ...(hook && address && { url: address }),
                  ...(bot && { chat: chat.trim() }),
                  ...(type !== "discord" && type !== "slack" && secret && { secret: secret.trim() }),
                }
              : {
                  mail: {
                    host: mail.host.trim(),
                    port: +mail.port,
                    security: mail.security,
                    from: mail.from.trim(),
                    to,
                    ...(username && { username }),
                    ...(username && mail.password && { password: mail.password }),
                  },
                }),
          },
        }),
      );
      client.invalidateQueries({ queryKey: channelsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.channels.kept(kept.name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;
  const show = (error?: string) => (tried ? error : undefined);
  const command = [
    `vfctl add channel ${name || "…"} type=${type}`,
    ...(bot
      ? ["token-file=…", `chat=${quote(chat.trim() || "…")}`]
      : hook
        ? [
            "url-file=…",
            ...(type === "webhook" && secret ? ["secret-file=…"] : []),
            ...(type === "ntfy" && secret ? ["token-file=…"] : []),
          ]
        : [
            `server=${quote(`${mail.host.trim() || "…"}:${mail.port.trim()}`)}`,
            ...((mail.port.trim() === "465") === (mail.security === "tls") && mail.security !== "none"
              ? []
              : [`security=${mail.security}`]),
            ...(mail.username.trim() ? [`user=${quote(mail.username.trim())}`, "password-file=…"] : []),
            `from=${quote(mail.from.trim() || "…")}`,
            `to=${quote(to.join(",") || "…")}`,
          ]),
    ...(some && kinds.length ? [`alerts=${kinds.join(",")}`] : []),
    ...(ended ? [] : ["ended=no"]),
    ...(paused ? ["paused=yes"] : []),
    `language=${language}`,
  ].join(" ");
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? t.channels.editOf(edited.name) : t.channels.add}
      description={t.channels.checked}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {edited ? t.channels.save : t.channels.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {!edited && (
            <>
              <SelectField
                label={t.channels.type}
                options={types.map((one) => ({ value: one, label: t.channels.types[one] }))}
                value={type}
                onValueChange={(next) => {
                  setType(next);
                  setSecret("");
                }}
              />
              <TextField
                label={t.channels.name}
                hint={t.channels.nameHint}
                error={show(wrong.name)}
                mono
                {...plain}
                value={name}
                onValueChange={(next) => setName(next.trim())}
              />
            </>
          )}
          {bot ? (
            <>
              <PasswordField
                label={t.channels.token}
                hint={edited ? t.channels.tokenKept : t.channels.tokenHint.telegram}
                error={show(wrong.token)}
                value={secret}
                onValueChange={setSecret}
              />
              <TextField
                label={t.channels.chat}
                hint={t.channels.chatHint}
                error={show(wrong.chat)}
                mono
                {...plain}
                value={chat}
                onValueChange={setChat}
              />
            </>
          ) : hook ? (
            <TextField
              label={type === "ntfy" ? t.channels.topic : t.channels.url}
              hint={edited ? t.channels.urlKept : t.channels.urlHint[type]}
              optional={!!edited}
              error={show(wrong.url)}
              type="url"
              inputMode="url"
              mono
              {...plain}
              value={url}
              onValueChange={setUrl}
            />
          ) : (
            <>
              <TextField
                label={t.channels.host}
                error={show(wrong.host)}
                mono
                {...plain}
                value={mail.host}
                onValueChange={(host) => setMail({ ...mail, host })}
              />
              <SelectField
                label={t.channels.security}
                options={securities.map((one) => ({ value: one, label: t.channels.securities[one] }))}
                value={mail.security}
                onValueChange={(security) =>
                  setMail({
                    ...mail,
                    security,
                    port: mail.port === usualPort[mail.security] ? usualPort[security] : mail.port,
                  })
                }
              />
              <TextField
                label={t.channels.port}
                error={show(wrong.port)}
                inputMode="numeric"
                maxLength={5}
                {...plain}
                value={mail.port}
                onValueChange={(port) => setMail({ ...mail, port })}
              />
              {mail.security === "none" && <Notice tone="warning" title={t.channels.clear} />}
              <TextField
                label={t.channels.username}
                optional
                {...plain}
                value={mail.username}
                onValueChange={(username) => setMail({ ...mail, username })}
              />
              {mail.username.trim() && (
                <PasswordField
                  label={t.channels.password}
                  hint={before?.username ? t.channels.passwordKept : undefined}
                  error={show(wrong.password)}
                  value={mail.password}
                  onValueChange={(password) => setMail({ ...mail, password })}
                />
              )}
              <TextField
                label={t.channels.from}
                error={show(wrong.from)}
                {...plain}
                value={mail.from}
                onValueChange={(from) => setMail({ ...mail, from })}
              />
              <TextField
                label={t.channels.recipients}
                hint={t.channels.recipientsHint}
                error={show(wrong.to)}
                {...plain}
                value={mail.to}
                onValueChange={(next) => setMail({ ...mail, to: next })}
              />
            </>
          )}
          {(type === "webhook" || type === "ntfy") && /^http:/i.test(address) && (
            <Notice tone="warning" title={t.channels.unsafe} />
          )}
          {type === "ntfy" && (
            <PasswordField
              label={t.channels.token}
              hint={edited?.signed ? t.channels.tokenKept : t.channels.tokenHint.ntfy}
              optional
              value={secret}
              onValueChange={setSecret}
            />
          )}
          {type === "webhook" && (
            <>
              <PasswordField
                label={t.channels.secret}
                hint={edited?.signed ? t.channels.secretKept : t.channels.secretHint}
                value={secret}
                onValueChange={setSecret}
              />
            </>
          )}
          <SelectField
            label={t.channels.language}
            options={(["fr", "en"] as const).map((one) => ({ value: one, label: t.channels.languages[one] }))}
            value={language}
            onValueChange={setLanguage}
          />
          <CheckboxField
            label={t.channels.choose}
            hint={t.channels.chooseHint}
            error={show(wrong.kinds)}
            checked={some}
            onCheckedChange={setSome}
          />
          {some && (
            <fieldset className="m-0 grid grid-cols-[repeat(auto-fit,minmax(min(14rem,100%),1fr))] gap-2.5 border-0 p-0 pl-6.5">
              <legend className="sr-only">{t.channels.told}</legend>
              {(Object.keys(t.channels.kinds) as Kind[]).map((k) => (
                <CheckboxField
                  key={k}
                  label={t.channels.kinds[k]}
                  checked={kinds.includes(k)}
                  onCheckedChange={(on) => setKinds(on ? [...kinds, k] : kinds.filter((x) => x !== k))}
                />
              ))}
            </fieldset>
          )}
          <CheckboxField label={t.channels.ended} checked={ended} onCheckedChange={setEnded} />
          {edited && (
            <CheckboxField
              label={t.channels.pause}
              hint={t.channels.pauseHint}
              checked={paused}
              onCheckedChange={setPaused}
            />
          )}
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.channels.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock label={t.create.command} code={command} />
        </Fields>
      </form>
    </Dialog>
  );
}
