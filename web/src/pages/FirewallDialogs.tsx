import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { ApiError, api, ask, type Schemas } from "@/api/client";
import { firewallQuery, sessionQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import {
  checkRedirect,
  checkRule,
  type FirewallConfig,
  type FirewallDriver,
  type FirewallRedirect,
  type FirewallRule,
  tidyRule,
} from "@/app/firewall";
import { focusFirstError, isRefusal } from "@/app/passwords";
import { oneTimeCode } from "@/app/TotpSetup";
import { Button } from "@/components/Button";
import { Dialog } from "@/components/Dialog";
import { PasswordField, SelectField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

const two = "grid gap-4 sm:grid-cols-2";

export function RuleDialog({
  title,
  rule,
  driver,
  onClose,
  onSave,
}: {
  title: string;
  rule: FirewallRule;
  driver?: FirewallDriver;
  onClose: () => void;
  onSave: (rule: FirewallRule) => void;
}) {
  const { t } = useI18n();
  const say = t.firewall;
  const [r, setRule] = useState(rule);
  const [tried, setTried] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  // The rest of a profile of UFW comes from its name.
  const set = (change: Partial<FirewallRule>) =>
    setRule((old) => ({
      ...old,
      ...change,
      ...(("ports" in change || "protocol" in change) && { app: undefined }),
    }));
  const tidy = tidyRule(r);
  const wrong = tried ? checkRule(t, tidy) : {};
  const withPorts = !r.protocol || r.protocol === "tcp" || r.protocol === "udp";
  const more = ["source_ports", "enter", "leave", "family", "log"].some(
    (key) => rule[key as keyof FirewallRule],
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(checkRule(t, tidy)).length) return focusFirstError(form.current);
    onSave(tidy);
  };
  const text = (key: "ports" | "source_ports" | "from" | "to" | "enter" | "leave") => ({
    value: r[key] ?? "",
    error: wrong[key],
    mono: true,
    autoCapitalize: "off",
    spellCheck: false,
    onValueChange: (value: string) => set({ [key]: value }),
  });
  return (
    <Dialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={title}
      footer={
        <>
          <Button onClick={onClose}>{t.cancel}</Button>
          <Button variant="primary" type="submit" form={id}>
            {say.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className={two}>
          <SelectField
            label={say.fields.action}
            value={r.action}
            options={(["allow", "deny", "reject", "limit"] as const).map((value) => ({
              value,
              label: say.action[value],
              note: say.actionHint[value],
            }))}
            onValueChange={(action) => set({ action })}
          />
          <SelectField
            label={say.fields.direction}
            value={r.direction}
            options={(["in", "out", "forward"] as const).map((value) => ({
              value,
              label: say.direction[value],
              note: say.defaults[value],
            }))}
            onValueChange={(direction) => set({ direction })}
          />
          <SelectField
            label={say.fields.protocol}
            value={r.protocol ?? ""}
            options={[
              { value: "", label: `${say.protocols.any} (${say.protocols.both}…)` },
              ...(driver?.protocols ?? ["tcp", "udp"]).map((p) => ({ value: p, label: p.toUpperCase() })),
            ]}
            onValueChange={(protocol) => set({ protocol: protocol || undefined })}
          />
          <TextField
            label={say.fields.ports}
            hint={say.fields.portsHint}
            disabled={!withPorts}
            optional
            {...text("ports")}
          />
        </div>
        <TextField label={say.fields.from} hint={say.fields.fromHint} optional {...text("from")} />
        <TextField label={say.fields.to} hint={say.fields.toHint} optional {...text("to")} />
        <TextField
          label={say.fields.comment}
          optional
          maxLength={120}
          value={r.comment ?? ""}
          onValueChange={(comment) => set({ comment })}
        />
        <details open={more || undefined}>
          <summary className="min-h-8 cursor-pointer py-1 font-medium text-accent">{say.fields.more}</summary>
          <div className={`${two} pt-3`}>
            {r.direction !== "out" && (
              <TextField label={say.fields.enter} hint={say.fields.cardHint} optional {...text("enter")} />
            )}
            {r.direction !== "in" && (
              <TextField label={say.fields.leave} hint={say.fields.cardHint} optional {...text("leave")} />
            )}
            <TextField
              label={say.fields.sourcePorts}
              disabled={!withPorts}
              optional
              {...text("source_ports")}
            />
            {!r.from?.trim() && !r.to?.trim() && (
              <SelectField
                label={say.fields.family}
                value={r.family ?? ""}
                options={[
                  { value: "", label: say.families.any },
                  { value: "ipv4", label: say.families.ipv4 },
                  { value: "ipv6", label: say.families.ipv6 },
                ]}
                onValueChange={(family) => set({ family: family || undefined })}
              />
            )}
            <SelectField
              label={say.fields.log}
              value={r.log ?? ""}
              options={[
                { value: "", label: say.logs.none },
                { value: "new", label: say.logs.new },
                ...(driver?.log_all ? [{ value: "all" as const, label: say.logs.all }] : []),
              ]}
              onValueChange={(log) => set({ log: log || undefined })}
            />
          </div>
        </details>
      </form>
    </Dialog>
  );
}

export function RedirectDialog({
  onClose,
  onSave,
}: {
  onClose: () => void;
  onSave: (one: FirewallRedirect) => void;
}) {
  const { t } = useI18n();
  const say = t.firewall;
  const [r, setRedirect] = useState({ port: "", to: "", from: "", comment: "" });
  const [protocol, setProtocol] = useState<FirewallRedirect["protocol"]>("tcp");
  const [tried, setTried] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const id = useId();
  const found = checkRedirect(t, r);
  const wrong: typeof found = tried ? found : {};
  const text = (key: keyof typeof r) => ({
    value: r[key],
    onValueChange: (value: string) => setRedirect((old) => ({ ...old, [key]: value })),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(found).length) return focusFirstError(form.current);
    onSave({
      protocol,
      port: Number(r.port),
      to: r.to.trim(),
      ...(r.from.trim() && { from: r.from.trim() }),
      ...(r.comment.trim() && { comment: r.comment.trim() }),
    });
  };
  return (
    <Dialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={say.addRedirect}
      footer={
        <>
          <Button onClick={onClose}>{t.cancel}</Button>
          <Button variant="primary" type="submit" form={id}>
            {say.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className={two}>
          <SelectField
            label={say.fields.protocol}
            value={protocol}
            options={[
              { value: "tcp", label: "TCP" },
              { value: "udp", label: "UDP" },
            ]}
            onValueChange={setProtocol}
          />
          <TextField label={say.redirectPort} inputMode="numeric" error={wrong.port} {...text("port")} />
        </div>
        <TextField label={say.redirectTo} hint={say.redirectToHint} mono error={wrong.to} {...text("to")} />
        <TextField
          label={say.fields.from}
          hint={say.fields.fromHint}
          optional
          mono
          error={wrong.from}
          {...text("from")}
        />
        <TextField label={say.fields.comment} optional maxLength={120} {...text("comment")} />
      </form>
    </Dialog>
  );
}

function Consequences({ plan }: { plan: Schemas["FirewallPlan"] }) {
  const { t } = useI18n();
  const say = t.firewall.trial;
  return (
    <>
      {plan.session && (
        <Notice tone="danger" title={say.session}>
          {say.sessionHint}
        </Notice>
      )}
      {plan.outgoing && (
        <Notice tone="warning" title={say.outgoing}>
          {say.outgoingHint}
        </Notice>
      )}
      {plan.closes.length ? (
        <Notice
          tone={plan.closes.some((c) => c.role === "ssh" || c.role === "interface") ? "danger" : "warning"}
          title={say.closes}
        >
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {plan.closes.map((c) => (
              <li key={`${c.port}/${c.protocol}`} className="break-words">
                <span className="font-medium">{say.roles[c.role](c.name ?? "")}</span>
                {`, ${c.port}/${c.protocol}, ${c.partly ? say.some : say.all}`}
                {c.families.length === 1 && ` ${say.only(c.families[0] === "ipv6" ? "IPv6" : "IPv4")}`}
              </li>
            ))}
          </ul>
        </Notice>
      ) : (
        !plan.session && !plan.outgoing && <Notice title={say.closesNothing} />
      )}
    </>
  );
}

/** Says what the change closes, and asks who is there before it applies. */
export function TrialDialog({
  config,
  revision,
  onClose,
  onStarted,
}: {
  config: FirewallConfig;
  revision: string;
  onClose: () => void;
  onStarted: () => void;
}) {
  const { t } = useI18n();
  const say = t.firewall.trial;
  const client = useQueryClient();
  const errorText = useErrorText();
  const { data: session } = useQuery(sessionQuery);
  const plan = useQuery({
    queryKey: ["firewall-check", config, revision],
    queryFn: ({ signal }) => ask(api.POST("/firewall/check", { body: { config, revision }, signal })),
    gcTime: 0,
    retry: false,
  });
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [errors, setErrors] = useState<{ password?: string; code?: string }>({});
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const [withCode, setWithCode] = useState(!!session?.totp);
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const id = useId();
  const wrong = (found: typeof errors) => {
    setErrors(found);
    focusFirstError(form.current);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !plan.data) return;
    const missing = {
      ...(!password && { password: t.login.emptyPassword }),
      ...(withCode && !code.trim() && { code: t.login.emptyCode }),
    };
    if (Object.keys(missing).length) return wrong(missing);
    setBusy(true);
    setErrors({});
    setFailure("");
    try {
      const body = { config, revision, password, ...(withCode && { code: code.trim() }) };
      client.setQueryData(firewallQuery.queryKey, await ask(api.PUT("/firewall", { body })));
      onStarted();
    } catch (why) {
      setBusy(false);
      if (isRefusal(why, "code_required")) {
        setWithCode(true);
        wrong({ code: t.login.emptyCode });
      } else if (isRefusal(why, "forbidden")) {
        const what = why instanceof ApiError && why.details.wrong === "code" ? "code" : "password";
        wrong(what === "code" ? { code: t.updates.codeRefused } : { password: t.account.wrong });
      } else {
        setFailure(errorText(why));
        client.invalidateQueries({ queryKey: firewallQuery.queryKey }); // it may have begun
      }
    }
  };
  return (
    <Dialog
      open
      onOpenChange={(open) => !open && onClose()}
      busy={busy}
      title={say.title}
      initialFocus={first}
      footer={
        <>
          <Button disabled={busy} onClick={onClose}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={!plan.data}>
            {say.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className="m-0">{say.body}</p>
        {failure && (
          <Notice tone="danger" announce title={say.failed}>
            <span className="break-words">{failure}</span>
          </Notice>
        )}
        {plan.isError ? (
          <Notice tone="danger" announce title={say.refused}>
            <span className="break-words">{errorText(plan.error)}</span>
          </Notice>
        ) : plan.data ? (
          <Consequences plan={plan.data} />
        ) : (
          <div role="status">
            <span className="text-muted">{say.checking}</span>
            <Skeleton lines={2} />
          </div>
        )}
        <input
          type="text"
          name="username"
          autoComplete="username"
          value={session?.actor.name ?? ""}
          readOnly
          hidden
        />
        <PasswordField
          label={t.login.password}
          hint={t.updates.identity}
          autoComplete="current-password"
          input={first}
          value={password}
          onValueChange={setPassword}
          error={errors.password}
        />
        {withCode && (
          <TextField
            {...oneTimeCode}
            inputMode="text"
            autoCapitalize="off"
            label={t.updates.code}
            value={code}
            onValueChange={setCode}
            error={errors.code}
          />
        )}
      </form>
    </Dialog>
  );
}
