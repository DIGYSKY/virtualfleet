import { useQuery } from "@tanstack/react-query";
import { Fragment } from "react";
import type { InstanceType } from "@/api/client";
import { instancesQuery } from "@/api/queries";
import { instanceHref } from "@/app/instances";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

/** The instances that use something, with their links. */
export function InstanceNames({ names, type }: { names: readonly string[]; type: InstanceType }) {
  const { t } = useI18n();
  const { data } = useQuery(instancesQuery);
  if (!names.length) return <span className="text-muted">{t.storage.nobody}</span>;
  return names.map((name, i) => {
    const known = data?.items.find((x) => x.name === name && x.type === type);
    return (
      <Fragment key={name}>
        {i > 0 && ", "}
        {known ? (
          <Link href={instanceHref(known)} className="break-all">
            {name}
          </Link>
        ) : (
          <span className="break-all">{name}</span>
        )}
      </Fragment>
    );
  });
}
