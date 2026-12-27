import type { Domain } from "@/api/client";
import { SelectField, TextField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { addressesFor, type Destination, type Where } from "./domains";

/** The machine that a subdomain leads to, or those of a whole domain. */
export function DestinationFields({
  value,
  onValueChange,
  error,
  choices,
  same,
  label,
  domain,
  domains,
}: {
  value: Destination;
  onValueChange: (value: Destination) => void;
  error?: string;
  choices: readonly Where[];
  /** The choice that following the domain comes to. */
  same?: Where;
  label: string;
  domain: string;
  domains: readonly Domain[];
}) {
  const { t } = useI18n();
  const nameOf = (where: Where) => {
    const like = where === "domain" ? same : where;
    return !like || like === "domain" ? t.domains.asDomain(domain) : t.domains.where[like];
  };
  const now = (where: Where) => addressesFor(where, domain, domains, t);
  const current = now(value.where);
  const hint =
    value.where === "other"
      ? undefined
      : value.where === "domain" && !same
        ? t.domains.domainHint(domain)
        : t.domains.nodeHint;
  return (
    <>
      <SelectField
        label={label}
        hint={current && hint ? `${t.domains.now(current)} ${hint}` : hint}
        options={choices.map((where) => ({ value: where, label: nameOf(where), note: now(where) }))}
        value={value.where}
        onValueChange={(where) => onValueChange({ ...value, where })}
      />
      {value.where === "other" && (
        <TextField
          label={t.domains.addresses}
          hint={t.domains.addressesHint}
          error={error}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={value.addresses}
          onValueChange={(addresses) => onValueChange({ ...value, addresses })}
        />
      )}
    </>
  );
}
