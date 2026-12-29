import { useQuery } from "@tanstack/react-query";
import clsx from "clsx";
import type { ReactNode, RefObject } from "react";
import type { Entrypoint, Measure, Scaling } from "@/api/client";
import { entrypointsQuery, groupsQuery, instancesQuery, scalingQuery, settingsQuery } from "@/api/queries";
import {
  CheckboxField,
  FileField,
  PasswordField,
  SelectField,
  SliderField,
  TextAreaField,
  TextField,
} from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { formatNumber } from "@/lib/format";
import {
  asksPassword,
  type Balancing,
  type Capacity,
  crowded,
  flowOf,
  isPrivate,
  isProtected,
  isWeb,
  type Listen,
  listenOf,
  measures,
  moveTo,
  opens,
  usualPorts,
  type Wrong,
} from "./entrypoints";
import { HostField, useManaged } from "./HostField";
import { byName, isReachable } from "./instances";

// The parts of an entrypoint, for its creation and for its page.

type Part<T> = { value: T; edit: (change: Partial<T>) => void; wrong: Wrong };

const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

const Pair = ({ children, end }: { children: ReactNode; end?: boolean }) => (
  <div
    className={clsx(
      "grid grid-cols-[repeat(auto-fit,minmax(min(11rem,100%),1fr))] gap-4",
      end ? "items-end" : "items-start",
    )}
  >
    {children}
  </div>
);

/** The instances that can be behind an entrypoint. */
export function useTargets() {
  const { data } = useQuery(instancesQuery);
  return (data?.items ?? []).filter(
    (i) => i.ownership === "managed" && !i.origin && isReachable(i, data?.items),
  );
}

/** The capacity of a target. A VM has none: only containers have replicas. */
export function useScaling(name: string, enabled = true) {
  const { data } = useQuery(instancesQuery);
  const type = byName(data?.items, name)?.type;
  const { data: scaling } = useQuery({ ...scalingQuery(name), enabled: enabled && !!name && type === "ctr" });
  return { vm: type === "vm", scaling };
}

/** An instance to choose from, under the name that it has in its app. */
export type Choice = { name: string; label: string; port?: number };

/** `among`: the only instances to offer, instead of all of them. */
export function TargetFields({
  value,
  edit,
  wrong,
  first,
  among,
}: Part<Listen> & { first?: RefObject<HTMLElement | null>; among?: readonly Choice[] }) {
  const { t } = useI18n();
  const all = useTargets();
  const targets = among ? all.filter((i) => among.some((c) => c.name === i.name)) : all;
  return (
    <Pair>
      <SelectField
        ref={first}
        label={t.traffic.instance}
        error={wrong.target}
        hint={targets.length ? undefined : t.traffic.noInstance}
        options={[
          { value: "", label: t.traffic.chooseInstance, disabled: true },
          ...targets.map((i) => ({
            value: i.name,
            label:
              among?.find((c) => c.name === i.name)?.label ??
              (i.type === "vm" ? `${i.name} (${t.type.vm})` : i.name),
          })),
        ]}
        value={value.target}
        onValueChange={(target) => {
          // The port of another instance says nothing about this one.
          const ports = targets.find((i) => i.name === target)?.ports ?? [];
          const known = among?.find((c) => c.name === target)?.port;
          edit({ target, targetPort: String(known ?? (ports.length === 1 ? ports[0]?.container : "")) });
        }}
      />
      <TextField
        label={t.traffic.targetPort}
        hint={
          targets.find((i) => i.name === value.target)?.type === "vm"
            ? t.traffic.targetPortVM
            : t.traffic.targetPortHint
        }
        error={wrong.targetPort}
        mono
        inputMode="numeric"
        value={value.targetPort}
        onValueChange={(targetPort) => edit({ targetPort: targetPort.trim() })}
      />
    </Pair>
  );
}

/** For this server only, or for everybody. */
function AccessField({ value, edit, saved }: Omit<Part<Listen>, "wrong"> & { saved?: Entrypoint }) {
  const { t } = useI18n();
  const { data } = useQuery(entrypointsQuery);
  const accessOf = (e: { address?: string }) => (isPrivate(e) ? "private" : e.address ? "other" : "public");
  const access = accessOf(value);
  const before = saved && listenOf(saved);
  const words = t.traffic.access;
  return (
    <div className="flex flex-col gap-2">
      <SegmentedControl
        look="separate"
        label={words.title}
        value={access}
        onValueChange={(next) => {
          if (next === access) return;
          if (before && accessOf(before) === next) {
            const { protocol, address, host, dns, port, redirect } = before;
            const { locked, password, limited, allow } = before;
            edit({ protocol, address, host, dns, port, redirect, locked, password, limited, allow });
          } else if (next !== "other") {
            edit(moveTo(next, value, data?.items));
          }
        }}
        segments={[
          { value: "private", label: words.private },
          { value: "public", label: words.public },
          // Another address of the node, typed below or chosen with vfctl.
          ...(access === "other"
            ? [{ value: "other" as const, label: words.other(value.address) }]
            : before && accessOf(before) === "other"
              ? [{ value: "other" as const, label: words.other(before.address) }]
              : []),
        ]}
      />
      {opens(value, before) ? (
        <Notice tone="warning" title={words.warning}>
          {isProtected(value)
            ? t.traffic.protection.who(asksPassword(value), value.limited)
            : isWeb(value)
              ? words.warningWeb
              : words.warningTcp}
        </Notice>
      ) : (
        <p className="m-0 text-muted text-sm">
          {access === "private"
            ? before?.host && !isPrivate(before)
              ? words.leaves(before.host)
              : words.privateHint
            : access === "public" &&
              (isProtected(value)
                ? t.traffic.protection.who(asksPassword(value), value.limited)
                : words.publicHint)}
          {access === "private" && before && isProtected(before) && ` ${t.traffic.protection.leaves}`}
        </p>
      )}
    </div>
  );
}

export function ListenFields({ value, edit, wrong, saved }: Part<Listen> & { saved?: Entrypoint }) {
  const { t } = useI18n();
  const managed = useManaged(value.host);
  return (
    <>
      <AccessField value={value} edit={edit} saved={saved} />
      <SegmentedControl
        look="separate"
        label={t.traffic.protocol}
        value={value.protocol}
        onValueChange={(protocol) =>
          edit({
            protocol,
            // A port chosen on purpose stays.
            ...((value.port === usualPorts[value.protocol] || !value.port) && {
              port: usualPorts[protocol] || value.targetPort,
              redirect: protocol === "https" || value.redirect,
            }),
          })
        }
        segments={[
          { value: "https", label: "HTTPS" },
          { value: "http", label: "HTTP" },
          { value: "tcp", label: "TCP" },
          { value: "udp", label: "UDP" },
        ]}
      />
      <Pair>
        {isWeb(value) && (
          <HostField
            label={t.traffic.host}
            hint={value.protocol === "https" && value.certificate === "auto" ? undefined : t.traffic.hostHint}
            error={wrong.host}
            value={value.host}
            // What was said of the record of a name is not true of another domain.
            onValueChange={(host, moved) => edit({ host, ...(moved && { dns: undefined }) })}
          />
        )}
        <TextField
          label={t.traffic.port}
          error={wrong.port}
          mono
          inputMode="numeric"
          value={value.port}
          onValueChange={(typed) => {
            const port = typed.trim();
            const usual = (p: string) => p === usualPorts.https;
            // The redirect follows the port, unless it was chosen otherwise.
            edit({ port, ...(value.redirect === usual(value.port) && { redirect: usual(port) }) });
          }}
        />
        {(!isWeb(value) || value.address || saved?.address) && (
          <TextField
            {...plain}
            label={t.traffic.address}
            hint={t.traffic.addressHint}
            mono
            value={value.address}
            onValueChange={(address) => edit({ address: address.trim() })}
          />
        )}
      </Pair>
      {isWeb(value) && managed && (
        <CheckboxField
          label={t.subdomains.create}
          hint={t.subdomains.createHint}
          checked={value.dns ?? (saved?.host !== value.host || !!saved?.dns)}
          onCheckedChange={(dns) => edit({ dns })}
        />
      )}
      {value.protocol === "https" && value.port !== usualPorts.http && (
        <CheckboxField
          label={t.traffic.redirect}
          hint={t.traffic.redirectHint}
          checked={value.redirect}
          onCheckedChange={(redirect) => edit({ redirect })}
        />
      )}
    </>
  );
}

/** What visitors must have or give before the program gets anything. */
export function ProtectionFields({ value, edit, wrong, saved }: Part<Listen> & { saved?: Entrypoint }) {
  const { t } = useI18n();
  if (isPrivate(value)) return null;
  const words = t.traffic.protection;
  const kept = !!saved?.password;
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
      <legend className="p-0 pb-1 font-medium">{words.title}</legend>
      {saved?.preview ? (
        <p className="m-0 text-muted text-sm">{words.preview}</p>
      ) : (
        <CheckboxField
          label={words.password}
          hint={value.protocol === "https" ? words.passwordHint : words.httpsOnly}
          disabled={value.protocol !== "https"}
          checked={asksPassword(value)}
          onCheckedChange={(locked) => edit({ locked, password: "" })}
        />
      )}
      {asksPassword(value) && !saved?.preview && (
        <PasswordField
          label={kept ? words.newPassword : words.choose}
          hint={kept ? words.keepPassword : words.chooseHint}
          error={wrong.password}
          value={value.password}
          onValueChange={(password) => edit({ password })}
        />
      )}
      <CheckboxField
        label={words.addresses}
        hint={isWeb(value) ? words.addressesHint : words.addressesHintPort}
        checked={value.limited}
        onCheckedChange={(limited) => edit({ limited })}
      />
      {value.limited && (
        <TextAreaField
          label={words.allowed}
          hint={value.protocol === "udp" ? `${words.allowedHint} ${words.allowedHintUdp}` : words.allowedHint}
          error={wrong.allow}
          mono
          rows={3}
          placeholder={"203.0.113.7\n2001:db8:1::/64"}
          value={value.allow}
          onValueChange={(allow) => edit({ allow })}
        />
      )}
    </fieldset>
  );
}

/** Who may use it. Only an isolated group can be told apart from the others. */
export function VisitorFields({ value, edit }: Omit<Part<Listen>, "wrong">) {
  const { t } = useI18n();
  const { data } = useQuery(groupsQuery);
  const isolated = (data?.items ?? []).filter((g) => g.isolated).map((g) => g.name);
  const names = [...new Set([...isolated, ...value.from])].sort();
  if (!names.length) return null;
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
      <legend className="p-0 pb-1 font-medium">{t.traffic.from}</legend>
      <p className="m-0 text-muted text-sm">
        {value.from.length ? t.traffic.fromSome(value.from) : t.traffic.fromAll}
      </p>
      {names.map((name) => (
        <CheckboxField
          key={name}
          label={name}
          checked={value.from.includes(name)}
          onCheckedChange={(on) =>
            edit({ from: names.filter((n) => (n === name ? on : value.from.includes(n))) })
          }
        />
      ))}
    </fieldset>
  );
}

export function CertificateFiles({
  edit,
  wrong,
  own,
}: {
  edit: (change: { chain?: string; key?: string }) => void;
  wrong: Wrong;
  own?: boolean;
}) {
  const { t } = useI18n();
  return (
    <>
      <FileField
        label={t.traffic.chain}
        hint={own ? t.traffic.keepOwn : undefined}
        error={wrong.chain}
        accept=".pem,.crt,.cer"
        onRead={(chain) => edit({ chain })}
      />
      <FileField label={t.traffic.key} error={wrong.key} accept=".pem,.key" onRead={(key) => edit({ key })} />
    </>
  );
}

/** `own` when a certificate of the person is in place already. */
export function CertificateFields({ value, edit, wrong, own }: Part<Listen> & { own?: boolean }) {
  const { t } = useI18n();
  const { data } = useQuery(entrypointsQuery);
  const managed = useManaged(value.host);
  const authority = data?.authority || "Let's Encrypt";
  return (
    <>
      <SegmentedControl
        look="separate"
        label={t.traffic.source}
        value={value.certificate}
        onValueChange={(certificate) => edit({ certificate })}
        segments={[
          { value: "auto", label: t.traffic.sourceAuto },
          { value: "own", label: t.traffic.sourceOwn },
        ]}
      />
      {value.certificate === "auto" ? (
        <p className="m-0 text-muted text-sm">
          {managed ? t.subdomains.certificate(authority) : t.traffic.autoHint(authority)}
        </p>
      ) : (
        <CertificateFiles edit={edit} wrong={wrong} own={own} />
      )}
    </>
  );
}

type Spoken = { protocol: Entrypoint["protocol"] };

export function HealthFields({ value, edit, wrong, protocol }: Part<Balancing> & Spoken) {
  const { t } = useI18n();
  return (
    <>
      {protocol !== "tcp" && (
        <SegmentedControl
          look="separate"
          label={t.traffic.checkKind}
          value={value.check}
          onValueChange={(check) => edit({ check })}
          segments={
            protocol === "udp"
              ? [
                  { value: "udp", label: t.traffic.checkPackets },
                  { value: "tcp", label: t.traffic.checkBoth },
                ]
              : [
                  { value: "tcp", label: t.traffic.checkPort },
                  { value: "http", label: t.traffic.checkPage },
                ]
          }
        />
      )}
      {protocol === "udp" && (
        <p className="m-0 text-muted text-sm">
          {value.check === "udp" ? t.traffic.checkPacketsHint : t.traffic.checkBothHint}
        </p>
      )}
      <Pair>
        {value.check === "http" && (
          <TextField
            {...plain}
            label={t.traffic.path}
            hint={t.traffic.pathHint}
            error={wrong.path}
            mono
            value={value.path}
            onValueChange={(path) => edit({ path: path.trim() })}
          />
        )}
        <TextField
          label={t.traffic.frequency}
          error={wrong.every}
          inputMode="numeric"
          value={value.every}
          onValueChange={(every) => edit({ every: every.trim() })}
        />
      </Pair>
    </>
  );
}

export function BalancingFields({ value, edit, wrong, protocol }: Part<Balancing> & Spoken) {
  const { t } = useI18n();
  const algorithms: Entrypoint["algorithm"][] = ["least-conn", "round-robin", "weighted", "sticky"];
  return (
    <Pair>
      <SelectField
        label={t.traffic.algorithm}
        options={algorithms.map((a) => ({ value: a, label: t.traffic.algorithms[a] }))}
        value={value.algorithm}
        onValueChange={(algorithm) => edit({ algorithm })}
      />
      {value.algorithm === "weighted" && (
        <>
          <TextField
            label={t.traffic.originWeight}
            error={wrong.originWeight}
            inputMode="numeric"
            value={value.originWeight}
            onValueChange={(originWeight) => edit({ originWeight: originWeight.trim() })}
          />
          <TextField
            label={t.traffic.replicaWeight}
            error={wrong.replicaWeight}
            inputMode="numeric"
            value={value.replicaWeight}
            onValueChange={(replicaWeight) => edit({ replicaWeight: replicaWeight.trim() })}
          />
        </>
      )}
      <TextField
        label={isWeb({ protocol }) ? t.traffic.maxActive : flowOf(protocol, t).most}
        hint={t.traffic.maxActiveHint}
        error={wrong.maxActive}
        inputMode="numeric"
        value={value.maxActive}
        onValueChange={(maxActive) => edit({ maxActive: maxActive.trim() })}
      />
      {value.maxActive && (
        <SelectField
          label={t.traffic.beyond}
          options={[
            { value: "queue", label: t.traffic.queue },
            { value: "reject", label: t.traffic.reject },
          ]}
          value={value.over}
          onValueChange={(over) => edit({ over })}
        />
      )}
      {value.maxActive && value.over === "queue" && (
        <TextField
          label={t.traffic.queueLength}
          error={wrong.queue}
          inputMode="numeric"
          value={value.queue}
          onValueChange={(queue) => edit({ queue: queue.trim() })}
        />
      )}
    </Pair>
  );
}

/** The current value of a measure, with its unit. */
function useMeasured() {
  const { locale } = useI18n();
  return (m: Measure, value: number) => {
    const number = formatNumber(Number(value.toFixed(value < 10 ? 1 : 0)), locale);
    return (
      { conn: number, cpu: `${number} %`, mem: `${number} %`, lat: `${number} ms` }[m as "conn"] ??
      `${number} Mbit/s`
    );
  };
}

export function CapacityFields({
  value,
  edit,
  wrong,
  protocol,
  target,
  scaling,
  live,
}: Part<Capacity> & {
  protocol: Entrypoint["protocol"];
  target: string;
  scaling?: Scaling;
  /** The measures of now, next to their thresholds. */
  live?: boolean;
}) {
  const { t, locale } = useI18n();
  const measured = useMeasured();
  const web = isWeb({ protocol });
  const flow = flowOf(protocol, t);
  const auto = value.mode === "auto";
  const most = auto ? Number(value.max) : value.count;
  const number = (key: "min" | "max" | "for" | "down" | "downFor", label: string) => (
    <TextField
      label={label}
      error={wrong[key]}
      inputMode="numeric"
      value={value[key]}
      onValueChange={(next) => edit({ [key]: next.trim() })}
    />
  );
  const shared = scaling?.local_state ?? [];
  const { data: settings } = useQuery(settingsQuery);
  const full = crowded(scaling, most, settings?.alerts.connections_percent ?? 80);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start gap-x-8 gap-y-5">
        <div className="flex min-w-0 flex-1 basis-64 flex-col gap-4">
          <SegmentedControl
            look="separate"
            label={t.traffic.mode}
            value={value.mode}
            onValueChange={(mode) => edit({ mode })}
            segments={[
              { value: "fixed", label: t.traffic.fixed },
              { value: "auto", label: t.traffic.auto },
            ]}
          />
          {auto ? (
            <>
              <Pair>
                {number("min", t.traffic.min)}
                {number("max", t.traffic.max)}
              </Pair>
              <SelectField
                label={t.traffic.join}
                options={[
                  { value: "or", label: t.traffic.any },
                  { value: "and", label: t.traffic.every },
                ]}
                value={value.all ? "and" : "or"}
                onValueChange={(join) => edit({ all: join === "and" })}
              />
              {number("for", t.traffic.during)}
              <Pair end>
                {number("down", t.traffic.down)}
                {number("downFor", t.traffic.during)}
              </Pair>
              <p className="m-0 text-muted text-sm">{t.traffic.downHint}</p>
            </>
          ) : (
            <SliderField
              label={t.traffic.count}
              min={1}
              max={Math.max(8, value.count, scaling?.instances.length ?? 1)}
              value={value.count}
              onValueChange={(count) => edit({ count })}
              format={(n) => formatNumber(n, locale)}
            />
          )}
        </div>
        {auto && (
          <fieldset className="m-0 min-w-0 flex-2 basis-96 border-0 p-0">
            <legend className="p-0 font-medium">{t.traffic.loads}</legend>
            {measures.map((m) => {
              const { on, limit } = value.loads[m];
              const now = scaling?.measures.find((s) => s.measure === m)?.value;
              const over = on && now !== undefined && now > Number(limit.replace(",", "."));
              const name = m === "conn" && !web ? flow.open : t.traffic.load_names[m];
              // Between a request and its answer: a connection has neither.
              if (m === "lat" && !web && !on) return null;
              const set = (change: Partial<Capacity["loads"][Measure]>) =>
                edit({ loads: { ...value.loads, [m]: { ...value.loads[m], ...change } } });
              return (
                <div
                  key={m}
                  className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-line border-b py-2.25 last:border-b-0"
                >
                  <CheckboxField
                    className="flex-1 basis-44"
                    label={name}
                    checked={on}
                    onCheckedChange={(next) => set({ on: next })}
                  />
                  {live && (
                    <div className="min-w-0 flex-2 basis-32">
                      <div className={clsx("text-sm", over ? "text-warning" : "text-muted")}>
                        {now === undefined
                          ? t.traffic.notMeasured
                          : (over ? t.traffic.over : t.traffic.now)(measured(m, now))}
                      </div>
                      <div aria-hidden className="mt-0.75 h-1.5 overflow-hidden rounded-sm bg-track">
                        {now !== undefined && on && (
                          <span
                            className={clsx("block h-full", over ? "bg-gauge-warning" : "bg-gauge")}
                            style={{
                              width: `${Math.min(100, (now / Math.max(1, Number(limit.replace(",", ".")))) * 100)}%`,
                            }}
                          />
                        )}
                      </div>
                    </div>
                  )}
                  <TextField
                    className="w-52 flex-none"
                    quietLabel
                    label={t.traffic.threshold(name)}
                    unit={m === "conn" && !web ? flow.unit : t.traffic.units[m]}
                    error={wrong[`load.${m}`]}
                    disabled={!on}
                    inputMode="decimal"
                    value={limit}
                    onValueChange={(next) => set({ limit: next.trim() })}
                  />
                </div>
              );
            })}
            {wrong.loads && <p className="m-0 mt-2 text-danger text-sm">{wrong.loads}</p>}
          </fieldset>
        )}
      </div>
      {auto && value.loads.mem.on && <Notice tone="warning" title={t.traffic.memoryNote} />}
      {full.map((d) => (
        <Notice key={d.app} tone="warning" title={t.databases.crowded(d.app, d.would, d.limit)}>
          {d.pooled ? t.databases.pooled : t.databases.pool}
        </Notice>
      ))}
      {shared.length > 0 && most > 1 && (
        <Notice tone="warning" title={t.traffic.sharedState(target)}>
          <p className="m-0 break-words">{t.traffic.sharedStateHint(shared.join(", "))}</p>
          <CheckboxField
            className="mt-2.5"
            label={t.traffic.force}
            error={wrong.force}
            checked={value.force}
            onCheckedChange={(force) => edit({ force })}
          />
        </Notice>
      )}
    </div>
  );
}
