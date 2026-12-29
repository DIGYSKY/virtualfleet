import type { ReactNode } from "react";
import { TextAreaField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import {
  type EnvEntry,
  type EnvLike,
  type EnvText,
  isHidden,
  mergeEnv,
  parseEnv,
  sayProblem,
} from "./envText";

/** Variables, line by line or as the text of a .env file. Going from one to the other loses nothing. */
export function EnvInput({
  label,
  title,
  text,
  start = "",
  groups,
  wrong,
  missing = [],
  note,
  onChange,
  children,
}: {
  label: string;
  /** Shown above, where no card says it. */
  title?: string;
  text?: EnvText;
  /** The text to start from. */
  start?: string;
  /** The rows, and how the mistakes in theirs begin. */
  groups: readonly { prefix: string; rows: readonly EnvLike[] }[];
  wrong: Record<string, string>;
  /** Mistakes about what the text does not have. */
  missing?: readonly string[];
  /** Under the text. */
  note?: ReactNode;
  /** Without entries, only the view changes. */
  onChange: (text: EnvText, entries?: EnvEntry[]) => void;
  /** The line by line view. */
  children: ReactNode;
}) {
  const { t } = useI18n();
  const rows = groups.flatMap((g) => g.rows);
  const shown = mergeEnv(text?.source ?? start, rows);
  const { entries, problems } = parseEnv(shown);
  const kept = rows.flatMap((r) => ((r.file ?? r.name) && isHidden(r) ? [r.file ?? r.name] : []));
  // The line that is being typed is not wrong yet.
  const last = shown.split("\n").length;
  const mistakes = [
    ...problems.filter((p) => p.line < last || Object.keys(wrong).length).map((p) => sayProblem(p, t)),
    ...groups.flatMap(({ prefix, rows }) =>
      rows.flatMap((r) => {
        const why = wrong[`${prefix}.${r.id}.name`] ?? wrong[`${prefix}.${r.id}.value`];
        if (!why) return [];
        const line = entries.findLast((e) => e.name === r.name)?.line;
        return [line ? t.env.wrong(line, r.name, why) : why];
      }),
    ),
    ...missing,
  ];
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        {title && <div className="font-medium">{title}</div>}
        <SegmentedControl
          label={t.env.mode(label)}
          segments={[
            { value: "rows", label: t.env.rows },
            { value: "text", label: t.env.text },
          ]}
          value={text?.shown ? "text" : "rows"}
          onValueChange={(view) => onChange({ source: shown, shown: view === "text" })}
        />
      </div>
      {text?.shown ? (
        <>
          <TextAreaField
            label={label}
            quietLabel
            hint={t.env.hint}
            error={mistakes.join(" ") || undefined}
            mono
            rows={Math.min(24, Math.max(8, last + 1))}
            placeholder="TZ=Europe/Paris"
            value={shown}
            onValueChange={(source) => onChange({ source, shown: true }, parseEnv(source).entries)}
          />
          {kept.length > 0 && <p className="m-0 text-muted text-sm">{t.env.kept(kept)}</p>}
          {note}
        </>
      ) : (
        <>
          {problems.length > 0 && (
            <Notice tone="warning" title={t.env.fix(problems.length)}>
              {problems.map((p) => sayProblem(p, t)).join(" ")}
            </Notice>
          )}
          {children}
        </>
      )}
    </div>
  );
}
