import { useQuery } from "@tanstack/react-query";
import type { RefObject } from "react";
import { groupsQuery } from "@/api/queries";
import { SelectField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { CreateGroup } from "./GroupDialog";

/** The group of an instance, among those that exist, or a new one made on the spot. */
export function GroupField({
  label,
  hint,
  error,
  value,
  onValueChange,
  suggested,
  first,
}: {
  label: string;
  hint?: string;
  error?: string;
  value: string;
  onValueChange: (group: string) => void;
  /** The name of a new one. */
  suggested?: string;
  first?: RefObject<HTMLElement | null>;
}) {
  const { t } = useI18n();
  const { data } = useQuery(groupsQuery);
  const chosen = value || "default";
  const names = [...new Set([...(data?.items ?? []).map((g) => g.name), chosen])].sort();
  const group = data?.items.find((g) => g.name === chosen);
  return (
    <div className="flex min-w-0 flex-col items-start gap-2">
      <SelectField
        ref={first}
        className="w-full"
        label={label}
        hint={hint}
        error={error}
        options={names.map((name) => ({
          value: name,
          label: [name, data?.items.find((g) => g.name === name)?.isolated && t.groups.isolated]
            .filter(Boolean)
            .join(", "),
        }))}
        value={chosen}
        onValueChange={onValueChange}
      />
      {group?.description && <p className="m-0 break-words text-muted text-sm">{group.description}</p>}
      <CreateGroup small suggested={suggested} onCreated={onValueChange} />
    </div>
  );
}
