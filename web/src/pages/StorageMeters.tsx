import { useQuery } from "@tanstack/react-query";
import type { StorageLoad, Volume } from "@/api/client";
import { settingsQuery, volumesQuery } from "@/api/queries";
import { daysLeft, storageShare } from "@/app/load";
import { Meter } from "@/components/Meter";
import { PartsMeter } from "@/components/PartsMeter";
import { useI18n } from "@/i18n/i18n";
import { formatPercent, formatSize } from "@/lib/format";

/** What the volumes take on a storage. The server may still be measuring some of them. */
function takenBy(s: StorageLoad, volumes: readonly Volume[]) {
  const own = volumes.filter(
    (v) =>
      v.kind !== "image" &&
      s.uses.some((u) => u.engine === v.engine && (u.engine === "docker" || u.name === v.pool)),
  );
  const sum = (list: Volume[]) => list.reduce((n, v) => n + (v.used ?? 0), 0);
  const free = own.filter((v) => !v.used_by.length && !v.base);
  const [used, unused] = [sum(own) - sum(free), sum(free)];
  return { used, unused, rest: Math.max(0, s.used - used - unused) };
}

/** How full each storage is, and for how long there is room. */
export function StorageMeters({ items, detailed }: { items: readonly StorageLoad[]; detailed?: boolean }) {
  const { t, locale } = useI18n();
  const { data: settings } = useQuery(settingsQuery);
  const { data: volumes } = useQuery({ ...volumesQuery, enabled: !!detailed });
  const threshold = settings?.alerts.storage_percent;
  const size = (n: number) => formatSize(n, locale);
  return (
    <ul className="m-0 flex list-none flex-col gap-4 p-0">
      {items.map((s) => {
        const share = storageShare(s);
        const above = threshold !== undefined && share > threshold;
        const days = daysLeft(s);
        const text = `${formatPercent(share, locale)}, ${t.detail.of(size(s.used), size(s.capacity))}`;
        const note = [
          detailed &&
            threshold !== undefined &&
            (above ? t.storage.above(threshold) : t.storage.below(threshold)),
          days !== undefined && t.storage.fullIn(days),
        ].filter(Boolean);
        const taken = takenBy(s, (detailed && volumes?.items) || []);
        return (
          <li key={s.name}>
            {detailed ? (
              <PartsMeter
                label={s.name}
                text={text}
                warning={above}
                capacity={s.capacity}
                parts={[
                  {
                    id: "used",
                    look: "used",
                    label: t.storage.parts.used,
                    value: taken.used,
                    text: size(taken.used),
                  },
                  {
                    id: "free",
                    look: "free",
                    label: t.storage.parts.free,
                    value: taken.unused,
                    text: size(taken.unused),
                  },
                  {
                    id: "rest",
                    look: "rest",
                    label: t.storage.parts.rest,
                    value: taken.rest,
                    text: size(taken.rest),
                  },
                ]}
              />
            ) : (
              <Meter mono label={s.name} value={share} text={text} tone={above ? "warning" : "normal"} />
            )}
            {detailed && s.uses.length > 0 && (
              <p className="m-0 mt-1.5 text-sm">
                {s.uses
                  .map((u) => (u.engine === "docker" ? t.storage.usedByDocker : t.storage.usedByPool(u.name)))
                  .join(", ")}
              </p>
            )}
            {note.length > 0 && <p className="m-0 mt-1 text-muted text-sm">{note.join(" ")}</p>}
          </li>
        );
      })}
    </ul>
  );
}
