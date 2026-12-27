import { useQuery } from "@tanstack/react-query";
import clsx from "clsx";
import type { ReactNode, RefObject } from "react";
import type { Entrypoint, Measure, Scaling } from "@/api/client";
import { entrypointsQuery, groupsQuery, instancesQuery, scalingQuery } from "@/api/queries";
import { CheckboxField, FileField, SelectField, SliderField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { formatNumber } from "@/lib/format";
import { type Balancing, type Capacity, type Listen, measures, usualPorts, type Wrong } from "./entrypoints";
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

export function TargetFields({
  value,
  edit,
  wrong,
  first,
}: Part<Listen> & { first?: RefObject<HTMLElement | null> }) {
  const { t } = useI18n();
  const targets = useTargets();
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
            label: i.type === "vm" ? `${i.name} (${t.type.vm})` : i.name,
          })),
        ]}
        value={value.target}
        onValueChange={(target) => {
          // The port of another instance says nothing about this one.
          const ports = targets.find((i) => i.name === target)?.ports ?? [];
          edit({ target, targetPort: ports.length === 1 ? String(ports[0]?.container) : "" });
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

export function ListenFields({ value, edit, wrong, saved }: Part<Listen> & { saved?: Entrypoint }) {
  const { t } = useI18n();
  const managed = useManaged(value.host);
  return (
    <>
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
        ]}
      />
      <Pair>
        {value.protocol !== "tcp" && (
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
      </Pair>
      {value.protocol !== "tcp" && managed && (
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

export function HealthFields({ value, edit, wrong, web }: Part<Balancing> & { web: boolean }) {
  const { t } = useI18n();
  return (
    <>
      {web && (
        <SegmentedControl
          look="separate"
          label={t.traffic.checkKind}
          value={value.check}
          onValueChange={(check) => edit({ check })}
          segments={[
            { value: "tcp", label: t.traffic.checkPort },
            { value: "http", label: t.traffic.checkPage },
          ]}
        />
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

export function BalancingFields({ value, edit, wrong, web }: Part<Balancing> & { web: boolean }) {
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
        label={web ? t.traffic.maxActive : t.traffic.maxOpen}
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
  web,
  target,
  scaling,
  live,
}: Part<Capacity> & {
  web: boolean;
  target: string;
  scaling?: Scaling;
  /** The measures of now, next to their thresholds. */
  live?: boolean;
}) {
  const { t, locale } = useI18n();
  const measured = useMeasured();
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
              const name = m === "conn" && !web ? t.traffic.open : t.traffic.load_names[m];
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
                    unit={m === "conn" && !web ? t.traffic.openUnit : t.traffic.units[m]}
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
