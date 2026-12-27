import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { outlineQuery, repositoryQuery } from "@/api/queries";
import { CheckboxField, PasswordField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { useErrorText } from "./actions";
import {
  type Build,
  type BuildDraft,
  hasPattern,
  isRepository,
  type Mode,
  missingRights,
  type Outline,
  offeredIn,
  publishedIn,
  type Right,
  soundsSecret,
  variableIn,
  withVariable,
} from "./projects";
import { SecretField } from "./SecretChoice";

/** What the branch has to deploy, once the repository answers. */
export function useOutline(b: BuildDraft, wanted = true) {
  const address = useSettled(b.repository.trim(), 600);
  const file = useSettled(b.compose ?? "", 600);
  const refs = useQuery({
    ...repositoryQuery(address, b.forge),
    enabled: wanted && isRepository(address),
  });
  const branch = hasPattern(b.trigger) ? "" : b.branch;
  const enabled = wanted && !!refs.data?.branches.length && address === b.repository.trim();
  const found = useQuery({
    ...outlineQuery({
      repository: address,
      ...(b.forge && { forge: b.forge }),
      ...(branch && { branch }),
      ...(file && { compose: file }),
    }),
    enabled,
    // Another file of the same repository: its lists are still right.
    placeholderData: (before, query) =>
      query?.queryKey[2] === address && query.queryKey[3] === (b.forge || undefined) ? before : undefined,
  });
  return {
    outline: enabled ? found.data : undefined,
    reading: enabled && (found.isPending || found.isPlaceholderData),
    error: enabled && found.isError ? found.error : undefined,
  };
}

type Part = {
  value: Build;
  edit: (change: Partial<BuildDraft>) => void;
  wrong: Record<string, string>;
  outline?: Outline;
};

const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** Whether the content of the repository was read, and what is wrong with it. */
export function Reading({ outline, reading, error }: ReturnType<typeof useOutline>) {
  const { t } = useI18n();
  const errorText = useErrorText();
  if (reading) {
    return (
      <p role="status" className="m-0 text-muted text-sm">
        {t.compose.reading}
      </p>
    );
  }
  if (error) {
    return (
      <Notice tone="warning" title={t.compose.unread}>
        {errorText(error)} {t.compose.unreadHint}
      </Notice>
    );
  }
  if (outline && !offeredIn(outline).length) {
    return (
      <Notice tone="warning" title={t.compose.nothing}>
        {t.compose.nothingHint}
      </Notice>
    );
  }
  return null;
}

/** The file, its services, and the one to publish. */
export function ComposeFields({ value, edit, wrong, outline }: Part) {
  const { t } = useI18n();
  const files = [...new Set([value.compose, ...(outline?.compose_files ?? [])])].filter(Boolean);
  const services = outline?.services ?? [];
  // The one of an app stays in the list, even if the file no longer has it.
  const names = [...new Set([value.service, ...services.map((s) => s.name)])].filter(Boolean);
  const file = {
    label: t.compose.file,
    hint: t.compose.fileHint,
    error: wrong.compose,
    value: value.compose,
    // The services and the port of another file are not the same.
    onValueChange: (compose: string) =>
      edit({ kind: "compose", compose: compose.trim(), service: "", port: undefined }),
  };
  return (
    <>
      {outline?.compose_files.length ? (
        <SelectField {...file} options={files.map((name) => ({ value: name, label: name }))} />
      ) : (
        <TextField {...file} {...plain} />
      )}
      {outline?.problem && (
        <Notice tone="warning" title={t.compose.problem}>
          <span className="break-words">{outline.problem}</span>
        </Notice>
      )}
      {services.length > 0 && <Services list={services} />}
      {names.length > 1 && (
        <SelectField
          label={t.compose.published}
          hint={t.compose.publishedHint}
          options={[
            { value: "", label: t.compose.automatic(services.at(-1)?.name) },
            ...names.map((name) => ({ value: name, label: name })),
          ]}
          value={value.service}
          onValueChange={(service) => {
            const ports = publishedIn(outline, service)?.ports ?? [];
            // The port of the other service would never answer.
            edit({ service, ...(ports[0] && { port: String(ports[0]) }) });
          }}
        />
      )}
      {outline && <Notes notes={outline.notes} />}
    </>
  );
}

function Services({ list }: { list: Outline["services"] }) {
  const { t } = useI18n();
  const id = useId();
  return (
    <div>
      <div id={id} className="font-medium">
        {t.compose.services}
      </div>
      <ul aria-labelledby={id} className="m-0 mt-1 list-none p-0">
        {list.map((s) => (
          <li key={s.name} className="break-words border-line border-t py-1.5 first:border-t-0">
            <span className="font-semibold">{s.name}</span>{" "}
            <span className="text-muted text-sm">
              {s.builds ? t.compose.built : <span className="break-all font-mono">{s.image}</span>}
              {s.ports.length > 0 && `, ${t.compose.ports(s.ports)}`}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Notes({ notes }: { notes: Outline["notes"] }) {
  const { t } = useI18n();
  if (!notes.length) return null;
  return (
    <details className="text-sm">
      <summary className="cursor-pointer font-medium">
        {t.compose.notes} ({notes.length})
      </summary>
      <ul className="m-0 mt-1.5 flex list-disc flex-col gap-1 pl-5 text-muted">
        {notes.map((n) => {
          const text = t.compose.note[n.code](n.what ?? "");
          return (
            <li key={`${n.code} ${n.service} ${n.what}`} className="break-words">
              {n.service ? t.compose.asks(n.service, text) : text}
            </li>
          );
        })}
      </ul>
    </details>
  );
}

const modes: readonly Mode[] = ["plain", "secret", "shared", "empty"];

/** One line for each variable that the file uses. */
export function VariableFields({
  value,
  edit,
  wrong,
  outline,
  kept,
}: Part & {
  /** The secrets that the app already has. */
  kept?: ReadonlySet<string>;
}) {
  const { t } = useI18n();
  // Nothing says yet how a variable without a value should be kept.
  const [picked, setPicked] = useState<Record<string, Mode>>({});
  const variables = outline?.variables ?? [];
  if (!variables.length) return null;
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 text-muted text-sm">{t.compose.variablesHint}</p>
      {variables.map(({ name, default: usual, required }) => {
        const given = variableIn(value, name);
        const mode = given.mode ?? picked[name] ?? (soundsSecret(name) ? "secret" : "plain");
        const set = (next: Mode, text: string | undefined) => {
          setPicked({ ...picked, [name]: next });
          // What was typed over a secret goes away: the secret is there again.
          const back = next === "secret" && !text && kept?.has(name);
          edit(withVariable(value, name, next, back ? undefined : (text ?? "")));
        };
        const field = {
          label: name,
          error: wrong[`var.${name}`],
          optional: !required,
          hint:
            given.mode === "secret" && given.value === undefined
              ? t.apps.keptValue
              : required
                ? undefined
                : t.compose.byDefault(usual ?? ""),
          value: given.value ?? "",
          onValueChange: (text: string) => set(mode, text),
        };
        return (
          <div key={name} className="flex items-start gap-2">
            <div className="min-w-0 flex-1">
              {mode === "shared" ? (
                <SecretField
                  label={name}
                  variable={name}
                  value={given.value ?? ""}
                  error={wrong[`var.${name}`]}
                  onChange={(secret) => set("shared", secret)}
                />
              ) : mode === "secret" ? (
                <PasswordField {...field} />
              ) : (
                <TextField {...field} {...plain} disabled={mode === "empty"} />
              )}
            </div>
            <SelectField
              label={t.compose.mode(name)}
              quietLabel
              className="mt-7 w-42 flex-none"
              options={modes.map((one) => ({ value: one, label: t.compose.modes[one] }))}
              value={mode}
              // The name of a secret is not a value, and no value is the name of one.
              onValueChange={(next) => set(next, "shared" in { [mode]: 0, [next]: 0 } ? "" : given.value)}
            />
          </div>
        );
      })}
    </div>
  );
}

/** What the file asks of the node, for an administrator to agree. */
export function RightFields({
  project,
  has,
  outline,
  granted,
  onChange,
  wrong,
}: {
  project: string;
  has: readonly Right[];
  outline?: Outline;
  granted: readonly Right[];
  onChange: (granted: Right[]) => void;
  wrong: Record<string, string>;
}) {
  const { t } = useI18n();
  const asked = missingRights(outline, has);
  if (!asked.length) return null;
  return (
    <div className="flex flex-col gap-3">
      <div>
        <div className="font-medium">{t.compose.rights}</div>
        <p className="m-0 text-muted text-sm">{t.compose.rightsHint(project)}</p>
      </div>
      {asked.map((right) => (
        <div key={right}>
          <CheckboxField
            label={t.compose.right[right]}
            hint={t.compose.rightHint[right]}
            error={granted.includes(right) ? undefined : wrong[`right.${right}`]}
            checked={granted.includes(right)}
            onCheckedChange={(on) => onChange(on ? [...granted, right] : granted.filter((r) => r !== right))}
          />
          <ul className="m-0 list-none p-0 pl-7 font-mono text-muted text-sm">
            {outline?.needs
              .filter((n) => n.right === right)
              .map((n) => (
                <li key={`${n.service} ${n.what}`} className="break-all">
                  {t.compose.asks(n.service, n.what)}
                </li>
              ))}
          </ul>
        </div>
      ))}
    </div>
  );
}
