import { useQuery } from "@tanstack/react-query";
import { type RefObject, useId } from "react";
import type { Project, Trigger } from "@/api/client";
import { forgesQuery, repositoryQuery } from "@/api/queries";
import { CheckboxField, PasswordField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { useErrorText } from "./actions";
import { ComposeFields, VariableFields } from "./ComposeFields";
import { EnvInput } from "./EnvInput";
import { type EnvEntry, type EnvText, rowsOf } from "./envText";
import { Rows } from "./InstanceForm";
import {
  type Build,
  type BuildDraft,
  expectedText,
  hasPattern,
  imageIn,
  isRepository,
  type Outline,
  publishedIn,
  scriptIn,
  type VariableRow,
  variableIn,
  withEntries,
  withVariable,
} from "./projects";
import { RepositoryField } from "./RepositoryField";
import { ScriptFields } from "./ScriptFields";
import { ValueOrSecret } from "./SecretChoice";

type Part = {
  value: Build;
  edit: (change: Partial<BuildDraft>) => void;
  wrong: Record<string, string>;
};

const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** What the repository says of itself, once its address is typed. */
function useRepository(typed: string, forge: string) {
  const address = useSettled(typed.trim(), 600);
  const found = useQuery({ ...repositoryQuery(address, forge), enabled: isRepository(address) });
  return address === typed.trim() ? found : undefined;
}

/** The repository, what opens it, and what makes a new version. */
export function SourceFields({
  value,
  edit,
  wrong,
  first,
}: Part & { first?: RefObject<HTMLInputElement | null> }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const found = useRepository(value.repository, value.forge);
  const forges = useQuery(forgesQuery).data?.items ?? [];
  const refs = found?.data;
  const main = refs?.default ?? "";
  const chosen = value.branch || main;
  // The one of an app stays in the list, even if the repository no longer has it.
  const names = [...new Set([...(chosen ? [chosen] : []), ...(refs?.branches ?? [])])];
  return (
    <>
      {(forges.length > 0 || value.forge) && (
        <SelectField
          label={t.forges.access}
          options={[
            { value: "", label: t.forges.public },
            ...forges.map((f) => ({
              value: f.name,
              label: `${f.name} (${f.url.replace(/^https?:\/\//, "")})`,
            })),
          ]}
          value={value.forge}
          onValueChange={(forge) => edit({ forge })}
        />
      )}
      <RepositoryField
        ref={first}
        forge={forges.find((f) => f.name === value.forge)}
        hint={
          found?.isFetching && !refs
            ? t.apps.checking
            : refs
              ? refs.branches.length
                ? t.apps.found(refs.branches.length)
                : t.apps.noBranch
              : t.apps.repositoryHint
        }
        error={
          wrong.repository || (found?.isError ? `${t.apps.unreadable} ${errorText(found.error)}` : undefined)
        }
        unread={!!found?.isError}
        value={value.repository}
        // Another repository has its own branches.
        onValueChange={(repository) => edit({ repository, branch: "" })}
      />
      <TriggerField value={value.trigger} onChange={(trigger) => edit({ trigger })} error={wrong.trigger} />
      {hasPattern(value.trigger) ? (
        <TextField
          label={t.apps.pattern}
          hint={t.apps.patternHint}
          optional
          {...plain}
          value={value.pattern}
          onValueChange={(pattern) => edit({ pattern: pattern.trim() })}
        />
      ) : (
        <SelectField
          label={t.apps.branch}
          disabled={!names.length}
          options={
            names.length
              ? names.map((name) => ({ value: name, label: name === main ? t.apps.mainBranch(name) : name }))
              : [{ value: "", label: "–" }]
          }
          value={chosen}
          onValueChange={(branch) => edit({ branch })}
        />
      )}
      {value.trigger !== "manual" && (
        <CheckboxField
          label={t.apps.approve}
          hint={t.apps.approveHint}
          checked={value.approve}
          onCheckedChange={(approve) => edit({ approve })}
        />
      )}
    </>
  );
}

const triggers: readonly Trigger[] = ["commit", "tag", "release", "manual"];

export function TriggerField({
  value,
  onChange,
  error,
}: {
  value: Trigger;
  onChange: (value: Trigger) => void;
  error?: string;
}) {
  const { t } = useI18n();
  return (
    <SelectField
      label={t.apps.trigger}
      hint={value === "manual" ? undefined : t.apps.triggerHint}
      error={error}
      options={triggers.map((one) => ({ value: one, label: t.apps.triggers[one] }))}
      value={value}
      onValueChange={onChange}
    />
  );
}

export function PortField({ value, edit, wrong, outline }: Part & { outline?: Outline }) {
  const { t } = useI18n();
  const list = useId();
  const asked = value.kind === "script" && scriptIn(outline, value.script)?.port;
  const image = value.kind === "dockerfile" ? imageIn(outline, value) : undefined;
  const ports =
    (value.kind === "compose" ? publishedIn(outline, value.service)?.ports : image?.stage?.ports) ?? [];
  const from = image && ports.some((port) => String(port) === value.port) && image.file;
  return (
    <>
      <TextField
        label={t.apps.port}
        hint={asked ? t.script.port(asked) : from ? `${t.image.from(from)} ${t.image.port}` : t.apps.portHint}
        list={ports.length > 1 ? list : undefined}
        optional
        error={wrong.port}
        inputMode="numeric"
        className="max-w-60"
        autoComplete="off"
        value={value.port}
        onValueChange={(port) => edit({ port: port.trim() })}
      />
      {ports.length > 1 && (
        <datalist id={list}>
          {ports.map((port) => (
            <option key={port} value={port} />
          ))}
        </datalist>
      )}
    </>
  );
}

/** How the image is made. The rarer choices only show in the advanced mode. */
export function BuildFields({
  value,
  edit,
  wrong,
  advanced,
  outline,
  kept,
  home,
}: Part & { advanced: boolean; outline?: Outline; kept?: ReadonlySet<string>; home?: Project["vm"] }) {
  const { t } = useI18n();
  const composed = value.kind === "compose";
  const scripted = value.kind === "script";
  // The words of the variables: an image has arguments instead.
  const words = composed
    ? {
        args: t.compose.others,
        secrets: t.compose.otherSecrets,
        one: t.compose.variable,
        add: t.compose.addVariable,
        secret: t.compose.secret,
        addSecret: t.compose.addSecret,
      }
    : scripted
      ? {
          args: t.script.variables,
          secrets: t.script.secrets,
          hint: t.script.secretsHint,
          one: t.compose.variable,
          add: t.compose.addVariable,
          secret: t.compose.secret,
          addSecret: t.compose.addSecret,
        }
      : {
          args: t.apps.args,
          secrets: t.apps.secrets,
          hint: t.apps.secretsHint,
          one: t.apps.argument,
          add: t.apps.addArgument,
          secret: t.apps.secret,
          addSecret: t.apps.addSecret,
        };
  const files = useId();
  const image = value.kind === "dockerfile" ? imageIn(outline, value) : undefined;
  const stages = image?.stages.flatMap((s) => s.name ?? []) ?? [];
  // The variables of a file of Compose have their own fields.
  const named = new Set(composed ? outline?.variables.map((v) => v.name) : []);
  // So do the arguments that a Dockerfile gives no value to.
  const required = new Set(image?.required);
  const lines = (kind: "args" | "secrets") => {
    const isApart = (r: VariableRow) =>
      (named.has(r.name) || (kind === "args" && required.has(r.name))) && !r.free;
    const onChange = (next: VariableRow[]) => {
      const apart = value[kind].filter(isApart);
      const taken = new Set(apart.map((r) => r.id));
      const free = Math.max(0, ...[...apart, ...next].map((r) => r.id)) + 1;
      edit({ [kind]: [...apart, ...next.map((r) => (taken.has(r.id) ? { ...r, id: free } : r))] });
    };
    return { rows: value[kind].filter((r) => !isApart(r)), onChange, wrong };
  };
  // Those of an image are typed apart: a secret must never become an argument.
  const apart = (kind: "args" | "secrets", label: string) => {
    const { rows } = lines(kind);
    return {
      label,
      title: label,
      text: value.texts?.[kind],
      groups: [{ prefix: kind, rows }],
      wrong,
      onChange: (text: EnvText, entries?: EnvEntry[]) => {
        const others = value[kind].filter((r) => !rows.includes(r));
        const make = (e: EnvEntry, id: number) => ({ id, name: e.name, value: e.value, free: true });
        const last = Math.max(0, ...others.map((r) => r.id));
        edit({
          texts: { ...value.texts, [kind]: text },
          ...(entries && {
            [kind]: [...others, ...rowsOf(entries, rows, make, last, kind === "secrets" ? kept : undefined)],
          }),
        });
      },
    };
  };
  const secret = value.secrets.flatMap((r) => (r.name && r.value !== undefined ? [r.name] : []));
  return (
    <>
      {composed && <ComposeFields value={value} edit={edit} wrong={wrong} outline={outline} />}
      {scripted && (
        <ScriptFields
          value={value}
          edit={edit}
          wrong={wrong}
          advanced={advanced}
          outline={outline}
          home={home}
        />
      )}
      {!composed && !scripted && (
        <>
          <TextField
            label={t.apps.dockerfile}
            list={outline?.dockerfiles.length ? files : undefined}
            hint={t.apps.dockerfileHint}
            optional
            error={wrong.dockerfile}
            {...plain}
            value={value.dockerfile}
            onValueChange={(dockerfile) => edit({ dockerfile: dockerfile.trim() })}
          />
          <TextField
            label={t.apps.context}
            hint={t.apps.contextHint}
            optional
            error={wrong.context}
            {...plain}
            value={value.context}
            onValueChange={(context) => edit({ context: context.trim() })}
          />
          <datalist id={files}>
            {outline?.dockerfiles.map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
          {image?.problem && (
            <Notice tone="warning" title={t.image.problem(image.file)}>
              <span className="break-words">{image.problem}</span>
            </Notice>
          )}
          {image?.required.map((name) => (
            <TextField
              key={name}
              label={t.image.argument(name)}
              hint={t.image.argumentHint(image.file)}
              optional
              {...plain}
              value={variableIn({ ...value, secrets: [] }, name).value ?? ""}
              onValueChange={(text) => edit({ args: withVariable(value, name, "plain", text).args })}
            />
          ))}
        </>
      )}
      {advanced && (
        <>
          {!composed && !scripted && stages.length > 1 && (
            <SelectField
              label={t.apps.stage}
              hint={t.apps.stageHint}
              options={[
                { value: "", label: t.image.lastStage(image?.stages.at(-1)?.name ?? "") },
                // The one of an app stays in the list, even if the file no longer has it.
                ...[...new Set([...stages, ...(value.stage ? [value.stage] : [])])].map((name) => ({
                  value: name,
                  label: name,
                })),
              ]}
              value={value.stage}
              onValueChange={(stage) => edit({ stage })}
            />
          )}
          {!composed && !scripted && stages.length < 2 && (
            <TextField
              label={t.apps.stage}
              hint={t.apps.stageHint}
              optional
              {...plain}
              value={value.stage}
              onValueChange={(stage) => edit({ stage: stage.trim() })}
            />
          )}
          <TextField
            label={t.apps.keep}
            hint={scripted ? t.script.keepHint : t.apps.keepHint}
            error={wrong.keep}
            inputMode="numeric"
            autoComplete="off"
            value={value.keep}
            onValueChange={(keep) => edit({ keep: keep.trim() })}
          />
        </>
      )}
      {composed || scripted ? (
        <EnvInput
          label={composed ? t.compose.variables : t.script.variables}
          title={composed ? t.compose.variables : t.script.variables}
          text={value.texts?.all}
          start={expectedText(value, composed ? outline : undefined)}
          groups={[
            { prefix: "args", rows: value.args },
            { prefix: "secrets", rows: value.secrets },
          ]}
          wrong={wrong}
          missing={Object.entries(wrong).flatMap(([field, why]) => {
            const name = /^var\.(.+)$/.exec(field)?.[1];
            return name && name !== "text" ? [t.env.given(name, why)] : [];
          })}
          note={secret.length > 0 && <p className="m-0 text-muted text-sm">{t.env.secret(secret)}</p>}
          onChange={(all, entries) =>
            edit({ texts: { ...value.texts, all }, ...(entries && withEntries(value, entries, named, kept)) })
          }
        >
          {composed && (
            <VariableFields value={value} edit={edit} wrong={wrong} outline={outline} kept={kept} />
          )}
          {(advanced || scripted) && (
            <>
              <PlainRows
                title={composed ? words.args : undefined}
                {...lines("args")}
                name={words.one}
                add={words.add}
              />
              <SecretRows
                title={words.secrets}
                hint={words.hint}
                {...lines("secrets")}
                name={words.secret}
                add={words.addSecret}
                kept={kept}
              />
            </>
          )}
        </EnvInput>
      ) : (
        advanced && (
          <>
            <EnvInput {...apart("args", words.args)}>
              <PlainRows
                {...lines("args")}
                name={words.one}
                add={words.add}
                hint={
                  image?.args.some((a) => a.optional)
                    ? t.image.known(
                        image.args.flatMap((a) => (a.optional ? `${a.name}=${a.default ?? ""}` : [])),
                      )
                    : undefined
                }
              />
            </EnvInput>
            <EnvInput {...apart("secrets", words.secrets)}>
              <SecretRows
                {...lines("secrets")}
                hint={words.hint}
                name={words.secret}
                add={words.addSecret}
                kept={kept}
              />
            </EnvInput>
          </>
        )
      )}
    </>
  );
}

/** Whether a mistake is in a field that only the advanced mode shows. */
export const isAdvancedBuild = (field: string) => /^(keep$|args\.|secrets\.|vm\.)/.test(field);

type RowsPart = {
  title?: string;
  hint?: string;
  rows: VariableRow[];
  onChange: (rows: VariableRow[]) => void;
  name: (n: number) => string;
  add: string;
  wrong: Record<string, string>;
};

const empty = { name: "", value: "", free: true };

/** The ones that everybody may see. */
function PlainRows({ wrong, ...part }: RowsPart) {
  const { t } = useI18n();
  return (
    <Rows {...part} empty={empty}>
      {(row, set) => (
        <>
          <TextField
            label={t.apps.variable}
            error={wrong[`args.${row.id}.name`]}
            {...plain}
            value={row.name}
            onValueChange={(name) => set({ name: name.trim() })}
          />
          <TextField
            label={t.apps.value}
            {...plain}
            value={row.value ?? ""}
            onValueChange={(next) => set({ value: next })}
          />
        </>
      )}
    </Rows>
  );
}

function SecretRows({ wrong, kept, ...part }: RowsPart & { kept?: ReadonlySet<string> }) {
  const { t } = useI18n();
  return (
    <Rows {...part} empty={empty}>
      {(row, set) => (
        <>
          <TextField
            label={t.apps.variable}
            error={wrong[`secrets.${row.id}.name`]}
            {...plain}
            value={row.name}
            // Its value is only known under its name.
            onValueChange={(name) => set({ name: name.trim(), value: row.value ?? "" })}
          />
          <ValueOrSecret
            variable={row.name}
            shared={row.shared}
            error={wrong[`secrets.${row.id}.value`]}
            // The value that the app already has comes back.
            onChange={(shared) => set({ shared, value: kept?.has(row.name) ? undefined : "" })}
          >
            <PasswordField
              label={t.apps.value}
              error={wrong[`secrets.${row.id}.value`]}
              hint={row.value === undefined ? t.apps.keptValue : undefined}
              value={row.value ?? ""}
              onValueChange={(next) => set({ value: next })}
            />
          </ValueOrSecret>
        </>
      )}
    </Rows>
  );
}
