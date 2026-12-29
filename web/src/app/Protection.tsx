import type { Entrypoint } from "@/api/client";
import { useI18n } from "@/i18n/i18n";

/** What keeps strangers out of an entrypoint, in a line. Nothing when it is open to all. */
export function Protection({ e, className }: { e: Entrypoint; className?: string }) {
  const { t } = useI18n();
  const words = t.traffic.protection;
  const parts = [
    e.password && (e.preview ? t.previews.protected : words.asked),
    e.allow?.length && words.only(e.allow),
  ].filter(Boolean);
  if (!parts.length) return null;
  return <div className={`break-words ${className ?? ""}`}>{parts.join(". ")}</div>;
}
