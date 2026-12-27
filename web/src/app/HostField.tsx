import { useQuery } from "@tanstack/react-query";
import { type Ref, useState } from "react";
import { domainsQuery } from "@/api/queries";
import { SelectField, TextField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { domainOf, hostIn, nameIn } from "./domains";

const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** Whether VirtualFleet manages the domain of a host, and so can make it lead here. */
export function useManaged(host: string) {
  const { data } = useQuery(domainsQuery);
  return !!host && !!domainOf(host, data?.items ?? []);
}

/** A full name. With managed domains: one of them, and what comes before it. */
export function HostField({
  label,
  hint,
  madeHint,
  error,
  optional,
  managedOnly,
  value,
  onValueChange,
  ref,
}: {
  label: string;
  hint?: string;
  /** Instead of `hint`, for a domain that VirtualFleet manages. */
  madeHint?: string;
  error?: string;
  optional?: boolean;
  /** It takes a name of its own in a managed domain. */
  managedOnly?: boolean;
  value: string;
  /** `moved` when the domain itself is another one. */
  onValueChange: (host: string, moved?: boolean) => void;
  ref?: Ref<HTMLInputElement>;
}) {
  const { t } = useI18n();
  const { data } = useQuery(domainsQuery);
  const domains = data?.items ?? [];
  const [chosen, setChosen] = useState<string>();
  // An empty choice is a domain that VirtualFleet does not manage.
  const domain = chosen ?? (value ? (domainOf(value, domains) ?? "") : (domains[0]?.name ?? ""));
  const says = madeHint && (domain || domainOf(value, domains)) ? madeHint : hint;
  const field = {
    ...plain,
    ref,
    label,
    error,
    optional,
    mono: true,
    inputMode: "url",
  } as const;
  const full = (
    <TextField
      {...field}
      hint={says}
      value={value}
      onValueChange={(host) => onValueChange(host.trim().toLowerCase())}
    />
  );
  if (!domains.length) return full;
  return (
    <>
      <SelectField
        label={t.subdomains.domain}
        options={[
          ...domains.map((d) => ({ value: d.name, label: d.name })),
          // An address from before stays, once its domain is no longer managed.
          ...(managedOnly && domain ? [] : [{ value: "", label: t.subdomains.other }]),
        ]}
        value={domain}
        onValueChange={(next) => {
          setChosen(next);
          const name = domain && nameIn(value, domain);
          onValueChange(
            next ? hostIn(name || (value && !domain ? (value.split(".")[0] ?? "") : ""), next) : "",
            true,
          );
        }}
      />
      {domain ? (
        <TextField
          {...field}
          label={managedOnly ? label : t.subdomains.name}
          hint={managedOnly ? hint : [t.subdomains.nameHint, says].filter(Boolean).join(" ")}
          value={nameIn(value, domain) ?? ""}
          onValueChange={(name) => {
            setChosen(domain); // an empty name does not go back to the first domain
            onValueChange(hostIn(name, domain));
          }}
        />
      ) : (
        full
      )}
    </>
  );
}
