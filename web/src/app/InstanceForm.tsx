import { useQuery } from "@tanstack/react-query";
import { Plus, X } from "lucide-react";
import { type ReactNode, type RefObject, useEffect, useId, useRef, useState } from "react";
import type { Instance, InstanceType } from "@/api/client";
import {
  groupsQuery,
  imagesQuery,
  instancesQuery,
  loadQuery,
  networksQuery,
  nodeQuery,
  poolsQuery,
  volumesQuery,
} from "@/api/queries";
import { Button, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import {
  CheckboxField,
  PasswordField,
  SelectField,
  SliderField,
  TextAreaField,
  TextField,
} from "@/components/Field";
import { Fold, Folds } from "@/components/Fold";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { Tag } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { formatNumber, formatSize, writeSize } from "@/lib/format";
import {
  alone,
  type Draft,
  fullName,
  isAddress,
  moveTo,
  pickSecret,
  putInFile,
  type Restart,
  sizes,
  stops,
} from "./draft";
import { EnvInput } from "./EnvInput";
import { rowsOf } from "./envText";
import { isChanged, lacksAccess, sectionOf, summaryOf } from "./formSections";
import { GroupField } from "./GroupField";
import { ImageField } from "./ImageField";
import { shortName } from "./instances";
import { commonNetwork, exposure } from "./networks";
import { ScriptChoice } from "./ScriptChoice";
import { SecretScope, ValueOrSecret } from "./SecretChoice";
import {
  describe,
  optionsOf,
  runsDocker,
  type SectionId,
  type SettingKey,
  sections,
  settingsIn,
  settingValue,
  sharesNetwork,
  splitList,
  usesImage,
  usual,
  type Value,
} from "./settings";

export type Edit = (change: Partial<Draft>) => void;
type Part = {
  draft: Draft;
  edit: Edit;
  wrong: Record<string, string>;
  advanced: boolean;
  /** An instance that exists: what it had before the changes. */
  before?: Draft;
  /** What to know about its variables. */
  variablesNote?: string;
};

/** Where each section stands in the standard mode, which has two columns. */
const columns: Record<InstanceType, readonly SectionId[][]> = {
  vm: [
    ["identity", "system", "access"],
    ["resources", "disks", "network", "scripts"],
  ],
  ctr: [
    ["identity", "image", "execution", "variables"],
    ["resources", "network", "volumes"],
  ],
};

/** The settings of an instance, to create it and to change it. */
export function InstanceForm({
  first,
  without = [],
  ...part
}: Part & {
  first?: RefObject<HTMLInputElement | null>;
  /** The sections that make no sense there. */
  without?: readonly SectionId[];
}) {
  const { t, locale } = useI18n();
  const { draft, advanced, wrong, before } = part;
  const [opened, setOpened] = useState<ReadonlySet<SectionId>>(() => new Set(["identity"]));
  const shown = (id: SectionId) => {
    if (without.includes(id)) return false;
    if (id === "scripts") return !draft.changing && usesImage(draft);
    if (advanced && settingsIn(id, draft).length) return true;
    if (!draft.changing) return columns[draft.type].flat().includes(id);
    // What is only read at the creation is not here.
    return (
      id !== "system" && (id !== "access" || usesImage(draft)) && columns[draft.type].flat().includes(id)
    );
  };
  const content = (id: SectionId) => (
    <div className="flex flex-col gap-4 pt-1 pb-2">
      <SecretScope value={draft.group || "default"}>
        <Section id={id} first={first} {...part} />
      </SecretScope>
      {advanced && <AdvancedFields section={id} {...part} />}
    </div>
  );

  if (!advanced) {
    return (
      <div className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(22rem,100%),1fr))] items-start gap-5">
        {columns[draft.type].map((ids) => (
          <div key={ids[0]} className="flex min-w-0 flex-col gap-5">
            {ids.filter(shown).map((id) => (
              <Card key={id} title={t.config.sections[id]}>
                {content(id)}
              </Card>
            ))}
          </div>
        ))}
      </div>
    );
  }
  const all: readonly SectionId[] = sections[draft.type].filter(shown);
  const bad = new Set(Object.keys(wrong).map((field) => sectionOf(field, draft.type)));
  // A mistake is never behind a closed section. Once corrected, the section stays open.
  const hidden = all.filter((id) => bad.has(id) && !opened.has(id));
  if (hidden.length) setOpened(new Set([...opened, ...hidden]));
  const whole = all.every((id) => opened.has(id));
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <Button
        variant="quiet"
        size="sm"
        className="self-end"
        onClick={() => setOpened(new Set(whole ? [] : all))}
      >
        {whole ? t.config.closeAll : t.config.openAll}
      </Button>
      <Folds>
        {all.map((id) => {
          const mistaken = bad.has(id);
          const lacking = id === "access" && lacksAccess(draft);
          return (
            <Fold
              key={id}
              title={t.config.sections[id]}
              summary={summaryOf(id, draft, t, locale)}
              tone={lacking ? "warning" : undefined}
              mark={
                mistaken ? (
                  <Tag tone="danger">{t.config.toFix}</Tag>
                ) : (
                  isChanged(id, draft, before) && <Tag tone="info">{t.config.isChanged}</Tag>
                )
              }
              open={opened.has(id)}
              onOpenChange={(open) =>
                setOpened(new Set(open ? [...opened, id] : [...opened].filter((o) => o !== id)))
              }
            >
              {content(id)}
            </Fold>
          );
        })}
      </Folds>
    </div>
  );
}

/** What a section holds in both modes. */
function Section({ id, ...part }: Part & { id: SectionId; first?: RefObject<HTMLInputElement | null> }) {
  switch (id) {
    case "identity":
      return <Identity {...part} />;
    case "system":
    case "image":
      return <System {...part} />;
    case "resources":
      return <Resources {...part} />;
    case "disks":
      return <Disks {...part} />;
    case "network":
      return <NetworkSection {...part} />;
    case "access":
      return <Access {...part} />;
    case "scripts":
      return <ScriptChoice {...part} />;
    case "volumes":
      return <Volumes {...part} />;
    case "variables":
      return <Variables {...part} />;
    case "execution":
      return <Execution {...part} />;
    default:
      return null;
  }
}

/** A row of short fields, as many as fit. */
const Fields = ({ children }: { children: ReactNode }) => (
  <div className="grid grid-cols-[repeat(auto-fit,minmax(min(14rem,100%),1fr))] items-start gap-4">
    {children}
  </div>
);

const wide = new Set<SettingKey>([
  "tags",
  "description",
  "cloud_config",
  "command",
  "entrypoint",
  "health_command",
  "share_network",
  "after",
]);

function AdvancedFields({ section, draft, edit, wrong }: Part & { section: SectionId }) {
  const keys = settingsIn(section, draft);
  const switches = keys.filter((key) => describe(key).kind === "switch");
  const others = keys.filter((key) => describe(key).kind !== "switch");
  const set = (key: SettingKey) => (value: Value) => {
    const settings = { ...draft.settings, [key]: value };
    // The usual value may depend on the other choices.
    if (value === usual(key, draft) && !draft.changing) delete settings[key];
    edit({ settings });
  };
  return (
    <>
      {others.length > 0 && (
        <Fields>
          {others.map((key) => (
            <SettingField
              key={key}
              name={key}
              draft={draft}
              error={wrong[key]}
              onValueChange={set(key)}
              className={wide.has(key) ? "col-span-full" : undefined}
            />
          ))}
        </Fields>
      )}
      {switches.length > 0 && (
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(18rem,100%),1fr))] gap-x-4 gap-y-2.5">
          {switches.map((key) => (
            <SettingField key={key} name={key} draft={draft} onValueChange={set(key)} />
          ))}
        </div>
      )}
      {section === "system" && settingValue("os", draft) === "windows" && !draft.changing && (
        <p className="m-0 text-muted text-sm">
          <WindowsHint />
        </p>
      )}
    </>
  );
}

function WindowsHint() {
  return useI18n().t.config.windows;
}

function SettingField({
  name,
  draft,
  error,
  onValueChange,
  className,
}: {
  name: SettingKey;
  draft: Draft;
  error?: string;
  onValueChange: (value: Value) => void;
  className?: string;
}) {
  const { t } = useI18n();
  const { data: instances } = useQuery(instancesQuery);
  const { kind } = describe(name);
  const text = t.config.fields[name];
  const value = settingValue(name, draft);
  const hint = name === "firewall" && !draft.changing ? t.config.firewallHint : text.hint;
  const common = { label: text.label, hint, error, className };
  if (kind === "switch") {
    return <CheckboxField {...common} checked={value === true} onCheckedChange={onValueChange} />;
  }
  const typed = String(value);
  // A line does not keep the line breaks of a script.
  switch (kind === "words" && typed.includes("\n") ? "area" : kind) {
    case "choice":
      return (
        <SelectField
          {...common}
          options={optionsOf(name, draft).map((option) => ({
            value: option,
            label: text.options?.[option] ?? option,
          }))}
          value={typed}
          onValueChange={onValueChange}
        />
      );
    case "container": {
      const names = (instances?.items ?? [])
        .filter(
          (i) => i.type === "ctr" && !i.origin && i.name !== draft.name && (i.parent ?? "") === draft.parent,
        )
        .map((i) => shortName(i));
      if (typed && !names.includes(typed)) names.push(typed);
      return (
        <SelectField
          {...common}
          hint={typed ? t.config.sharing(typed) : text.hint}
          options={[
            { value: "", label: t.config.noContainer },
            ...names.map((n) => ({ value: n, label: n })),
          ]}
          value={typed}
          onValueChange={onValueChange}
        />
      );
    }
    case "instances":
      return <First {...common} draft={draft} names={splitList(typed)} onChange={onValueChange} />;
    case "area":
      return <TextAreaField {...common} mono rows={6} value={typed} onValueChange={onValueChange} />;
    default:
      return (
        <TextField
          {...common}
          mono={name !== "description" && name !== "tags" && kind !== "number" && kind !== "size"}
          inputMode={kind === "number" ? "numeric" : undefined}
          autoComplete="off"
          autoCapitalize={name === "description" ? undefined : "off"}
          spellCheck={name === "description"}
          value={typed}
          onValueChange={onValueChange}
        />
      );
  }
}

/** The instances that start before this one. */
function First({
  names,
  draft,
  onChange,
  ...common
}: {
  label: string;
  hint?: string;
  error?: string;
  className?: string;
  names: readonly string[];
  draft: Draft;
  onChange: (names: string) => void;
}) {
  const { t } = useI18n();
  const { data } = useQuery(instancesQuery);
  const own = fullName(draft);
  // Those of its group come first: they are what it waits for, most of the time.
  const far = (i: Instance) => Number(i.group !== (draft.group || "default"));
  const others = (data?.items ?? [])
    .filter((i) => i.ownership === "managed" && !i.origin && i.name !== own && !names.includes(i.name))
    .filter((i) => (i.parent ?? "") === draft.parent)
    .sort((a, b) => far(a) - far(b) || a.name.localeCompare(b.name));
  return (
    <div className={common.className}>
      <SelectField
        {...common}
        className={undefined}
        options={[
          { value: "", label: others.length || names.length ? t.config.addAfter : t.config.none },
          ...others.map((i) => ({ value: i.name, label: far(i) ? `${i.name} (${i.group})` : i.name })),
        ]}
        value=""
        onValueChange={(name) => name && onChange([...names, name].join(", "))}
      />
      {names.length > 0 && (
        <ul className="m-0 mt-2 flex list-none flex-wrap gap-2 p-0">
          {names.map((name) => (
            <li
              key={name}
              className="flex min-w-0 items-center gap-1 rounded-md border border-line py-0.5 pr-0.5 pl-2.5"
            >
              <span className="min-w-0 break-all font-mono text-sm">{name}</span>
              <IconButton
                size="sm"
                label={t.config.removeAfter(name)}
                onClick={() => onChange(names.filter((n) => n !== name).join(", "))}
              >
                <X aria-hidden size={14} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Identity({ draft, edit, wrong, first }: Part & { first?: RefObject<HTMLInputElement | null> }) {
  const { t } = useI18n();
  return (
    <>
      {!draft.changing && <Place draft={draft} edit={edit} />}
      {!draft.changing && (
        <TextField
          ref={first}
          label={t.create.name}
          hint={draft.parent ? t.inside.nameHint(draft.parent) : t.create.nameHint}
          error={wrong.name}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={draft.name}
          onValueChange={(name) => edit({ name })}
        />
      )}
      <GroupField
        first={draft.changing ? first : undefined}
        label={t.create.group}
        error={wrong.group}
        value={draft.group}
        onValueChange={(group) => edit({ group })}
      />
    </>
  );
}

/** On the node, or in an instance that runs others. */
function Place({ draft, edit }: Pick<Part, "draft" | "edit">) {
  const { t } = useI18n();
  const { data: node } = useQuery(nodeQuery);
  const { data: instances } = useQuery(instancesQuery);
  const parents = (instances?.items ?? []).filter(
    (i) => (i.inside?.includes(draft.type) && i.state === "running") || i.name === draft.parent,
  );
  if (!parents.length) return null;
  return (
    <SelectField
      label={t.inside.place}
      options={[
        { value: "", label: t.inside.onNode(node?.name ?? "") },
        ...parents.map((p) => ({ value: p.name, label: t.inside.in(p.name) })),
      ]}
      value={draft.parent}
      onValueChange={(name) => edit(moveTo(name, parents.find((p) => p.name === name)?.group))}
    />
  );
}

function System({ draft, edit, wrong }: Part) {
  const { t } = useI18n();
  const source = draft.type === "vm" ? settingValue("source", draft) : "image";
  if (draft.type === "vm" && draft.changing) return null;
  if (source === "network") return <p className="m-0">{t.config.noImage}</p>;
  return (
    <>
      {source === "image" ? (
        <ImageField
          type={draft.type}
          value={draft.image}
          onValueChange={(image) => edit({ image })}
          error={wrong.image}
          hint={runsDocker(draft) ? t.config.dockerImage : undefined}
        />
      ) : (
        <VolumeField
          iso={source === "iso"}
          elsewhere={!!draft.parent}
          value={draft.image}
          error={wrong.image}
          edit={edit}
        />
      )}
      {draft.type === "vm" && source !== "disk" && isAddress(draft.image) && !draft.image.includes("#") && (
        <TextField
          label={t.create.sum}
          hint={t.create.sumHint}
          error={wrong.sum}
          optional={/^https:/i.test(draft.image)}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={draft.sum}
          onValueChange={(sum) => edit({ sum })}
        />
      )}
    </>
  );
}

/** What libvirt already has: an ISO, or a disk. */
function VolumeField({
  iso,
  elsewhere,
  value,
  error,
  edit,
}: {
  iso: boolean;
  /** In a VM, whose pools are not the ones of the node. */
  elsewhere: boolean;
  value: string;
  error?: string;
  edit: Edit;
}) {
  const { t } = useI18n();
  const { data } = useQuery(volumesQuery);
  const list = useId();
  const names = (data?.items ?? [])
    .filter((v) => !elsewhere && v.pool && v.kind === (iso ? "iso" : "disk"))
    .map((v) => `${v.pool}/${v.name}`);
  return (
    <>
      <TextField
        label={iso ? t.config.isoName : t.config.diskName}
        hint={iso ? undefined : t.config.diskHint}
        error={error}
        mono
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        list={list}
        value={value}
        onValueChange={(image) => edit({ image })}
      />
      <datalist id={list}>
        {names.map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
    </>
  );
}

/** A slider that stops at usual values only. */
function Stops({
  label,
  values: usualValues,
  value,
  onValueChange,
  format,
}: {
  label: string;
  values: number[];
  value: number;
  onValueChange: (value: number) => void;
  format: (value: number) => string;
}) {
  // An instance may have been given any other value.
  const values = usualValues.includes(value) ? usualValues : [...usualValues, value].sort((a, b) => a - b);
  return (
    <SliderField
      label={label}
      min={0}
      max={values.length - 1}
      value={values.indexOf(value)}
      onValueChange={(stop) => onValueChange(values[stop] ?? value)}
      format={(stop) => format(values[stop] ?? value)}
    />
  );
}

const presets = Object.keys(sizes) as (keyof typeof sizes)[];

function Resources({ draft, edit }: Part) {
  const { t, locale } = useI18n();
  const limits = stops[draft.type];
  const preset = presets.find((name) => {
    const size = sizes[name];
    return size.vcpu === draft.vcpu && size.memory === draft.memory && size.disk === draft.disk;
  });
  return (
    <>
      {draft.type === "vm" && !draft.changing && (
        <SegmentedControl
          label={t.config.size}
          segments={presets.map((name) => ({ value: name, label: name }))}
          value={preset ?? ("" as keyof typeof sizes)}
          onValueChange={(name) => edit(sizes[name])}
        />
      )}
      <Stops
        label={t.create.cpu}
        values={limits.vcpu}
        value={draft.vcpu}
        onValueChange={(vcpu) => edit({ vcpu })}
        format={(n) => (n ? t.create.cores(formatNumber(n, locale)) : t.create.noLimit)}
      />
      <Stops
        label={t.create.memory}
        values={limits.memory}
        value={draft.memory}
        onValueChange={(memory) => edit({ memory })}
        format={(n) => (n ? formatSize(n, locale) : t.create.noLimit)}
      />
    </>
  );
}

/** Where the pools have their files, and the space left there. */
export function usePools() {
  const { data } = useQuery(loadQuery);
  return (data?.storage ?? []).flatMap((s) =>
    s.uses
      .filter((u) => u.engine === "libvirt" && u.name)
      .map((u) => ({ name: u.name, used: s.used, capacity: s.capacity })),
  );
}

/** The pool that serves when none is chosen. It has the name of the machine, and is made with the first VM. */
export function useUsualPool() {
  const { data } = useQuery(poolsQuery);
  return data?.items.find((p) => p.default)?.name ?? "";
}

function PoolField({
  value,
  disabled,
  onValueChange,
}: {
  value: string;
  disabled?: boolean;
  onValueChange: (pool: string) => void;
}) {
  const { t, locale } = useI18n();
  const pools = usePools();
  const usualPool = useUsualPool();
  const free = (p: { used: number; capacity: number }) => formatSize(p.capacity - p.used, locale);
  const names = pools.filter((p) => p.name !== usualPool).map((p) => p.name);
  const known = pools.find((p) => p.name === usualPool);
  if (value && !names.includes(value) && value !== usualPool) names.push(value);
  return (
    <SelectField
      label={t.config.pool}
      disabled={disabled}
      options={[
        { value: "", label: known ? t.config.freeIn(usualPool, free(known)) : t.config.usualPool },
        ...names.map((name) => {
          const pool = pools.find((p) => p.name === name);
          return { value: name, label: pool ? t.config.freeIn(name, free(pool)) : name };
        }),
      ]}
      value={value === usualPool ? "" : value}
      onValueChange={onValueChange}
    />
  );
}

function Disks({ draft, edit, wrong, advanced, before }: Part) {
  const { t, locale } = useI18n();
  const smallest = before?.disk ?? 0;
  const existing = !draft.changing && settingValue("source", draft) === "disk";
  return (
    <>
      {!existing && draft.disk > 0 && (
        <Stops
          label={t.create.disk}
          // A disk cannot shrink.
          values={stops.disk.filter((n) => n >= smallest)}
          value={draft.disk}
          onValueChange={(disk) => edit({ disk })}
          format={(n) => formatSize(n, locale)}
        />
      )}
      {!draft.changing && !draft.parent && (
        <PoolField value={draft.pool} onValueChange={(pool) => edit({ pool })} />
      )}
      {advanced && (
        <Rows
          rows={draft.disks}
          onChange={(disks) => edit({ disks })}
          empty={{ name: "", size: writeSize(50 * 1024 ** 3), pool: "" }}
          name={(n) => draft.disks[n - 1]?.name || t.config.extraDisk(n + 1)}
          add={t.config.addDisk}
          hint={draft.changing ? `${t.config.disksHint} ${t.config.detached}` : t.config.disksHint}
        >
          {(d, set) => (
            <>
              <TextField
                label={d.name || t.config.diskSize}
                hint={t.config.diskSizeHint}
                error={wrong[`disk.${d.id}.size`]}
                value={d.size}
                onValueChange={(size) => set({ size })}
              />
              {!draft.parent && (
                <PoolField value={d.pool} disabled={!!d.name} onValueChange={(pool) => set({ pool })} />
              )}
            </>
          )}
        </Rows>
      )}
    </>
  );
}

export function useNetworks(type: InstanceType, elsewhere: boolean) {
  const { t } = useI18n();
  const { data } = useQuery(networksQuery);
  const engine = type === "vm" ? "libvirt" : "docker";
  return [
    { value: "", label: t.create.defaultNetwork },
    ...(data?.items ?? [])
      .filter((n) => !elsewhere && n.engine === engine && !n.default)
      .map((n) => ({
        value: n.name,
        label: [n.name, n.kind && t.networks.shortKinds[n.kind], ...(n.subnets ?? [])]
          .filter(Boolean)
          .join(", "),
      })),
  ];
}

/** Keeps a value that is no longer offered. */
export const withValue = (
  options: { value: string; label: string }[],
  value: string,
  show = (text: string) => text,
) => (options.some((o) => o.value === value) ? options : [...options, { value, label: show(value) }]);

function NetworkSection({ draft, edit, wrong, advanced }: Part) {
  const { t } = useI18n();
  const all = useNetworks(draft.type, !!draft.parent);
  const { data: groups } = useQuery(groupsQuery);
  const group = draft.parent ? undefined : groups?.items.find((g) => g.name === (draft.group || "default"));
  const usual = draft.type === "vm" ? group?.vm_network : group?.container_network;
  const own = new Set(groups?.items.flatMap((g) => g.networks.map((n) => n.name)));
  const vm = draft.type === "vm";
  const isUsual = !vm && !draft.parent && !usual && !draft.changing;
  const unnamed = () => {
    if (group?.isolated) return t.groups.ownNetwork;
    if (usual && !draft.changing) return t.groups.networkOfGroup(usual);
    if (vm || draft.parent) return t.create.defaultNetwork;
    return draft.changing ? t.create.dockerNetwork : t.create.commonNetwork;
  };
  const networks = [
    { value: "", label: unnamed() }, // what the group decides when nothing is chosen
    ...(group?.isolated
      ? []
      : all.filter((n) => n.value && !own.has(n.value) && !(isUsual && n.value === commonNetwork))),
  ];
  // A container is on a network only once.
  const taken = [draft.network, ...draft.nics.map((n) => n.network)];
  const free = networks.filter((n) => n.value && !alone(n.value) && !taken.includes(n.value));
  if (sharesNetwork(draft)) {
    // The choice itself is in the advanced mode.
    return advanced ? null : (
      <p className="m-0">{t.config.sharing(String(settingValue("share_network", draft)))}</p>
    );
  }
  return (
    <>
      <SelectField
        label={t.create.networkName}
        options={withValue(networks, draft.network)}
        value={draft.network}
        onValueChange={(network) => edit({ network })}
      />
      {vm && !draft.parent && <Exposed draft={draft} edit={edit} wrong={wrong} advanced={advanced} />}
      {vm && advanced && (
        <Rows
          rows={draft.nics}
          onChange={(nics) => edit({ nics })}
          empty={{ network: "default" }}
          name={(n) => t.config.nic(n + 1)}
          add={t.config.addNic}
        >
          {(nic, set) => (
            <SelectField
              label={t.config.nicNetwork}
              options={withValue(
                networks.map((n) => ({ ...n, value: n.value || "default" })),
                nic.network,
              )}
              value={nic.network}
              onValueChange={(network) => set({ network })}
            />
          )}
        </Rows>
      )}
      {!vm && advanced && !alone(draft.network) && (free.length > 0 || draft.nics.length > 0) && (
        <Rows
          title={t.config.otherNetworks}
          rows={draft.nics}
          onChange={(nics) => edit({ nics })}
          empty={{ network: free[0]?.value ?? "" }}
          name={t.config.otherNetwork}
          add={free.length > 0 && t.config.addNetwork}
          hint={t.config.otherNetworksHint}
        >
          {(nic, set) => (
            <SelectField
              label={t.config.networkName}
              options={withValue(
                networks.filter((n) => n.value === nic.network || free.includes(n)),
                nic.network,
              )}
              value={nic.network}
              onValueChange={(network) => set({ network })}
            />
          )}
        </Rows>
      )}
      {(!vm || (advanced && !draft.parent)) && (
        <Rows
          title={t.create.ports}
          rows={draft.ports}
          onChange={(ports) => edit({ ports })}
          empty={{ host: "", container: "", ip: "", protocol: "tcp" }}
          name={t.create.port}
          add={t.create.addPort}
        >
          {(p, set) => (
            <>
              <TextField
                label={t.create.hostPort}
                error={wrong[`port.${p.id}.host`]}
                inputMode="numeric"
                value={p.host}
                onValueChange={(host) => set({ host: host.trim() })}
              />
              <TextField
                label={vm ? t.config.vmPort : t.create.containerPort}
                error={wrong[`port.${p.id}.container`]}
                inputMode="numeric"
                value={p.container}
                onValueChange={(container) => set({ container: container.trim() })}
              />
              {advanced && (
                <TextField
                  label={t.create.ip}
                  hint={t.create.ipHint}
                  mono
                  value={p.ip}
                  onValueChange={(ip) => set({ ip: ip.trim() })}
                />
              )}
              {advanced && !vm && (
                <SelectField
                  label={t.create.protocol}
                  options={[
                    { value: "tcp", label: "TCP" },
                    { value: "udp", label: "UDP" },
                  ]}
                  value={p.protocol}
                  onValueChange={(protocol) => set({ protocol })}
                />
              )}
            </>
          )}
        </Rows>
      )}
    </>
  );
}

/** What others than the node reach of a VM, where they do. */
function Exposed({ draft, edit, wrong, advanced }: Part) {
  const { t } = useI18n();
  const { data } = useQuery(networksQuery);
  const names = [draft.network, ...draft.nics.map((n) => n.network)];
  const how = exposure(names, String(settingValue("firewall", draft)), data?.items ?? [], data?.cards ?? []);
  if (!how) return null;
  const x = t.config.exposed[how];
  return (
    <>
      <Notice tone={how === "closed" ? "info" : "warning"} title={x.title}>
        {x.text}
      </Notice>
      {how === "closed" && !advanced && (
        <SettingField
          name="open"
          draft={draft}
          error={wrong.open}
          onValueChange={(open) => edit({ settings: { ...draft.settings, open } })}
        />
      )}
    </>
  );
}

function Access({ draft, edit, wrong }: Part) {
  const { t } = useI18n();
  const { data: catalog } = useQuery(imagesQuery("vm", ""));
  if (!usesImage(draft)) return <Notice title={t.config.noCloudInit} />;
  const account = catalog?.items.find((i) => i.name === draft.image.replace(/@.*/, ""))?.user;
  if (draft.changing && draft.agent !== "ready") {
    return <Notice title={t.config.noAccess}>{t.config.whyNoAccess[draft.agent ?? "off"]}</Notice>;
  }
  return (
    <>
      {!draft.changing && (
        <TextField
          label={t.create.user}
          hint={t.create.userHint(account)}
          error={wrong.user}
          optional
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={draft.user}
          onValueChange={(user) => edit({ user })}
        />
      )}
      <PasswordField
        label={draft.changing ? t.config.newPassword(draft.user || account) : t.create.password}
        hint={draft.changing ? t.config.newPasswordHint : t.create.passwordHint}
        error={wrong.password}
        optional={!draft.changing}
        value={draft.password}
        onValueChange={(password) => edit({ password })}
      />
      <TextAreaField
        label={t.create.keys}
        hint={draft.changing ? t.config.changeKeysHint : t.create.keysHint}
        error={wrong.keys}
        mono
        rows={4}
        value={draft.keys}
        onValueChange={(keys) => edit({ keys })}
      />
    </>
  );
}

function Volumes({ draft, edit, wrong, advanced }: Part) {
  const { t } = useI18n();
  const { data } = useQuery(volumesQuery);
  const known = useId();
  return (
    <>
      <datalist id={known}>
        {(data?.items ?? [])
          .filter((v) => v.engine === "docker" && v.ownership === "managed" && !v.made_for)
          .map((v) => (
            <option key={v.name} value={v.name} />
          ))}
      </datalist>
      <Rows
        rows={draft.volumes}
        onChange={(volumes) => edit({ volumes })}
        empty={{ source: "", target: "", readOnly: false }}
        name={t.create.volume}
        add={t.create.addVolume}
      >
        {(v, set) => (
          <>
            <TextField
              label={t.create.source}
              error={wrong[`volume.${v.id}.source`]}
              mono
              list={known}
              hint={v.from && t.image.from(v.from)}
              value={v.source}
              onValueChange={(source) => set({ source: source.trim() })}
            />
            <TextField
              label={t.create.target}
              error={wrong[`volume.${v.id}.target`]}
              mono
              value={v.target}
              onValueChange={(target) => set({ target: target.trim() })}
            />
            {advanced && (
              <CheckboxField
                label={t.create.readOnly}
                checked={v.readOnly}
                onCheckedChange={(readOnly) => set({ readOnly })}
              />
            )}
          </>
        )}
      </Rows>
    </>
  );
}

function Variables({ draft, edit, wrong, variablesNote }: Part) {
  const { t } = useI18n();
  const hint = draft.env.some((e) => e.from) ? t.image.check : undefined;
  return (
    <EnvInput
      label={t.config.sections.variables}
      text={draft.envText}
      groups={[{ prefix: "env", rows: draft.env }]}
      wrong={wrong}
      note={hint && <p className="m-0 text-muted text-sm">{hint}</p>}
      onChange={(envText, entries) =>
        edit({
          envText,
          ...(entries && {
            env: rowsOf(entries, draft.env, ({ name, value }, id) => ({ id, name, value })),
          }),
        })
      }
    >
      {variablesNote && <p className="m-0 text-muted text-sm">{variablesNote}</p>}
      <Rows
        rows={draft.env}
        onChange={(env) => edit({ env })}
        empty={{ name: "", value: "" }}
        name={t.create.variable}
        add={t.create.addVariable}
        hint={hint}
      >
        {(e, set) => (
          <div className="col-span-full flex min-w-0 flex-col gap-3">
            <div className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(9rem,100%),1fr))] gap-3">
              {e.file === undefined ? (
                <TextField
                  label={t.create.variableName}
                  error={wrong[`env.${e.id}.name`]}
                  mono
                  hint={e.from && t.image.from(e.from)}
                  value={e.name}
                  onValueChange={(name) => set({ name: name.trim() })}
                />
              ) : (
                <TextField
                  label={t.secrets.path}
                  error={wrong[`env.${e.id}.name`]}
                  mono
                  spellCheck={false}
                  value={e.file}
                  onValueChange={(file) => set({ file: file.trim() })}
                />
              )}
              <ValueOrSecret
                variable={e.name}
                shared={e.shared}
                error={wrong[`env.${e.id}.value`]}
                onChange={(shared) => set(pickSecret(e, shared))}
              >
                {e.secret ? (
                  <PasswordField
                    label={t.create.variableValue}
                    hint={t.image.secret}
                    value={e.value}
                    onValueChange={(value) => set({ value })}
                  />
                ) : (
                  <TextField
                    label={t.create.variableValue}
                    mono
                    value={e.value}
                    onValueChange={(value) => set({ value })}
                  />
                )}
              </ValueOrSecret>
            </div>
            {e.shared !== undefined && (
              <CheckboxField
                label={t.secrets.inFile}
                hint={e.file === undefined ? t.secrets.inFileHint : t.secrets.inFileUse(e.file)}
                checked={e.file !== undefined}
                onCheckedChange={(on) => set(putInFile(e, on))}
              />
            )}
          </div>
        )}
      </Rows>
    </EnvInput>
  );
}

function Execution({ draft, edit }: Part) {
  const { t } = useI18n();
  const policies: Restart[] = ["unless-stopped", "always", "on-failure", "no"];
  return (
    <SelectField
      label={t.create.restart}
      options={policies.map((value) => ({ value, label: t.detail.restartPolicy[value] ?? value }))}
      value={draft.restart}
      onValueChange={(restart) => edit({ restart })}
    />
  );
}

/** A list of small groups of fields, which grows on demand. */
export function Rows<Row extends { id: number }>({
  title,
  rows,
  onChange,
  empty,
  name,
  add,
  hint,
  children,
}: {
  title?: string;
  rows: Row[];
  onChange: (rows: Row[]) => void;
  empty: Omit<Row, "id">;
  name: (n: number) => string;
  add: string | false; // false when there is nothing left to add
  hint?: string;
  children: (row: Row, set: (change: Partial<Row>) => void) => ReactNode;
}) {
  const { t } = useI18n();
  const box = useRef<HTMLDivElement>(null);
  const [added, setAdded] = useState(0);
  // The keyboard goes on in the new line.
  useEffect(() => {
    if (added) box.current?.querySelector<HTMLElement>("fieldset:last-of-type :is(input,button)")?.focus();
  }, [added]);

  return (
    <div ref={box} className="flex flex-col gap-3">
      {title && <div className="font-medium">{title}</div>}
      {rows.map((row, n) => (
        <fieldset key={row.id} className="m-0 flex min-w-0 items-start gap-1 border-0 p-0">
          <legend className="sr-only">{name(n + 1)}</legend>
          <div className="grid min-w-0 flex-1 grid-cols-[repeat(auto-fit,minmax(min(9rem,100%),1fr))] gap-3">
            {children(row, (change) => onChange(rows.map((r) => (r === row ? { ...r, ...change } : r))))}
          </div>
          <IconButton
            className="mt-7"
            label={`${t.create.remove} ${name(n + 1).toLowerCase()}`}
            onClick={() => {
              onChange(rows.filter((r) => r !== row));
              box.current?.querySelector<HTMLElement>("[data-add]")?.focus();
            }}
          >
            <X aria-hidden size={16} />
          </IconButton>
        </fieldset>
      ))}
      {add && (
        <Button
          data-add
          size="sm"
          className="self-start"
          icon={<Plus aria-hidden size={16} />}
          onClick={() => {
            onChange([...rows, { ...empty, id: Math.max(0, ...rows.map((r) => r.id)) + 1 } as Row]);
            setAdded((n) => n + 1);
          }}
        >
          {add}
        </Button>
      )}
      {hint && <p className="m-0 text-muted text-sm">{hint}</p>}
    </div>
  );
}
