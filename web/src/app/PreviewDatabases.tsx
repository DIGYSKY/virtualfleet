import { useQuery } from "@tanstack/react-query";
import type { App, PreviewDatabaseMode } from "@/api/client";
import { projectsQuery } from "@/api/queries";
import { CheckboxField, SelectField, TextAreaField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { copies, type DatabaseDraft, ofCompose, usesStaging, usualRenew } from "./previews";

const modes: PreviewDatabaseMode[] = ["empty", "production", "staging", "staging-copy", "script"];

/** What each database of the previews begins with. */
export function PreviewDatabases({
  app,
  databases,
  wrong,
  onChange,
}: {
  app: App;
  databases: DatabaseDraft[];
  wrong: Record<string, string>;
  onChange: (databases: DatabaseDraft[]) => void;
}) {
  const { t } = useI18n();
  const { data } = useQuery(projectsQuery);
  const near = data?.items.find((p) => p.name === app.project)?.apps ?? [];
  const set = (at: number, over: Partial<DatabaseDraft>) =>
    onChange(databases.map((d, i) => (i === at ? { ...d, ...over } : d)));
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
      <legend className="mb-1 p-0 font-semibold">{t.previews.databases}</legend>
      <p className="m-0 text-muted text-sm">{t.previews.databasesHint}</p>
      {databases.map((d, i) => {
        // The server refuses one that an app uses, and says which.
        const staging = near.filter((a) => a.template === d.engine && a.name !== d.name);
        return (
          <div key={d.name} className="flex flex-col gap-3">
            <SelectField
              label={t.previews.databaseOf(d.name.replace(/^compose\//, ""))}
              hint={t.previews.modeHint[d.mode]}
              options={modes
                .filter((mode) => !ofCompose(d.name) || !usesStaging(mode))
                .map((mode) => ({ value: mode, label: t.previews.mode[mode] }))}
              value={d.mode}
              onValueChange={(mode) => set(i, { mode, renew: usualRenew(mode) })}
            />
            {d.mode === "production" && (
              <Notice tone="warning" title={t.previews.productionWarning}>
                {t.previews.productionWarningHint}
              </Notice>
            )}
            {usesStaging(d.mode) &&
              (staging.length ? (
                <SelectField
                  label={t.previews.stagingFrom}
                  hint={t.previews.fromHint}
                  error={wrong[`from ${i}`]}
                  options={[
                    ...(d.from ? [] : [{ value: "", label: t.previews.choose }]),
                    ...staging.map((a) => ({ value: a.name, label: a.name })),
                  ]}
                  value={d.from}
                  onValueChange={(from) => set(i, { from })}
                />
              ) : (
                <Notice tone="warning" title={t.previews.noStaging}>
                  {t.previews.noStagingHint}
                </Notice>
              ))}
            {d.mode === "script" && (
              <TextField
                label={t.previews.script}
                hint={t.previews.scriptHint}
                error={wrong[`script ${i}`]}
                mono
                autoComplete="off"
                spellCheck={false}
                placeholder="db/seed.sql"
                value={d.script}
                onValueChange={(script) => set(i, { script })}
              />
            )}
            {copies(d.mode) && (
              <>
                <TextField
                  label={t.previews.limit}
                  hint={t.previews.limitHint}
                  error={wrong[`limit ${i}`]}
                  unit={t.previews.limitUnit}
                  inputMode="decimal"
                  autoComplete="off"
                  value={d.limit}
                  onValueChange={(limit) => set(i, { limit: limit.trim() })}
                />
                <TextAreaField
                  label={t.previews.clean}
                  hint={t.previews.cleanHint}
                  optional
                  mono
                  rows={3}
                  placeholder="UPDATE users SET email = NULL;"
                  value={d.clean}
                  onValueChange={(clean) => set(i, { clean })}
                />
              </>
            )}
            {d.mode !== "staging" && (
              <CheckboxField
                label={t.previews.renewEach}
                checked={d.renew}
                onCheckedChange={(renew) => set(i, { renew })}
              />
            )}
          </div>
        );
      })}
    </fieldset>
  );
}
