import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { InstanceType } from "@/api/client";
import { imagesQuery, registriesQuery } from "@/api/queries";
import { systemLogo } from "@/components/AppLogo";
import { SuggestField, type Suggestion } from "@/components/SuggestField";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { isAddress } from "./draft";
import { registryOf } from "./registries";
import { useRights } from "./rights";

/** The name of another registry stands before the first « / »: Docker Hub cannot search there. */
const elsewhere = (image: string) => /^([^/]*[.:][^/]*|localhost)\//.test(image.replace(/^docker\.io\//, ""));

/** Suggests images while the person types. Any other name can still be used. */
export function ImageField({
  type,
  value,
  onValueChange,
  error,
  hint: ownHint,
}: {
  type: InstanceType;
  value: string;
  onValueChange: (value: string) => void;
  error?: string;
  hint?: string;
}) {
  const { t } = useI18n();
  const vm = type === "vm";
  const [open, setOpen] = useState(false);
  // Opening the catalog shows all of it, whatever is chosen already.
  const [typed, setTyped] = useState(false);
  const wanted = vm && !typed ? "" : value.trim();
  const searchable = vm ? !isAddress(wanted) : !elsewhere(wanted) && wanted.length > 1;
  // Docker Hub answers a limited number of times per minute.
  const settled = useSettled(wanted);
  const found = useQuery({
    ...imagesQuery(type, settled),
    enabled: open && searchable && settled === wanted,
    placeholderData: keepPreviousData,
    retry: false,
  });

  const items: Suggestion[] =
    searchable && !found.isError
      ? (found.data?.items ?? []).map((i) => ({
          // A repository leads to its versions.
          value: vm || i.name.includes(":") ? i.name : `${i.name}:`,
          label: i.title ?? i.name,
          note: vm ? i.name : i.description,
          logo: vm ? systemLogo(i.name) : undefined,
          tag: i.official ? t.create.official : undefined,
        }))
      : [];
  const waiting = settled !== wanted || found.isFetching;
  const status = !searchable
    ? !vm && elsewhere(wanted) && t.create.otherRegistry
    : found.isError
      ? t.create.searchFailed
      : waiting
        ? t.create.searching
        : !items.length && t.create.nothingFound;

  const { can } = useRights();
  const accounts = useQuery({ ...registriesQuery, enabled: !vm && can("admin") });
  const registry = registryOf(value.trim());
  const account = accounts.data?.items.find((r) => r.host === registry);
  const access =
    vm || !value.trim() || !accounts.data
      ? undefined
      : account
        ? t.registries.used(registry, account.username)
        : elsewhere(value.trim()) && t.registries.unused(registry);

  const versioned = value.includes("@") || /:[^/]+$/.test(value);
  const hint =
    !value && ownHint
      ? ownHint
      : vm
        ? t.create.vmImageHint
        : value && !versioned
          ? t.create.noVersion
          : t.create.imageHint;
  return (
    <SuggestField
      label={t.create.image}
      hint={access ? `${hint} ${access}` : hint}
      error={error}
      value={value}
      onValueChange={(next, picked) => {
        setTyped(!picked);
        onValueChange(next);
      }}
      open={open}
      onOpenChange={(next, picked) => {
        // The versions come next.
        if (picked && !vm && !next && !versioned) return;
        setOpen(next);
        if (!next) setTyped(false);
      }}
      items={items}
      status={status || undefined}
    />
  );
}
