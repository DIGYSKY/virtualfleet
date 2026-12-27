import { useQuery } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { createContext, type ReactNode, useContext } from "react";
import { secretsQuery } from "@/api/queries";
import { IconButton } from "@/components/Button";
import { SelectField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { CreateSecret } from "./SecretDialog";

/** The group whose secrets the variables of a form may be: the one of a project for its apps. */
export const SecretScope = createContext<string>("default");

/**
 * The value of a variable: typed, or a secret of its group. A button goes from one to the other.
 * Only administrators have these forms.
 */
export function ValueOrSecret({
  variable,
  shared,
  error,
  onChange,
  children,
}: {
  variable: string;
  /** The secret, empty until it is chosen. Undefined for a value. */
  shared?: string;
  error?: string;
  onChange: (shared: string | undefined) => void;
  /** The field of a value. */
  children: ReactNode;
}) {
  const { t } = useI18n();
  const on = shared !== undefined;
  return (
    <div className="flex min-w-0 items-start gap-1">
      <div className="min-w-0 flex-1">
        {on ? <SecretField {...{ variable, error, onChange }} value={shared} /> : children}
      </div>
      <IconButton
        className="mt-7"
        label={on ? t.secrets.type : t.secrets.use}
        onClick={() => onChange(on ? undefined : "")}
      >
        <KeyRound aria-hidden size={16} className={on ? "text-accent" : undefined} />
      </IconButton>
    </div>
  );
}

/** One of the secrets of the group, or a new one made on the spot. */
export function SecretField({
  label,
  variable,
  value,
  error,
  onChange,
}: {
  label?: string;
  /** The name that a new one starts with. */
  variable: string;
  value: string;
  error?: string;
  onChange: (secret: string) => void;
}) {
  const { t } = useI18n();
  const group = useContext(SecretScope);
  const { data } = useQuery(secretsQuery);
  const there = data?.items.filter((s) => s.group === group);
  const names = [...new Set([...(there ?? []).map((s) => s.name), ...(value ? [value] : [])])].sort();
  const empty = !!there && !names.length;
  const lost = there && value && !there.some((s) => s.name === value);
  return (
    <div className="flex min-w-0 flex-col items-start gap-2">
      <SelectField
        className="w-full"
        label={label ?? t.secrets.pick}
        hint={empty && t.secrets.none(group)}
        error={lost ? t.secrets.missing(value, group) : error && empty ? t.secrets.none(group) : error}
        options={[
          ...(value ? [] : [{ value: "", label: t.secrets.choice, disabled: true }]),
          ...names.map((name) => ({
            value: name,
            label: name,
            note: there?.find((s) => s.name === name)?.description,
          })),
        ]}
        value={value}
        onValueChange={onChange}
      />
      <CreateSecret small group={group} suggested={variable} onCreated={onChange} />
    </div>
  );
}
