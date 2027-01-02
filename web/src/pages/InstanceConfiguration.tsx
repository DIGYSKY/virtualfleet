import { Eye, EyeOff } from "lucide-react";
import { type ReactNode, useState } from "react";
import type { InstanceDetail, InstanceType } from "@/api/client";
import { draftOf } from "@/app/draft";
import {
  describe,
  givenValue,
  type InstanceSettings,
  readableIn,
  type SectionId,
  type SettingKey,
  sections,
  settingKeys,
  settingValue,
  usual,
} from "@/app/settings";
import { settingLabel, settingText } from "@/app/settingText";
import { useAskedSpot } from "@/app/spot";
import { IconButton } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { CheckboxField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";

type Name = keyof InstanceSettings;
type Row = { label: string; value: ReactNode; usual: boolean };

/** What the standard mode of the forms asks for: always on the page. */
const main: Record<InstanceType, Partial<Record<SectionId, Name[]>>> = {
  vm: {
    system: ["image"],
    resources: ["vcpu", "memory"],
    disks: ["disk", "pool", "disks"],
    network: ["network", "nics", "ports"],
    access: ["user", "ssh_keys"],
  },
  ctr: {
    image: ["image"],
    resources: ["vcpu", "memory"],
    network: ["network", "nics", "ports"],
    volumes: ["volumes"],
    execution: ["restart"],
  },
};

/** What only the command line and an adopted container bring. */
const more: Partial<Record<SectionId, Name[]>> = {
  network: ["aliases", "hosts"],
  volumes: ["tmpfs"],
  execution: ["ulimits", "sysctls", "stop_signal"],
  rights: ["drop_capabilities"],
};

/** The names of what this page may show for an instance. The values stay on the page. */
export const settingNames = (type: InstanceType): string[] => [
  ...new Set(
    sections[type].flatMap((section) => [
      ...(main[type][section] ?? []),
      ...settingKeys.filter((key) => describe(key)[type] === section),
      ...(type === "ctr" ? (more[section] ?? []) : []),
    ]),
  ),
];

const isEmpty = (value: unknown) =>
  value === undefined ||
  value === null ||
  value === "" ||
  (typeof value === "object" && !Object.keys(value).length);

/** Every setting of an instance, without a form around them. */
export function InstanceConfiguration({ i, settings }: { i: InstanceDetail; settings: InstanceSettings }) {
  const { t, locale } = useI18n();
  // What the search leads to may be a setting that nobody touched.
  const asked = useAskedSpot();
  const [chosen, setChosen] = useState<{ all: boolean; asked?: string }>();
  const all = chosen && chosen.asked === asked ? chosen.all : !!asked;
  const draft = draftOf(i);

  const plain = (name: Name): Row => {
    const value = settings[name];
    const text = (v: unknown) => settingText(name, v, t, locale);
    const unlimited = (name === "vcpu" || name === "memory") && !value;
    return {
      label: settingLabel(name, t),
      usual: isEmpty(value),
      value: unlimited ? (
        t.detail.noLimit
      ) : isEmpty(value) ? (
        <Muted>{Array.isArray(value) || lists.has(name) ? t.config.none : text(undefined)}</Muted>
      ) : Array.isArray(value) ? (
        <Lines lines={value.map((item) => text([item]))} />
      ) : (
        text(value)
      ),
    };
  };

  const detailed = (key: SettingKey): Row => {
    const { kind, initial } = describe(key);
    const value = settingValue(key, draft);
    const given = kind === "choice" || kind === "switch" ? value : (givenValue(key, settings) ?? value);
    const label = settingLabel(key, t);
    const untouched = value === usual(key, draft);
    const none = Number(given) === 0 && given !== "" && (key === "swap" || key === "log_size");
    const text = none
      ? key === "swap"
        ? t.config.none
        : t.detail.noLimit
      : settingText(key, given, t, locale);
    return {
      label,
      usual: untouched,
      value: (
        <>
          {kind === "area" && !untouched ? (
            <Secret name={label} value={String(value)} />
          ) : untouched ? (
            <Muted>{text}</Muted>
          ) : (
            <span>{text}</span>
          )}
          {!!initial && i.type === "vm" && !untouched && (
            <span className="block text-muted text-sm">{t.configuration.initial}</span>
          )}
        </>
      ),
    };
  };

  const rowsOf = (section: SectionId): Row[] => {
    if (section === "variables") {
      return [
        ...Object.entries(settings.env ?? {}).map(([name, value]) => ({
          label: name,
          usual: false,
          value: <Secret name={name} value={value} />,
        })),
        ...Object.entries(settings.env_secrets ?? {}).map(([name, secret]) => ({
          label: name,
          usual: false,
          value: t.secrets.from(secret),
        })),
        ...Object.entries(settings.file_secrets ?? {}).map(([path, secret]) => ({
          label: path,
          usual: false,
          value: t.secrets.fileFrom(secret),
        })),
      ];
    }
    return [
      ...(section === "identity"
        ? [{ label: t.config.others.group ?? "", value: i.group, usual: false }]
        : []),
      ...(main[i.type][section] ?? []).map((name) => ({ ...plain(name), usual: false })),
      ...readableIn(section, draft).map(detailed),
      ...(i.type === "ctr" ? (more[section] ?? []).map(plain) : []),
    ].filter((row) => all || !row.usual);
  };

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2">
        <p className="m-0 text-muted">{t.configuration.note}</p>
        <CheckboxField
          label={t.configuration.all}
          checked={all}
          onCheckedChange={(on) => setChosen({ all: on, asked })}
        />
      </div>
      {/* The sections have very different heights: each column fills by itself. */}
      <div className="columns-[24rem] gap-5">
        {sections[i.type].map((section) => {
          const rows = rowsOf(section);
          return (
            rows.length > 0 && (
              <div key={section} className="mb-5 break-inside-avoid">
                <Card title={t.config.sections[section]}>
                  <Facts wide items={rows} />
                </Card>
              </div>
            )
          );
        })}
      </div>
    </>
  );
}

const lists = new Set<Name>(["nics", "ports", "volumes", "disks", "ssh_keys"]);

const Muted = ({ children }: { children: ReactNode }) => <span className="text-muted">{children}</span>;

const Lines = ({ lines }: { lines: string[] }) => (
  <span className="flex flex-col gap-1 break-all">
    {lines.map((line) => (
      <span key={line}>{line}</span>
    ))}
  </span>
);

/** A value that may be a password: only on the screen when asked. */
function Secret({ name, value }: { name: string; value: string }) {
  const { t } = useI18n();
  const [shown, setShown] = useState(false);
  const Icon = shown ? EyeOff : Eye;
  if (!value) return <Muted>{t.configuration.empty}</Muted>;
  return (
    <span className="flex items-start justify-between gap-2">
      {shown ? (
        <span className="min-w-0 whitespace-pre-wrap break-all font-mono text-sm">{value}</span>
      ) : (
        <span>
          <span aria-hidden>••••••••</span>
          <span className="sr-only">{t.configuration.hidden}</span>
        </span>
      )}
      <IconButton
        size="sm"
        className="-my-1"
        label={t.configuration.reveal(name)}
        aria-pressed={shown}
        onClick={() => setShown(!shown)}
      >
        <Icon aria-hidden size={16} />
      </IconButton>
    </span>
  );
}
