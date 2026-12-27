import { useQuery } from "@tanstack/react-query";
import { type RefObject, useState } from "react";
import type { Forge } from "@/api/client";
import { repositoriesQuery } from "@/api/queries";
import { buttonClass } from "@/components/Button";
import { TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SuggestField } from "@/components/SuggestField";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { useErrorText } from "./actions";

const shown = 100; // a longer list is searched, not scrolled

const plainAddress = (address: string) =>
  address
    .trim()
    .replace(/(\.git)?\/?$/, "")
    .toLowerCase();

/** GitHub opens apart: what is typed here stays, and is read again on the way back. */
export function ChooseOnGithub({ url }: { url: string }) {
  const { t } = useI18n();
  return (
    <a href={url} target="_blank" rel="noreferrer" className={buttonClass("secondary")}>
      {t.forges.chooseOnGithub}
    </a>
  );
}

type Props = {
  ref?: RefObject<HTMLInputElement | null>;
  value: string;
  onValueChange: (value: string) => void;
  /** What the repository answered. */
  hint: string;
  error?: string;
  /** The access cannot read this address. */
  unread: boolean;
  forge?: Forge;
};

/** A repository: one of those that the access opens, or any address. */
export function RepositoryField({ forge, unread, ...field }: Props) {
  const { t } = useI18n();
  return forge ? (
    <Listed key={forge.name} forge={forge} unread={unread} {...field} />
  ) : (
    <TextField
      label={t.apps.repository}
      type="url"
      inputMode="url"
      mono
      autoComplete="off"
      autoCapitalize="off"
      spellCheck={false}
      {...field}
    />
  );
}

function Listed({ forge, value, onValueChange, hint, error, unread, ref }: Props & { forge: Forge }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const [open, setOpen] = useState(false);
  // Opening the list shows all of it, whatever is chosen already.
  const [typed, setTyped] = useState(false);
  const text = typed && !value.includes("://") ? value.trim().toLowerCase() : "";
  const all = useQuery(repositoriesQuery(forge.name));
  // A long list is not whole: the forge then searches.
  const wanted = useSettled(text, 400);
  const further = useQuery({
    ...repositoriesQuery(forge.name, wanted),
    enabled: open && !!all.data?.more && !!wanted,
  });
  const source = all.data?.more && wanted && further.data ? further.data : all.data;
  const items = (source?.items ?? []).filter((r) => r.name.toLowerCase().includes(text));
  const known = all.data?.items ?? [];
  const isKnown = known.some((r) => plainAddress(r.address) === plainAddress(value));

  const none = !!forge.install_url && all.isSuccess && !known.length;
  const outside = !!forge.install_url && unread && !isKnown && !none;
  const status = all.isError
    ? errorText(all.error)
    : all.isPending || further.isFetching
      ? t.forges.listing
      : !items.length
        ? !value.includes("://") && t.forges.none
        : (source?.more || items.length > shown) && t.forges.more;
  return (
    <>
      <SuggestField
        inputRef={ref}
        label={t.forges.repository}
        hint={
          value ? hint : known.length ? t.forges.pick(known.length, !!all.data?.more) : t.apps.repositoryHint
        }
        error={outside || none ? undefined : error}
        value={value}
        onValueChange={(next, picked) => {
          setTyped(!picked);
          onValueChange(next);
        }}
        open={open && !none}
        onOpenChange={(next) => {
          setOpen(next);
          if (next) setTyped(false);
        }}
        items={items.slice(0, shown).map((r) => ({
          value: r.address,
          label: r.name,
          note: r.description,
          tag: r.private ? t.forges.private : undefined,
        }))}
        status={status || undefined}
      />
      {(none || outside) && forge.install_url && (
        <Notice
          tone="warning"
          title={none ? t.forges.notInstalled : t.forges.outside}
          actions={<ChooseOnGithub url={forge.install_url} />}
        >
          {none ? t.forges.notInstalledHint : t.forges.outsideHint}
        </Notice>
      )}
    </>
  );
}
