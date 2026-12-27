import { useQuery } from "@tanstack/react-query";
import { ArrowDown, ArrowUp } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Script } from "@/api/client";
import { scriptsQuery } from "@/api/queries";
import { IconButton } from "@/components/Button";
import { CheckboxField, PasswordField, TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import type { Draft } from "./draft";
import { inputsOf } from "./library";

/** The scripts that a new VM runs, their order, and what they ask for. */
export function ScriptChoice({
  draft,
  edit,
  wrong,
}: {
  draft: Draft;
  edit: (change: Partial<Draft>) => void;
  wrong: Record<string, string>;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const library = useQuery(scriptsQuery);
  const chosen = draft.scripts;
  const inputs = inputsOf(chosen);
  if (library.isPending) return <Skeleton lines={2} />;
  if (library.isError) return <Notice tone="danger" title={errorText(library.error)} />;
  if (!library.data.items.length) return <p className="m-0 text-muted">{t.library.nothing}</p>;
  return (
    <>
      <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
        <legend className="mb-3 p-0 font-medium">{t.library.choose}</legend>
        {library.data.items.map((s) => (
          <CheckboxField
            key={s.name}
            label={s.name}
            hint={s.description}
            checked={chosen.some((c) => c.name === s.name)}
            onCheckedChange={(on) =>
              edit({ scripts: on ? [...chosen, s] : chosen.filter((c) => c.name !== s.name) })
            }
          />
        ))}
        <p className="m-0 text-muted text-sm">{t.library.chooseHint}</p>
      </fieldset>
      {chosen.length > 1 && <Order scripts={chosen} onChange={(scripts) => edit({ scripts })} />}
      {inputs.length > 0 && (
        <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
          <legend className="mb-3 p-0 font-medium">{t.library.values}</legend>
          {inputs.map((i) => {
            const field = {
              label: i.description || i.name,
              hint: i.default ? t.library.usual(i.default) : undefined,
              error: wrong[`value.${i.name}`],
              optional: !i.required,
              value: draft.values[i.name] ?? "",
              onValueChange: (value: string) => edit({ values: { ...draft.values, [i.name]: value } }),
            };
            return i.secret ? (
              <PasswordField key={i.name} {...field} />
            ) : (
              <TextField key={i.name} {...field} autoComplete="off" autoCapitalize="off" spellCheck={false} />
            );
          })}
        </fieldset>
      )}
    </>
  );
}

function Order({ scripts, onChange }: { scripts: Script[]; onChange: (scripts: Script[]) => void }) {
  const { t } = useI18n();
  const [moved, setMoved] = useState<{ name: string; to: number; step: number }>();
  const box = useRef<HTMLOListElement>(null);
  // At an end, the button that was used goes off: the other one of the line takes the focus.
  useEffect(() => {
    if (!moved) return;
    const [earlier, later] = box.current?.children[moved.to]?.querySelectorAll("button") ?? [];
    const [used, other] = moved.step < 0 ? [earlier, later] : [later, earlier];
    (used?.disabled ? other : used)?.focus();
  }, [moved]);
  const move = (from: number, step: number) => {
    const next = [...scripts];
    const [one] = next.splice(from, 1);
    if (!one) return;
    next.splice(from + step, 0, one);
    onChange(next);
    setMoved({ name: one.name, to: from + step, step });
  };
  return (
    <div className="flex flex-col gap-1">
      <div className="font-medium">{t.library.order}</div>
      <ol ref={box} aria-label={t.library.order} className="m-0 list-none p-0">
        {scripts.map((s, n) => (
          <li key={s.name} className="flex items-center gap-2 border-line border-t py-1 first:border-t-0">
            <span className="w-5 flex-none text-muted">{n + 1}</span>
            <span className="min-w-0 flex-1 break-words">{s.name}</span>
            <IconButton
              size="sm"
              label={t.library.earlier(s.name)}
              disabled={n === 0}
              onClick={() => move(n, -1)}
            >
              <ArrowUp aria-hidden size={16} />
            </IconButton>
            <IconButton
              size="sm"
              label={t.library.later(s.name)}
              disabled={n === scripts.length - 1}
              onClick={() => move(n, 1)}
            >
              <ArrowDown aria-hidden size={16} />
            </IconButton>
          </li>
        ))}
      </ol>
      <span role="status" className="sr-only">
        {moved && t.library.moved(moved.name, moved.to + 1)}
      </span>
    </div>
  );
}
