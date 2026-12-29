import { Fieldset } from "@base-ui/react/fieldset";
import { CheckboxField } from "@/components/Field";

/** Several choices under one question. */
export function Choices<V extends string>({
  label,
  hint,
  error,
  options,
  chosen,
  onChange,
  row,
}: {
  label: string;
  hint?: string;
  error?: string;
  options: readonly { value: V; label: string }[];
  chosen: readonly V[];
  onChange: (next: V[]) => void;
  row?: boolean;
}) {
  if (!options.length) return null;
  return (
    <Fieldset.Root className="m-0 min-w-0 border-0 p-0">
      <Fieldset.Legend className="mb-1.25 font-medium">{label}</Fieldset.Legend>
      {hint && <p className="m-0 mb-1.5 text-muted text-sm">{hint}</p>}
      <div
        className={
          row ? "flex flex-wrap gap-x-4 gap-y-1.5" : "flex max-h-48 flex-col gap-1.5 overflow-y-auto"
        }
      >
        {options.map((o) => (
          <CheckboxField
            key={o.value}
            label={o.label}
            checked={chosen.includes(o.value)}
            onCheckedChange={(on) =>
              onChange(on ? [...chosen, o.value] : chosen.filter((v) => v !== o.value))
            }
          />
        ))}
      </div>
      {error && (
        <p role="alert" className="m-0 mt-1 text-danger text-sm">
          {error}
        </p>
      )}
    </Fieldset.Root>
  );
}
